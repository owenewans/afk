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
import java.util.ArrayList;
import java.util.Collections;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Set;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicReference;
import javax.net.ssl.SSLContext;
import javax.net.ssl.SSLSocket;
import javax.net.ssl.SSLSocketFactory;
import javax.net.ssl.TrustManager;
import javax.net.ssl.X509TrustManager;

/**
 * Listens on the phone's loopback and forwards every connection to afkd over
 * TLS, accepting only the certificate whose fingerprint came in the QR code.
 */
final class Proxy {
    static final int PORT = 47717;

    private static Proxy running;

    private final ExecutorService pool = Executors.newCachedThreadPool(r -> {
        Thread t = new Thread(r, "afk-proxy-io");
        t.setDaemon(true);
        return t;
    });
    private final Set<Socket> active = Collections.newSetFromMap(new ConcurrentHashMap<>());

    private volatile ServerSocket server;
    private volatile boolean alive;
    private volatile String[] hosts = new String[0];
    private volatile int port;
    private volatile String pin = "";
    private volatile String good;

    private final Object sslLock = new Object();
    private String sslPin = "";
    private SSLSocketFactory sslFactory;

    static synchronized Proxy get() throws IOException {
        if (running == null || !running.isAlive()) {
            Proxy p = new Proxy();
            p.listen();
            running = p;
        }
        return running;
    }

    static synchronized Proxy getIfRunning() {
        return running != null && running.isAlive() ? running : null;
    }

    private boolean isAlive() {
        ServerSocket s = server;
        return alive && s != null && !s.isClosed();
    }

    void target(String rawHosts, int port, String pin) {
        LinkedHashSet<String> unique = new LinkedHashSet<>();
        if (rawHosts != null) {
            for (String h : rawHosts.split(",")) {
                String trimmed = h.trim();
                if (!trimmed.isEmpty()) unique.add(trimmed);
            }
        }
        String[] next = unique.toArray(new String[0]);
        String nextPin = pin == null ? "" : pin;
        boolean changed = this.port != port || !nextPin.equals(this.pin) || !sameHosts(this.hosts, next);
        this.hosts = next;
        this.port = port;
        this.pin = nextPin;
        if (changed) {
            resetAll();
        }
    }

    private static boolean sameHosts(String[] a, String[] b) {
        if (a.length != b.length) return false;
        for (int i = 0; i < a.length; i++) {
            if (!a[i].equals(b[i])) return false;
        }
        return true;
    }

    /** Clears the remembered host IP after a network switch without killing live sockets. */
    void resetNetwork() {
        this.good = null;
    }

    /** Drops cached host and closes all active tunnels (re-pair or manual reconnect). */
    void resetAll() {
        this.good = null;
        for (Socket s : active) {
            close(s);
        }
    }

    private void listen() throws IOException {
        final ServerSocket ss = new ServerSocket();
        ss.setReuseAddress(true);
        ss.bind(new InetSocketAddress(InetAddress.getByName("127.0.0.1"), PORT));
        this.server = ss;
        this.alive = true;
        Thread accept = new Thread(() -> {
            try {
                while (!ss.isClosed()) {
                    try {
                        final Socket client = ss.accept();
                        pool.execute(() -> serve(client));
                    } catch (IOException e) {
                        if (ss.isClosed()) break;
                        try {
                            Thread.sleep(50);
                        } catch (InterruptedException ie) {
                            break;
                        }
                    }
                }
            } finally {
                alive = false;
                close(ss);
            }
        }, "afk-proxy");
        accept.setDaemon(true);
        accept.start();
    }

    private void serve(Socket client) {
        tune(client);
        active.add(client);
        SSLSocket remote = null;
        try {
            remote = dial();
            final SSLSocket r = remote;
            active.add(r);
            CountDownLatch upDone = new CountDownLatch(1);
            pool.execute(() -> {
                try {
                    pipe(client, r);
                } finally {
                    upDone.countDown();
                }
            });
            pipe(r, client);
            try {
                upDone.await(5, TimeUnit.SECONDS);
            } catch (InterruptedException ignored) {
            }
        } catch (Exception ignored) {
            // the page sees a closed connection and auto-reconnects
        } finally {
            active.remove(client);
            close(client);
            if (remote != null) {
                active.remove(remote);
                close(remote);
            }
        }
    }

