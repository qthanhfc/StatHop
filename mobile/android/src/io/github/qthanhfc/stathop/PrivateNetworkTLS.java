package io.github.qthanhfc.stathop;

import java.io.IOException;
import java.net.Inet4Address;
import java.net.InetAddress;
import java.net.Socket;
import javax.net.ssl.SSLSocketFactory;

// Android's HTTPS client opens a TCP connection and wraps it in a TLS socket.
// Check the actual peer before the client writes the share token. The platform
// still performs its usual certificate and hostname checks for the DNS name.
final class PrivateNetworkTLS extends SSLSocketFactory {
    private final SSLSocketFactory platform;

    PrivateNetworkTLS(SSLSocketFactory platform) {
        this.platform = platform;
    }

    private static Socket requireLAN(Socket socket) throws IOException {
        InetAddress address = socket.getInetAddress();
        if (address instanceof Inet4Address && address.isSiteLocalAddress()) return socket;
        socket.close();
        throw new IOException("PC is outside the private network");
    }

    @Override public String[] getDefaultCipherSuites() { return platform.getDefaultCipherSuites(); }
    @Override public String[] getSupportedCipherSuites() { return platform.getSupportedCipherSuites(); }

    @Override public Socket createSocket(Socket socket, String host, int port, boolean close) throws IOException {
        return platform.createSocket(requireLAN(socket), host, port, close);
    }

    @Override public Socket createSocket(String host, int port) throws IOException {
        return requireLAN(platform.createSocket(host, port));
    }

    @Override public Socket createSocket(String host, int port, InetAddress local, int localPort) throws IOException {
        return requireLAN(platform.createSocket(host, port, local, localPort));
    }

    @Override public Socket createSocket(InetAddress host, int port) throws IOException {
        return requireLAN(platform.createSocket(host, port));
    }

    @Override public Socket createSocket(InetAddress host, int port, InetAddress local, int localPort) throws IOException {
        return requireLAN(platform.createSocket(host, port, local, localPort));
    }
}
