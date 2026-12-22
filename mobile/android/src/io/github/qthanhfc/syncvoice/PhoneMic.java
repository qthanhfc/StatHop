package io.github.qthanhfc.syncvoice;

import android.media.*;
import java.io.*;
import java.net.*;
import java.security.*;
import java.security.cert.*;
import javax.net.ssl.*;

final class PhoneMic {
    private SSLSocket socket;
    private AudioRecord capture;
    private boolean stopped;

    void stream(String value,Runnable live) throws Exception {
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
        SSLSocket remote=(SSLSocket)context.getSocketFactory().createSocket();
        AudioRecord recorder=null;
        try{
            synchronized(this){if(stopped)return;socket=remote;}
            remote.setEnabledProtocols(new String[]{"TLSv1.3"});
            remote.connect(new InetSocketAddress(host,uri.getPort()),4000);
            remote.setSoTimeout(4000);remote.setTcpNoDelay(true);remote.startHandshake();
            OutputStream output=remote.getOutputStream();output.write(token);output.flush();
            if(remote.getInputStream().read()!=1)throw new IOException("Pairing rejected");
            int size=AudioRecord.getMinBufferSize(16000,AudioFormat.CHANNEL_IN_MONO,AudioFormat.ENCODING_PCM_16BIT);
            if(size<=0)throw new IOException("Audio unavailable");
            recorder=new AudioRecord(MediaRecorder.AudioSource.MIC,16000,AudioFormat.CHANNEL_IN_MONO,AudioFormat.ENCODING_PCM_16BIT,Math.max(size,3200));
            if(recorder.getState()!=AudioRecord.STATE_INITIALIZED)throw new IOException("Audio unavailable");
            synchronized(this){if(stopped)return;capture=recorder;capture.startRecording();}
            live.run();
            byte[] frame=new byte[640];int offset=0;
            while(!remote.isClosed()){
                int n=recorder.read(frame,offset,frame.length-offset,AudioRecord.READ_BLOCKING);
                if(n<=0)break;offset+=n;
                if(offset==frame.length){output.write(frame);offset=0;}
            }
        }finally{
            synchronized(this){capture=null;socket=null;}
            if(recorder!=null){try{recorder.stop();}catch(Exception ignored){}recorder.release();}
            remote.close();
        }
    }
    synchronized void stop(){
        stopped=true;
        if(socket!=null)try{socket.close();}catch(IOException ignored){}
        if(capture!=null)try{capture.stop();}catch(IllegalStateException ignored){}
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
