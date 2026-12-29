package android

import "testing"

// TestSystemProxyJava runs SystemProxy.java with a ProxySelector of its own and reads the replies it writes.
func TestSystemProxyJava(t *testing.T) {
	runJava(t, "SystemProxyCheck", systemProxyCheck, "Protocol.java", "SystemProxy.java")
}

const systemProxyCheck = `package dev.oneo.nsgo;

import java.io.ByteArrayInputStream;
import java.io.DataInputStream;
import java.io.IOException;
import java.net.InetSocketAddress;
import java.net.Proxy;
import java.net.ProxySelector;
import java.net.SocketAddress;
import java.net.URI;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;
import java.util.concurrent.ArrayBlockingQueue;
import java.util.concurrent.BlockingQueue;
import java.util.concurrent.TimeUnit;

final class SystemProxyCheck {
    static String ask(int id, String url) throws Exception {
        BlockingQueue<byte[]> replies = new ArrayBlockingQueue<>(1);
        SystemProxy.handle(id, url, replies::add);
        byte[] reply = replies.poll(10, TimeUnit.SECONDS);
        if (reply == null) throw new AssertionError("no reply for " + url);
        DataInputStream in = new DataInputStream(new ByteArrayInputStream(reply));
        if (in.readInt() != id) throw new AssertionError("another request's reply");
        String error = Protocol.readString(in);
        List<String> proxies = new ArrayList<>();
        for (int n = in.readInt(); n > 0; n--) proxies.add(Protocol.readString(in));
        if (in.available() != 0) throw new AssertionError("bytes left in the reply");
        return error + proxies;
    }

    static void check(String got, String want) {
        if (!got.equals(want)) throw new AssertionError("got " + got + ", want " + want);
    }

    public static void main(String[] args) throws Exception {
        ProxySelector.setDefault(new ProxySelector() {
            @Override
            public List<Proxy> select(URI uri) {
                switch (uri.getHost()) {
                    case "direct.example":
                        return Arrays.asList(Proxy.NO_PROXY);
                    case "socks.example":
                        return Arrays.asList(new Proxy(Proxy.Type.SOCKS, InetSocketAddress.createUnresolved("2001:db8::1", 1080)));
                    default:
                        return Arrays.asList(new Proxy(Proxy.Type.HTTP, InetSocketAddress.createUnresolved("proxy.example", 8080)), Proxy.NO_PROXY);
                }
            }

            @Override
            public void connectFailed(URI uri, SocketAddress address, IOException failure) {}
        });
        check(ask(1, "https://api.example.com/"), "[http://proxy.example:8080, direct://]");
        check(ask(2, "http://direct.example/"), "[direct://]");
        check(ask(3, "http://socks.example/"), "[socks5://[2001:db8::1]:1080]");
        check(ask(4, "not a URL"), "java.lang.IllegalArgumentException[]");
        ProxySelector.setDefault(null);
        check(ask(5, "https://api.example.com/"), "[]");
        System.out.println("ok");
    }
}
`
