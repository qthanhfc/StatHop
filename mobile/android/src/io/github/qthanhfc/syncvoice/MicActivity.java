package io.github.qthanhfc.syncvoice;

import android.Manifest;
import android.app.Activity;
import android.content.Intent;
import android.content.ClipData;
import android.content.ClipboardManager;
import android.content.pm.PackageManager;
import android.os.*;
import android.speech.*;
import android.text.InputFilter;
import android.view.WindowManager;
import android.view.inputmethod.InputMethodManager;
import android.widget.*;
import java.util.ArrayList;

public final class MicActivity extends Activity {
    private EditText link,draft;
    private TextView status;
    private Button live,talk,send,copy;
    private ScrollView scroll;
    private PhoneMic mic;
    private SpeechRecognizer speech;
    private boolean listening,front;
    private int action;

    @Override public void onCreate(Bundle state){
        super.onCreate(state);setTitle(R.string.mic_title);
        scroll=new ScrollView(this);LinearLayout body=new LinearLayout(this);
        body.setOrientation(LinearLayout.VERTICAL);int gap=(int)(18*getResources().getDisplayMetrics().density);
        body.setPadding(gap,gap,gap,gap);body.setFocusableInTouchMode(true);scroll.addView(body);
        TextView hd=new TextView(this);hd.setText(R.string.mic_pc);hd.setTextSize(20);body.addView(hd);
        link=new EditText(this);link.setHint(R.string.mic_link);link.setSingleLine();link.setSaveEnabled(false);
        body.addView(link);
        live=new Button(this);body.addView(live);
        live.setOnClickListener(v->{if(mic==null)permission(1);else{stopMic();status.setText("");}});
        TextView th=new TextView(this);th.setText(R.string.mic_text);th.setTextSize(20);th.setPadding(0,gap,0,0);body.addView(th);
        talk=new Button(this);body.addView(talk);
        talk.setOnClickListener(v->{if(listening){listening=false;speech.stopListening();render();}else if(speech==null)permission(2);});
        draft=new EditText(this);draft.setHint(R.string.mic_review);draft.setMinLines(3);draft.setSaveEnabled(false);
        draft.setFilters(new InputFilter[]{new InputFilter.LengthFilter(2000)});body.addView(draft);
        send=new Button(this);send.setText(R.string.send);body.addView(send);
        send.setOnClickListener(v->{String text=draft.getText().toString().trim();if(!text.isEmpty())
            startActivity(new Intent(this,ShareActivity.class).setAction(Intent.ACTION_SEND).setType("text/plain").putExtra(Intent.EXTRA_TEXT,text));});
        copy = new Button(this);
        copy.setText(R.string.mic_copy_draft);
        copy.setOnClickListener(v -> {
            String text = draft.getText().toString();
            if (text.trim().isEmpty()) return;
            ((ClipboardManager) getSystemService(CLIPBOARD_SERVICE)).setPrimaryClip(ClipData.newPlainText(getString(R.string.mic_text), text));
            status.setText(R.string.mic_draft_copied);
        });
        body.addView(copy);
        status=new TextView(this);status.setAccessibilityLiveRegion(1);body.addView(status);
        setContentView(scroll);body.requestFocus();render();
        showLink(getIntent());
    }
    @Override protected void onNewIntent(Intent intent) {
        super.onNewIntent(intent);
        setIntent(intent);
        showLink(intent);
    }
    private void showLink(Intent intent) {
        if (!Intent.ACTION_VIEW.equals(intent.getAction()) || intent.getData() == null) return;
        if ("svmic://dictate".equals(intent.getDataString())) {
            scroll.post(() -> scroll.smoothScrollTo(0, talk.getTop()));
        } else if ("svmic".equals(intent.getData().getScheme())) {
            link.setText(intent.getDataString());
            scroll.post(() -> scroll.smoothScrollTo(0, 0));
        }
    }
    @Override protected void onResume(){super.onResume();front=true;}
    @Override protected void onStop(){front=false;stopMic();stopWords();super.onStop();}
    private void render(){
        // Android stops the microphone when the screen turns off, so keep it on during a call.
        if(mic!=null)getWindow().addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
        else getWindow().clearFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
        live.setText(mic==null?R.string.mic_start:R.string.mic_stop);
        talk.setText(listening?R.string.mic_stop:R.string.mic_dictate);
        live.setEnabled(speech==null);talk.setEnabled(mic==null&&(speech==null||listening));send.setEnabled(speech==null&&mic==null);
        copy.setEnabled(speech==null&&mic==null);
    }
    private void permission(int next){
        if(checkSelfPermission(Manifest.permission.RECORD_AUDIO)!=PackageManager.PERMISSION_GRANTED){
            action=next;requestPermissions(new String[]{Manifest.permission.RECORD_AUDIO},11);
        }else if(next==1)startMic();else startWords();
    }
    @Override public void onRequestPermissionsResult(int code,String[] names,int[] grants){
        super.onRequestPermissionsResult(code,names,grants);if(code!=11)return;int next=action;action=0;
        if(grants.length>0&&grants[0]==PackageManager.PERMISSION_GRANTED&&front&&next!=0)permission(next);
        else status.setText(R.string.mic_permission);
    }
    private void startMic(){
        if(Build.VERSION.SDK_INT<29){status.setText(R.string.mic_failed);return;}
        PhoneMic session=new PhoneMic();mic=session;render();status.setText(R.string.mic_connecting);
        String value=link.getText().toString();
        new Thread(()->{
            try{
                session.stream(value,on->runOnUiThread(()->{if(mic==session)status.setText(on?R.string.mic_live:R.string.mic_reconnecting);}));
                runOnUiThread(()->{if(mic==session){stopMic();status.setText(R.string.mic_ended);}});
            }catch(Exception err){runOnUiThread(()->{if(mic==session){stopMic();status.setText(R.string.mic_failed);}});}
        },"SyncVoice microphone").start();
    }
    private void stopMic(){PhoneMic old=mic;mic=null;if(old!=null)old.stop();render();}
    private void startWords(){
        if(Build.VERSION.SDK_INT<31||!SpeechRecognizer.isOnDeviceRecognitionAvailable(this)){
            status.setText(R.string.mic_offline);return;
        }
        ((InputMethodManager)getSystemService(INPUT_METHOD_SERVICE)).hideSoftInputFromWindow(draft.getWindowToken(),0);
        draft.clearFocus();
        try{
            SpeechRecognizer active=SpeechRecognizer.createOnDeviceSpeechRecognizer(this);
            speech=active;
            active.setRecognitionListener(new RecognitionListener(){
                public void onReadyForSpeech(Bundle b){if(speech==active)status.setText(R.string.mic_listening);}
                public void onBeginningOfSpeech(){}
                public void onRmsChanged(float v){}
                public void onBufferReceived(byte[] b){}
                public void onEndOfSpeech(){if(speech==active){listening=false;render();}}
                public void onPartialResults(Bundle b){}
                public void onEvent(int n,Bundle b){}
                public void onError(int n){if(speech==active){stopWords();status.setText(n==SpeechRecognizer.ERROR_NO_MATCH||n==SpeechRecognizer.ERROR_SPEECH_TIMEOUT?R.string.mic_no_words:R.string.mic_offline);}}
                public void onResults(Bundle b){
                    if(speech!=active)return;
                    ArrayList<String> words=b.getStringArrayList(SpeechRecognizer.RESULTS_RECOGNITION);
                    if(words!=null&&!words.isEmpty()){if(draft.length()>0)draft.append(" ");draft.append(words.get(0));status.setText(R.string.mic_review);}
                    else status.setText(R.string.mic_no_words);
                    stopWords();
                }
            });
            Intent intent=new Intent(RecognizerIntent.ACTION_RECOGNIZE_SPEECH)
                .putExtra(RecognizerIntent.EXTRA_LANGUAGE_MODEL,RecognizerIntent.LANGUAGE_MODEL_FREE_FORM)
                .putExtra(RecognizerIntent.EXTRA_LANGUAGE,getString(R.string.speech_language)).putExtra(RecognizerIntent.EXTRA_PREFER_OFFLINE,true);
            listening=true;render();status.setText(R.string.mic_listening);active.startListening(intent);
        }catch(RuntimeException error){stopWords();status.setText(R.string.mic_offline);}
    }
    private void stopWords(){SpeechRecognizer old=speech;speech=null;listening=false;if(old!=null){old.cancel();old.destroy();}render();}
}
