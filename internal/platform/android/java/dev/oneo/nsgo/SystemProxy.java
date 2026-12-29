package dev.oneo.nsgo;

import java.io.ByteArrayOutputStream;
import java.io.DataOutputStream;
import java.io.IOException;
import java.net.InetSocketAddress;
import java.net.Proxy;
import java.net.ProxySelector;
import java.net.URI;
import java.util.ArrayList;
import java.util.List;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;

/**
 * Answers package systemproxy with the proxies ProxySelector gives a URL, off the pipe's thread, as the network's PAC
 * file may run for it (EXT_SYSTEM_PROXY, SYSTEM_PROXY_REPLY). Android keeps the default selector at the current
 * network's settings.
 */
final class SystemProxy {
    private SystemProxy() {}

    interface Reporter {
        void report(byte[] reply);
    }

    private static final ExecutorService SELECTORS = Executors.newCachedThreadPool(r -> {
        Thread t = new Thread(r, "nsgo-system-proxy");
        t.setDaemon(true);
        return t;
    });

    /** Answers request id on a thread of its own. */
    static void handle(int id, String url, Reporter reporter) {
        SELECTORS.execute(() -> {
            List<String> proxies = new ArrayList<>();
            String error = "";
            try {
                ProxySelector selector = ProxySelector.getDefault();
                if (selector != null) {
                    for (Proxy proxy : selector.select(URI.create(url))) proxies.add(url(proxy));
                }
            } catch (RuntimeException failure) {
                // Its message names the URL asked for.
                proxies.clear();
                error = failure.getClass().getName();
            }
            reporter.report(reply(id, error, proxies));
        });
    }

    private static String url(Proxy proxy) {
        if (proxy.type() == Proxy.Type.DIRECT || !(proxy.address() instanceof InetSocketAddress)) return "direct://";
        InetSocketAddress address = (InetSocketAddress) proxy.address();
        String host = address.getHostString();
        if (host.indexOf(':') >= 0) host = "[" + host + "]";
        return (proxy.type() == Proxy.Type.SOCKS ? "socks5://" : "http://") + host + ":" + address.getPort();
    }

    /** SYSTEM_PROXY_REPLY's payload: ID, error ("" for none), then the proxies' URLs in the order to try them. */
    private static byte[] reply(int id, String error, List<String> proxies) {
        ByteArrayOutputStream bytes = new ByteArrayOutputStream();
        DataOutputStream out = new DataOutputStream(bytes);
        try {
            out.writeInt(id);
            Protocol.writeString(out, error);
            out.writeInt(proxies.size());
            for (String proxy : proxies) Protocol.writeString(out, proxy);
        } catch (IOException impossible) {
            throw new AssertionError(impossible);
        }
        return bytes.toByteArray();
    }
}
