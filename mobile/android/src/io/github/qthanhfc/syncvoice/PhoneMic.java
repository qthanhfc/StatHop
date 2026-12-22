package io.github.qthanhfc.syncvoice;

import android.media.*;
import java.io.*;
import java.net.*;
import java.security.*;
import java.security.cert.*;
import javax.net.ssl.*;

final class PhoneMic {
    // The PC keeps the link this long after a drop (phonemic.ResumeWindow).
    static final long RESUME_MS=120000;
    private static final long RETRY_MS=1000, STALL_MS=4000;

    private Socket network;
    private AudioRecord capture;
    private boolean stopped;

    /** Reports connection changes. Called on the streaming thread. */
    interface Watcher { void changed(boolean live); }

    /**
     * Streams until stop() or until the PC ends the microphone. After a dropped
     * connection it retries with the same link for as long as the PC allows.
     */
    void stream(String value,Watcher watcher) throws Exception {
        URI uri=URI.create(value.trim());
        String host=uri.getHost();
        String[] parts=uri.getRawPath().split("/",-1);
        if(!"svmic".equals(uri.getScheme()) || !privateIP(host) || uri.getPort()<1 || uri.getPort()>65535 ||
            uri.getRawQuery()!=null || uri.getRawFragment()!=null || uri.getRawUserInfo()!=null || parts.length!=3)
            throw new IOException("Invalid microphone link");
        byte[] pin=hex(parts[1]), token=hex(parts[2]);
        SSLContext context=SSLContext.getInstance("TLS");
        context.init(null,new TrustManager[]{new X509TrustManager(){
            public X509Certificate[] getAcceptedIssuers(){return new X509Certificate[0];}
            public void checkClientTrusted(X509Certificate[] chain,String auth)throws CertificateException{throw new CertificateException();}
            public void checkServerTrusted(X509Certificate[] chain,String auth)throws CertificateException{
                if(chain==null || chain.length==0)throw new CertificateException();
                chain[0].checkValidity();
                try{
                    if(!MessageDigest.isEqual(pin,MessageDigest.getInstance("SHA-256").digest(chain[0].getEncoded())))throw new CertificateException();
                }catch(NoSuchAlgorithmException error){throw new CertificateException(error);}
            }
        }},null);
        long until=0;
        while(true){
            boolean[] wasLive={false};
            try{
                if(connect(host,uri.getPort(),token,context.getSocketFactory(),()->{wasLive[0]=true;watcher.changed(true);}))return;
            }catch(AudioException error){
                throw error;
            }catch(IOException error){
                // A link that never worked is wrong, expired or on another network.
                if(until==0&&!wasLive[0])throw error;
            }
            if(isStopped())return;
            long now=System.nanoTime()/1000000;
            if(wasLive[0]){until=now+RESUME_MS;watcher.changed(false);}
            if(now>=until)throw new IOException("Microphone connection lost");
            synchronized(this){if(!stopped)wait(RETRY_MS);if(stopped)return;}
        }
    }

    private static final class AudioException extends IOException{
        AudioException(){super("Audio unavailable");}
    }

