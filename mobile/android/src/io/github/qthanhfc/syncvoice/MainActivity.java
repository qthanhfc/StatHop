package io.github.qthanhfc.syncvoice;

import android.app.Activity;
import android.content.Intent;
import android.content.SharedPreferences;
import android.graphics.Insets;
import android.graphics.Typeface;
import android.os.Build;
import android.os.Bundle;
import android.text.InputType;
import android.view.View;
import android.view.WindowInsets;
import android.view.inputmethod.EditorInfo;
import android.widget.Button;
import android.widget.EditText;
import android.widget.LinearLayout;
import android.widget.ScrollView;
import android.widget.TextView;

public final class MainActivity extends Activity {
    private SharedPreferences settings;
    private EditText link;
    private Button save;
    private Button pending;
    private TextView status;

    @Override
    protected void onCreate(Bundle state) {
        super.onCreate(state);
        settings = Receiver.settings(this);

        LinearLayout content = new LinearLayout(this);
        content.setOrientation(LinearLayout.VERTICAL);
        int space = Math.round(20 * getResources().getDisplayMetrics().density);
        content.setPadding(space, space, space, space);
        ScrollView page = new ScrollView(this);
        page.addView(content);
        if (Build.VERSION.SDK_INT >= 35) {
            page.setOnApplyWindowInsetsListener((view, insets) -> {
                Insets safe = insets.getInsets(WindowInsets.Type.systemBars()
                        | WindowInsets.Type.displayCutout() | WindowInsets.Type.ime());
                view.setPadding(safe.left, safe.top, safe.right, safe.bottom);
                return WindowInsets.CONSUMED;
            });
        }

        TextView title = new TextView(this);
        title.setText(R.string.app_name);
        title.setTextSize(22);
        title.setCompoundDrawablesRelativeWithIntrinsicBounds(R.drawable.stathop_mark, 0, 0, 0);
        title.setCompoundDrawablePadding(space / 2);
        title.setGravity(android.view.Gravity.CENTER_VERTICAL);
        if (Build.VERSION.SDK_INT >= 28) title.setAccessibilityHeading(true);
        title.setTextColor(getColor(R.color.ink));
        title.setTypeface(null, Typeface.BOLD);
        content.addView(title);

        TextView hint = new TextView(this);
        hint.setText(R.string.setup_hint);
        hint.setTextSize(15);
        hint.setLineSpacing(0, 1.15f);
        hint.setTextColor(getColor(R.color.muted));
        hint.setPadding(0, space, 0, space / 2);
        content.addView(hint);

        link = new EditText(this);
        link.setHint(R.string.setup_link);
        link.setTextColor(getColor(R.color.ink));
        link.setHintTextColor(getColor(R.color.muted));
        link.setTextSize(16);
        link.setBackgroundResource(R.drawable.sv_preview);
        link.setPadding(space * 3 / 4, space / 2, space * 3 / 4, space / 2);
        link.setMinHeight(space * 5 / 2);
        link.setSingleLine(true);
        link.setInputType(InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_VARIATION_URI
                | InputType.TYPE_TEXT_FLAG_NO_SUGGESTIONS);
        link.setImeOptions(EditorInfo.IME_FLAG_NO_PERSONALIZED_LEARNING);
        link.setSaveEnabled(false);
        if (Build.VERSION.SDK_INT >= 26) link.setImportantForAutofill(View.IMPORTANT_FOR_AUTOFILL_NO);
        content.addView(link);

        save = new Button(this);
        save.setText(R.string.save_connection);
        save.setAllCaps(false);
        save.setTextColor(getColor(R.color.canvas));
        save.setTextSize(16);
        save.setMinHeight(space * 5 / 2);
        save.setTypeface(null, Typeface.BOLD);
        save.setBackgroundResource(R.drawable.sv_primary);
        save.setOnClickListener(view -> saveConnection());
        LinearLayout.LayoutParams buttonLayout = new LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT);
        buttonLayout.topMargin = space * 3 / 4;
        content.addView(save, buttonLayout);

        status = new TextView(this);
        status.setPadding(0, space / 2, 0, space / 2);
        status.setTextColor(getColor(R.color.muted));
        status.setAccessibilityLiveRegion(View.ACCESSIBILITY_LIVE_REGION_POLITE);
        String name = settings.getString(Receiver.NAME, "");
        if (!name.isEmpty()) status.setText(getString(R.string.saved_connection, name));
        content.addView(status);
        Button microphone = new Button(this);
        microphone.setText(R.string.mic_title);
        microphone.setOnClickListener(view -> startActivity(new Intent(this, MicActivity.class)));
        content.addView(microphone);

        pending = new Button(this);
        pending.setText(R.string.restore_pending);
        pending.setAllCaps(false);
        pending.setTextColor(getColor(R.color.ink));
        pending.setBackgroundResource(R.drawable.sv_preview);
        pending.setOnClickListener(view -> startActivity(new Intent(this, ShareActivity.class)));
        content.addView(pending);
        content.setFocusableInTouchMode(true);
        content.requestFocus();
        setContentView(page);
    }

    @Override
    protected void onResume() {
        super.onResume();
        pending.setVisibility(settings.contains(Receiver.PENDING) ? View.VISIBLE : View.GONE);
    }

    private void saveConnection() {
        String value = link.getText().toString().trim();
        Receiver receiver = Receiver.fromLink(value);
        if (receiver == null) {
            status.setTextColor(getColor(R.color.warning));
            status.setText(R.string.invalid_link);
            return;
        }
        save.setEnabled(false);
        status.setTextColor(getColor(R.color.muted));
        status.setText(R.string.connecting);
        Receiver.NETWORK.execute(() -> {
            String name = "";
            String message;
            try {
                Receiver.Response response = receiver.check();
                if (response.status == 200) name = response.data.getString("name");
                if (name.isEmpty()) {
                    message = response.message(this);
                    if (message.isEmpty()) message = getString(R.string.offline);
                } else if (settings.edit().putString(Receiver.LINK, value).putString(Receiver.NAME, name).commit()) {
                    message = getString(R.string.connected, name);
                } else {
                    name = "";
                    message = getString(R.string.local_save_failed);
                }
            } catch (java.io.IOException | org.json.JSONException ignored) {
                message = getString(R.string.offline);
            }
            String feedback = message;
            boolean connected = !name.isEmpty();
            runOnUiThread(() -> {
                if (isFinishing() || isDestroyed()) return;
                status.setTextColor(getColor(connected ? R.color.success : R.color.warning));
                status.setText(feedback);
                save.setEnabled(true);
                if (connected) link.setText("");
            });
        });
    }
}
