package io.github.qthanhfc.stathop;

import android.content.Context;
import android.content.SharedPreferences;
import org.json.JSONException;
import org.json.JSONObject;
import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.net.HttpURLConnection;
import java.net.InetAddress;
import java.net.Proxy;
import java.net.URI;
import java.net.URL;
import java.nio.charset.StandardCharsets;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import javax.net.ssl.HttpsURLConnection;

final class Receiver {
    static final ExecutorService NETWORK = Executors.newSingleThreadExecutor();
    static final String LINK = "link";
    static final String NAME = "name";
    static final String PENDING = "pending";

    private final URL endpoint;
    private final String token;

    private Receiver(URL endpoint, String token) {
        this.endpoint = endpoint;
        this.token = token;
    }

    static SharedPreferences settings(Context context) {
        return context.getSharedPreferences("stathop", Context.MODE_PRIVATE);
    }

    static Receiver fromLink(String link) {
        try {
            URI uri = URI.create(link.trim());
            String scheme = uri.getScheme();
            String host = uri.getHost();
            int port = uri.getPort();
            String token = uri.getRawFragment();
            if (!"http".equals(scheme) && !"https".equals(scheme)) return null;
            if (host == null || !(isPrivateIPv4(host) || ("https".equals(scheme) && isDNSName(host)))
                    || port < 1 || port > 65535 || !"/".equals(uri.getRawPath())
                    || uri.getRawQuery() != null || uri.getRawUserInfo() != null
                    || token == null || !token.matches("svs_[A-Za-z0-9_-]{32}")) {
                return null;
            }
            return new Receiver(new URL(scheme, host, port, "/api/share"), token);
        } catch (IllegalArgumentException | IOException ignored) {
            return null;
        }
    }

    private static boolean isPrivateIPv4(String host) {
        String[] parts = host.split("\\.", -1);
        if (parts.length != 4) return false;
        int[] octets = new int[4];
        for (int i = 0; i < parts.length; i++) {
            if (!parts[i].matches("0|[1-9][0-9]{0,2}")) return false;
            octets[i] = Integer.parseInt(parts[i]);
            if (octets[i] > 255) return false;
        }
        return octets[0] == 10 || (octets[0] == 192 && octets[1] == 168)
                || (octets[0] == 172 && octets[1] >= 16 && octets[1] <= 31);
    }

    private static boolean isDNSName(String host) {
        return host.length() <= 253 && host.matches(
                "(?i)(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\\.)+[a-z](?:[a-z0-9-]{0,61}[a-z0-9])?");
    }

    Response check() throws IOException, JSONException {
        return request(null);
    }

    Response send(String text) throws IOException, JSONException {
        return request(new JSONObject().put("text", text));
    }

    void confirm(String receipt) throws IOException, JSONException {
        request(new JSONObject().put("confirm", receipt));
    }

    private Response request(JSONObject payload) throws IOException, JSONException {
        HttpURLConnection connection = (HttpURLConnection) endpoint.openConnection(Proxy.NO_PROXY);
        try {
            if (connection instanceof HttpsURLConnection && !isPrivateIPv4(endpoint.getHost())) {
                for (InetAddress address : InetAddress.getAllByName(endpoint.getHost())) {
                    if (!isPrivateIPv4(address.getHostAddress())) throw new IOException("PC is outside the private network");
                }
                HttpsURLConnection secure = (HttpsURLConnection) connection;
                secure.setSSLSocketFactory(new PrivateNetworkTLS(secure.getSSLSocketFactory()));
            }
            connection.setInstanceFollowRedirects(false);
            connection.setUseCaches(false);
            connection.setConnectTimeout(5000);
            connection.setReadTimeout(payload == null ? 5000 : 28000);
            connection.setRequestProperty("Authorization", "Bearer " + token);
            connection.setRequestProperty("Accept", "application/json");
            if (payload != null) {
                byte[] bytes = payload.toString().getBytes(StandardCharsets.UTF_8);
                connection.setRequestMethod("POST");
                connection.setRequestProperty("Content-Type", "application/json");
                connection.setFixedLengthStreamingMode(bytes.length);
                connection.setDoOutput(true);
                try (OutputStream output = connection.getOutputStream()) {
                    output.write(bytes);
                }
            }
            int status = connection.getResponseCode();
            try (InputStream input = status < 400 ? connection.getInputStream() : connection.getErrorStream()) {
                if (input == null) throw new IOException("Missing StatHop response");
                ByteArrayOutputStream body = new ByteArrayOutputStream();
                byte[] buffer = new byte[1024];
                int length;
                while ((length = input.read(buffer)) != -1) {
                    if (body.size() + length > 8192) throw new IOException("Oversized StatHop response");
                    body.write(buffer, 0, length);
                }
                String json = new String(body.toByteArray(), StandardCharsets.UTF_8);
                return new Response(status, new JSONObject(json));
            }
        } finally {
            connection.disconnect();
        }
    }

    static final class Response {
        final int status;
        final JSONObject data;

        Response(int status, JSONObject data) {
            this.status = status;
            this.data = data;
        }

        String message(Context context) {
            return data.optString(context.getString(R.string.message_key));
        }
    }
}