    private static void tune(Socket s) {
        try {
            s.setTcpNoDelay(true);
            s.setKeepAlive(true);
        } catch (IOException ignored) {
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
            // Graceful half-close: let the opposite direction finish flushing its HTTP response.
            if (to instanceof SSLSocket) {
                try {
                    to.setSoTimeout(5000);
                } catch (IOException ignored) {
                }
            } else {
                try {
                    to.shutdownOutput();
                } catch (IOException | UnsupportedOperationException ignored) {
                }
            }
        } catch (IOException e) {
            close(from);
            close(to);
        }
    }

    private static void close(Socket s) {
        try {
            if (s != null) s.close();
        } catch (IOException ignored) {
        }
    }

    private static void close(ServerSocket s) {
        try {
            if (s != null) s.close();
        } catch (IOException ignored) {
        }
    }

    private SSLSocketFactory factoryFor(String want) throws Exception {
        synchronized (sslLock) {
            if (sslFactory != null && want.equals(sslPin)) {
                return sslFactory;
            }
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
            sslPin = want;
            sslFactory = ctx.getSocketFactory();
            return sslFactory;
        }
    }

    private SSLSocket dialHost(SSLSocketFactory factory, String host, int targetPort, int connectMs) throws Exception {
        Socket raw = new Socket();
        SSLSocket s = null;
        try {
            raw.connect(new InetSocketAddress(host, targetPort), connectMs);
            tune(raw);
            raw.setSoTimeout(6000);
            s = (SSLSocket) factory.createSocket(raw, host, targetPort, true);
            s.startHandshake();
            s.setSoTimeout(0);
            return s;
        } catch (Exception e) {
            close(s != null ? s : raw);
            throw e;
        }
    }

    private SSLSocket dial() throws Exception {
        final String want = pin;
        final String[] list = hosts;
        final int targetPort = port;
        if (list.length == 0 || want.isEmpty() || targetPort <= 0) {
            throw new IOException("not paired");
        }
        final SSLSocketFactory factory = factoryFor(want);

        String last = good;
        if (last != null) {
            try {
                return dialHost(factory, last, targetPort, 1200);
            } catch (Exception ignored) {
                good = null;
            }
        }

        List<String> candidates = new ArrayList<>(list.length);
        for (String h : list) {
            if (!h.equals(last)) candidates.add(h);
        }
        if (candidates.isEmpty() && last != null) {
            candidates.add(last);
        }
        if (candidates.size() == 1) {
            String host = candidates.get(0);
            SSLSocket s = dialHost(factory, host, targetPort, 2500);
            good = host;
            return s;
        }

        // Race all candidate host IPs in parallel so an unreachable LAN/VPN address never stalls reconnects.
        final AtomicReference<SSLSocket> winner = new AtomicReference<>();
        final AtomicReference<Exception> failure = new AtomicReference<>(new IOException("unreachable"));
        final CountDownLatch firstOrAll = new CountDownLatch(1);
        final CountDownLatch remaining = new CountDownLatch(candidates.size());

        for (final String host : candidates) {
            pool.execute(() -> {
                try {
                    SSLSocket s = dialHost(factory, host, targetPort, 2500);
                    if (winner.compareAndSet(null, s)) {
                        good = host;
                        firstOrAll.countDown();
                    } else {
                        close(s);
                    }
                } catch (Exception e) {
                    failure.set(e);
                } finally {
                    remaining.countDown();
                    if (remaining.getCount() == 0) {
                        firstOrAll.countDown();
                    }
                }
            });
        }
        firstOrAll.await(4000, TimeUnit.MILLISECONDS);
        SSLSocket won = winner.get();
        if (won != null) return won;
        throw failure.get();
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
