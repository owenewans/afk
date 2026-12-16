package dev.owenewans.afk;

import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.net.InetAddress;
import java.net.InetSocketAddress;
import java.net.ServerSocket;
import java.net.Socket;
import java.security.MessageDigest;
import java.security.cert.CertificateException;
import java.security.cert.X509Certificate;
import javax.net.ssl.SSLContext;
import javax.net.ssl.SSLSocket;
import javax.net.ssl.TrustManager;
import javax.net.ssl.X509TrustManager;

/**
 * Listens on the phone's loopback and forwards every connection to afkd over
 * TLS, accepting only the certificate whose fingerprint came in the QR code.
 */
final class Proxy {
    static final int PORT = 47717;

    private static Proxy running;

    private volatile String[] hosts = new String[0];
    private volatile int port;
    private volatile String pin = "";
    private volatile String good;

    static synchronized Proxy get() throws IOException {
        if (running == null) {
            Proxy p = new Proxy();
            p.listen();
            running = p;
        }
        return running;
    }

    void target(String hosts, int port, String pin) {
        this.hosts = hosts.split(",");
        this.port = port;
        this.pin = pin;
        this.good = null;
    }

    private void listen() throws IOException {
        final ServerSocket server = new ServerSocket();
        server.setReuseAddress(true);
        server.bind(new InetSocketAddress(InetAddress.getByName("127.0.0.1"), PORT));
        new Thread(() -> {
            for (;;) {
                try {
                    final Socket client = server.accept();
                    new Thread(() -> serve(client)).start();
                } catch (IOException e) {
                    return;
                }
            }
        }, "afk-proxy").start();
    }

    private void serve(Socket client) {
        try (Socket local = client; SSLSocket remote = dial()) {
            Thread up = new Thread(() -> pipe(local, remote));
            up.start();
            pipe(remote, local);
            up.join();
        } catch (Exception ignored) {
            // the page sees a closed connection and shows "No connection"
        }
    }

    private static void pipe(Socket from, Socket to) {
        byte[] buf = new byte[16384];
        try {
            InputStream in = from.getInputStream();
            OutputStream out = to.getOutputStream();
            for (int n; (n = in.read(buf)) >= 0; ) {
                out.write(buf, 0, n);
                out.flush();
            }
        } catch (IOException ignored) {
        }
        close(from);
        close(to);
    }

    private static void close(Socket s) {
        try {
            s.close();
        } catch (IOException ignored) {
        }
    }

    private SSLSocket dial() throws Exception {
        final String want = pin;
        SSLContext ctx = SSLContext.getInstance("TLS");
        ctx.init(null, new TrustManager[]{new X509TrustManager() {
            public void checkClientTrusted(X509Certificate[] chain, String type) throws CertificateException {
                throw new CertificateException();
            }

            public void checkServerTrusted(X509Certificate[] chain, String type) throws CertificateException {
                if (chain.length == 0 || !fingerprint(chain[0]).equals(want)) {
                    throw new CertificateException("not the computer that was paired");
                }
            }

            public X509Certificate[] getAcceptedIssuers() {
                return new X509Certificate[0];
            }
        }}, null);

        String last = good;
        String[] order = hosts;
        if (last != null) {
            order = new String[hosts.length + 1];
            order[0] = last;
            System.arraycopy(hosts, 0, order, 1, hosts.length);
        }
        Exception failure = new IOException("not paired");
        for (String host : order) {
            Socket raw = new Socket();
            try {
                raw.connect(new InetSocketAddress(host, port), 2500);
                raw.setSoTimeout(8000);
                SSLSocket s = (SSLSocket) ctx.getSocketFactory().createSocket(raw, host, port, true);
                s.startHandshake();
                s.setSoTimeout(0);
                good = host;
                return s;
            } catch (Exception e) {
                close(raw);
                failure = e;
            }
        }
        throw failure;
    }

    private static String fingerprint(X509Certificate c) throws CertificateException {
        try {
            StringBuilder out = new StringBuilder();
            for (byte b : MessageDigest.getInstance("SHA-256").digest(c.getEncoded())) {
                out.append(String.format("%02x", b));
            }
            return out.toString();
        } catch (Exception e) {
            throw new CertificateException(e);
        }
    }
}
