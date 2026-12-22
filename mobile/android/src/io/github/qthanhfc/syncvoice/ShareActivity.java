package io.github.qthanhfc.syncvoice;

import android.app.Activity;
import android.content.Intent;
import android.content.SharedPreferences;
import android.graphics.Typeface;
import android.widget.ImageView;
import android.os.Build;
import android.os.Bundle;
import android.text.TextUtils;
import android.view.Gravity;
import android.view.View;
import android.view.ViewGroup;
import android.widget.Button;
import android.widget.LinearLayout;
import android.widget.ScrollView;
import android.widget.TextView;
import android.widget.Toast;
import java.io.IOException;
import org.json.JSONException;

public final class ShareActivity extends Activity {
    private SharedPreferences settings;
    private Receiver receiver;
    private String text;
    private Button send;
    private TextView status;

    @Override
    protected void onCreate(Bundle state) {
        super.onCreate(state);
        settings = Receiver.settings(this);
        receiver = Receiver.fromLink(settings.getString(Receiver.LINK, ""));
        text = selectedText(getIntent());
        if (getIntent().getAction() == null) text = settings.getString(Receiver.PENDING, "");

        LinearLayout content = new LinearLayout(this);
        content.setOrientation(LinearLayout.VERTICAL);
        int space = dp(20);
        content.setPadding(space, dp(14), space, dp(14));
        content.setBackgroundResource(R.drawable.sv_share_sheet);
        setTitle(R.string.share_action);

        LinearLayout header = new LinearLayout(this);
        header.setGravity(Gravity.CENTER_VERTICAL);
        ImageView mark = new ImageView(this);
        mark.setImageResource(R.drawable.stathop_mark);
        mark.setImportantForAccessibility(View.IMPORTANT_FOR_ACCESSIBILITY_NO);
        header.addView(mark, dp(36), dp(36));
        TextView title = new TextView(this);
        title.setText(R.string.share_action);
        title.setTextColor(getColor(R.color.ink));
        title.setTextSize(17);
        title.setTypeface(null, Typeface.BOLD);
        title.setPadding(dp(10), 0, 0, 0);
        if (Build.VERSION.SDK_INT >= 28) title.setAccessibilityHeading(true);
        header.addView(title);
        content.addView(header);

        boolean valid = !text.trim().isEmpty() && text.length() <= 2000;
        if (valid) {
            TextView preview = new TextView(this);
            preview.setText(text);
            preview.setTextColor(getColor(R.color.ink));
            preview.setTextSize(16);
            preview.setMaxLines(7);
            preview.setEllipsize(TextUtils.TruncateAt.END);
            preview.setBackgroundResource(R.drawable.sv_preview);
            preview.setPadding(dp(12), dp(12), dp(12), dp(12));
            LinearLayout.LayoutParams previewLayout = new LinearLayout.LayoutParams(
                    ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
            previewLayout.topMargin = dp(12);
            content.addView(preview, previewLayout);
        }

        status = new TextView(this);
        status.setPadding(0, space / 2, 0, space / 2);
        status.setTextColor(getColor(valid && receiver != null ? R.color.muted : R.color.warning));
        status.setTextSize(14);
        status.setAccessibilityLiveRegion(View.ACCESSIBILITY_LIVE_REGION_POLITE);
        if (!valid) status.setText(R.string.invalid_text);
        else if (receiver == null) status.setText(R.string.setup_required);
        else status.setText(getString(R.string.target, settings.getString(Receiver.NAME, "")));
        content.addView(status);

        send = new Button(this);
        send.setText(receiver == null ? R.string.setup : R.string.send);
        send.setTextColor(getColor(R.color.canvas));
        send.setTypeface(null, Typeface.BOLD);
        send.setTextSize(16);
        send.setAllCaps(false);
        send.setBackgroundResource(R.drawable.sv_primary);
        send.setMinHeight(dp(52));
        send.setFilterTouchesWhenObscured(true);
        send.setOnClickListener(view -> sendSelection());
        if (!valid) send.setVisibility(View.GONE);
        content.addView(send);

        Button close = new Button(this);
        close.setText(R.string.close);
        close.setAllCaps(false);
        close.setTextColor(getColor(R.color.ink));
        close.setBackgroundResource(android.R.color.transparent);
        close.setOnClickListener(view -> finish());
        content.addView(close);
        ScrollView sheet = new ScrollView(this);
        sheet.setFillViewport(true);
        sheet.addView(content);
        setContentView(sheet);
    }

    @Override
    protected void onStart() {
        super.onStart();
        int width = Math.min(getResources().getDisplayMetrics().widthPixels, dp(560));
        getWindow().setGravity(Gravity.BOTTOM | Gravity.CENTER_HORIZONTAL);
        getWindow().setLayout(width, ViewGroup.LayoutParams.WRAP_CONTENT);
    }

    private int dp(int value) {
        return Math.round(value * getResources().getDisplayMetrics().density);
    }

    private static String selectedText(Intent intent) {
        try {
            CharSequence selected = null;
            if (Intent.ACTION_PROCESS_TEXT.equals(intent.getAction())) {
                selected = intent.getCharSequenceExtra(Intent.EXTRA_PROCESS_TEXT);
            } else if (Intent.ACTION_SEND.equals(intent.getAction()) && "text/plain".equals(intent.getType())) {
                selected = intent.getCharSequenceExtra(Intent.EXTRA_TEXT);
            }
            return selected == null ? "" : selected.toString();
        } catch (RuntimeException ignored) {
            return "";
        }
    }

    private void sendSelection() {
        Receiver destination = receiver;
        if (destination == null) {
            settings.edit().putString(Receiver.PENDING, text).apply();
            startActivity(new Intent(this, MainActivity.class));
            finish();
            return;
        }

        send.setEnabled(false);
        send.setText(R.string.sending);
        status.setTextColor(getColor(R.color.muted));
        status.setText(R.string.sending);
        Receiver.NETWORK.execute(() -> {
            if (!settings.edit().putString(Receiver.PENDING, text).commit()) {
                runOnUiThread(() -> showRetry(R.string.local_save_failed));
                return;
            }
            try {
                Receiver.Response response = destination.send(text);
                runOnUiThread(() -> showResult(destination, response));
            } catch (IOException | JSONException ignored) {
                runOnUiThread(() -> showRetry(R.string.unknown_send));
            }
        });
    }

    private void showResult(Receiver destination, Receiver.Response response) {
        if (isFinishing() || isDestroyed()) return;
        String result = response.data.optString("result");
        String receipt = response.data.optString("receipt");
        boolean confirmedDelivery = response.status == 200 && receipt.matches("[1-9][0-9]{0,19}");
        String message = response.message(this);
        status.setTextColor(getColor(confirmedDelivery && "sent".equals(result) ? R.color.success : R.color.warning));
        status.setText(message.isEmpty() ? getString(R.string.unknown_send) : message);

        if (response.status == 401) {
            receiver = null;
            send.setText(R.string.setup);
            send.setEnabled(true);
            return;
        }
        if (confirmedDelivery && "sent".equals(result)) {
            Toast.makeText(this, message, Toast.LENGTH_SHORT).show();
            settle(destination, receipt, true);
            finish();
        } else if (confirmedDelivery && "uncertain".equals(result)) {
            send.setVisibility(View.GONE);
            settle(destination, receipt, true);
        } else if (confirmedDelivery) {
            settle(destination, receipt, false);
        } else {
            if (response.status == 400 && "invalid_text".equals(result)) {
                send.setVisibility(View.GONE);
                Receiver.NETWORK.execute(this::clearPending);
            } else {
                enableRetry();
            }
        }
    }

    private void settle(Receiver destination, String receipt, boolean finished) {
        Receiver.NETWORK.execute(() -> {
            // The user has seen the result. Future selections may now start a new send.
            if (finished) clearPending();
            try {
                destination.confirm(receipt);
            } catch (IOException | JSONException ignored) {
                // The receiver will recover the receipt on the next request.
            }
            if (!finished) runOnUiThread(this::enableRetry);
        });
    }

    private void clearPending() {
        if (text.equals(settings.getString(Receiver.PENDING, ""))) {
            settings.edit().remove(Receiver.PENDING).commit();
        }
    }

    private void showRetry(int message) {
        if (isFinishing() || isDestroyed()) return;
        status.setTextColor(getColor(R.color.warning));
        status.setText(message);
        enableRetry();
    }

    private void enableRetry() {
        if (isFinishing() || isDestroyed()) return;
        send.setText(R.string.retry);
        send.setEnabled(true);
    }
}