    /** Returns true when the person or the PC ended the microphone. */
    private boolean connect(String host,int port,byte[] token,SSLSocketFactory factory,Runnable live)throws IOException{
        Socket raw=new Socket();
        SSLSocket remote=null;AudioRecord recorder=null;
        boolean[] ended={false};
        long[] sent={0};
        try{
            synchronized(this){if(stopped)return true;network=raw;}
            raw.setTcpNoDelay(true);raw.setSendBufferSize(8192);
            raw.connect(new InetSocketAddress(host,port),4000);raw.setSoTimeout(4000);
            remote=(SSLSocket)factory.createSocket(raw,host,port,true);
            remote.setEnabledProtocols(new String[]{"TLSv1.3"});remote.startHandshake();
            OutputStream output=remote.getOutputStream();output.write(token);output.flush();
            InputStream input=remote.getInputStream();
            if(input.read()!=1)throw new IOException("Pairing rejected");
            int size=AudioRecord.getMinBufferSize(16000,AudioFormat.CHANNEL_IN_MONO,AudioFormat.ENCODING_PCM_16BIT);
            if(size<=0)throw new AudioException();
            recorder=new AudioRecord(MediaRecorder.AudioSource.MIC,16000,AudioFormat.CHANNEL_IN_MONO,AudioFormat.ENCODING_PCM_16BIT,Math.max(size,3200));
            if(recorder.getState()!=AudioRecord.STATE_INITIALIZED)throw new AudioException();
            synchronized(this){if(stopped)return true;capture=recorder;recorder.startRecording();}
            if(recorder.getRecordingState()!=AudioRecord.RECORDSTATE_RECORDING)throw new AudioException();
            synchronized(sent){sent[0]=System.nanoTime();}
            remote.setSoTimeout(1000);
            Thread watch=new Thread(()->watch(raw,input,ended,sent),"SyncVoice microphone watch");
            watch.setDaemon(true);watch.start();
            live.run();
            byte[] frame=new byte[640];int offset=0;
            while(!isStopped()){
                int n=recorder.read(frame,offset,frame.length-offset,AudioRecord.READ_BLOCKING);
                if(isStopped())break;
                if(n<=0)throw new AudioException();
                offset+=n;
                if(offset==frame.length){
                    output.write(frame);offset=0;
                    synchronized(sent){sent[0]=System.nanoTime();}
                }
            }
            return true;
        }catch(AudioException error){
            throw error;
        }catch(IOException error){
            synchronized(ended){if(ended[0]||isStopped())return true;}
            throw error;
        }finally{
            boolean clean;
            synchronized(this){capture=null;clean=stopped;}
            if(recorder!=null){try{recorder.stop();}catch(Exception ignored){}recorder.release();}
            // Only a person's stop closes TLS properly. The PC keeps the link after any other close.
            if(clean&&remote!=null)try{remote.close();}catch(IOException ignored){}
            cut(raw);
            synchronized(this){network=null;notifyAll();}
        }
    }

    /** Listens for the PC's goodbye and breaks a connection that stopped moving. */
    private static void watch(Socket raw,InputStream input,boolean[] ended,long[] sent){
        while(!raw.isClosed()){
            try{
                int value=input.read();
                if(value==0)synchronized(ended){ended[0]=true;}
                if(value<=0)break;
            }catch(SocketTimeoutException quiet){
                synchronized(sent){if(System.nanoTime()-sent[0]<STALL_MS*1000000)continue;}
                break;
            }catch(IOException error){break;}
        }
        cut(raw);
    }
    private static void cut(Socket raw){
        // Shutting down first also wakes a thread that is blocked in TLS.
        try{raw.shutdownInput();}catch(IOException ignored){}
        try{raw.shutdownOutput();}catch(IOException ignored){}
        try{raw.close();}catch(IOException ignored){}
    }
    private synchronized boolean isStopped(){return stopped;}

    /** Safe on the main thread: the streaming thread says goodbye to the PC. */
    synchronized void stop(){
        if(stopped)return;
        stopped=true;notifyAll();
        if(capture!=null)try{capture.stop();}catch(IllegalStateException ignored){}
        Socket raw=network;
        if(raw==null)return;
        Thread guard=new Thread(()->{
            synchronized(this){if(network==raw)try{wait(700);}catch(InterruptedException ignored){}}
            cut(raw);
        },"SyncVoice microphone stop");
        guard.setDaemon(true);guard.start();
    }
    private static byte[] hex(String text)throws IOException{
        if(!text.matches("[0-9a-f]{64}"))throw new IOException("Invalid microphone link");
        byte[] bytes=new byte[32];
        for(int i=0;i<32;i++)bytes[i]=(byte)Integer.parseInt(text.substring(i*2,i*2+2),16);
        return bytes;
    }
    static boolean privateIP(String host){
        if(host==null||!host.matches("(?:[0-9]{1,3}\\.){3}[0-9]{1,3}"))return false;
        String[] parts=host.split("\\.");int[] a=new int[4];
        for(int i=0;i<4;i++){a[i]=Integer.parseInt(parts[i]);if(a[i]>255||!Integer.toString(a[i]).equals(parts[i]))return false;}
        return a[0]==10||(a[0]==192&&a[1]==168)||(a[0]==172&&a[1]>=16&&a[1]<=31);
    }
}
