package dev.oneo.nsgo;

import android.content.Context;
import java.io.ByteArrayOutputStream;
import java.io.DataOutputStream;
import java.io.File;
import java.io.IOException;
import java.util.ArrayList;
import java.util.Collections;
import java.util.List;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.TimeUnit;

/** Views hear that their app stopped by itself, from a real child that exits, is killed, breaks the pipe or says so and runs on, and hear nothing when the host destroys the engine. */
public final class AppStoppedCheck {
    public static void main(String[] args) throws Exception {
        if (args.length != 0) {
            child(args[0]);
            return;
        }
        check(run("exit", false).equals(List.of("stopped null", "ended")), "a child that exits");
        check(run("wait", true).equals(List.of("stopped null", "ended")), "a killed child");
        List<String> corrupt = run("corrupt", false);
        check(corrupt.size() == 2 && corrupt.get(0).startsWith("stopped ") && !corrupt.get(0).equals("stopped null") && corrupt.get(1).equals("ended"),
                "a corrupt pipe: " + corrupt);
        fault();
        destroy();
    }

    private static void child(String scenario) throws Exception {
        DataOutputStream out = new DataOutputStream(System.out);
        switch (scenario) {
            case "exit": return;
            case "corrupt":
                out.writeByte(Protocol.HOST_CALL);
                out.writeInt(-1);
                out.flush();
                break;
            case "fault": {
                ByteArrayOutputStream bytes = new ByteArrayOutputStream();
                DataOutputStream d = new DataOutputStream(bytes);
                d.writeByte(Protocol.CALL_STOPPED);
                Protocol.writeString(d, "engine fault");
                out.writeByte(Protocol.HOST_CALL);
                out.writeInt(bytes.size());
                bytes.writeTo(out);
                out.flush();
                break;
            }
            default:
        }
        Thread.sleep(60_000);
    }

    /** Records what a view hears. */
    private static final class View implements NsgoEngine.Listener {
        final List<String> heard = Collections.synchronizedList(new ArrayList<>());
        final CountDownLatch stopped = new CountDownLatch(1), ended = new CountDownLatch(1);
        public void onMessage(int kind, byte[] payload) { heard.add("message " + kind); }
        public void onAppStopped(String reason) { heard.add("stopped " + reason); stopped.countDown(); }
        public void onProcessEnded(IOException error) { heard.add("ended"); ended.countDown(); }
        public void onLog(String line) {}
    }

    private static NsgoEngine start(String scenario) throws Exception {
        String java = new File(System.getProperty("java.home"), "bin/java").getPath();
        ProcessBuilder builder = new ProcessBuilder(java, "-Xmx32m", "-cp", System.getProperty("java.class.path"),
                AppStoppedCheck.class.getName(), scenario);
        builder.environment().remove("NSGO_TEST_RUN");
        NsgoEngine engine = new NsgoEngine(new Context());
        engine.start(builder);
        return engine;
    }

    private static List<String> run(String scenario, boolean kill) throws Exception {
        NsgoEngine engine = start(scenario);
        View view = new View();
        engine.attach(view);
        try {
            if (kill) ProcessHandle.current().children().forEach(ProcessHandle::destroyForcibly);
            check(view.ended.await(10, TimeUnit.SECONDS), scenario + ": the process did not end");
            return new ArrayList<>(view.heard);
        } finally {
            engine.destroy();
        }
    }

    /** An app whose engine faulted leaves its process running: every view of it hears, one attached later can ask, and the host's destroy then adds nothing. */
    private static void fault() throws Exception {
        NsgoEngine engine = start("fault");
        View first = new View(), second = new View();
        // The reader starts with the first view, so the second is attached under the engine's lock.
        synchronized (engine) {
            engine.attach(first);
            engine.attachSurface(engine.allocateSurfaceId(), second);
        }
        check(first.stopped.await(10, TimeUnit.SECONDS) && second.stopped.await(10, TimeUnit.SECONDS), "a view did not hear of the fault");
        check("engine fault".equals(engine.stopReason()), "the engine forgot why its app stopped");
        check(engine.isAlive() && !engine.destroyed(), "the fault ended the process");
        engine.destroy();
        check(first.ended.await(10, TimeUnit.SECONDS) && second.ended.await(10, TimeUnit.SECONDS), "destroy did not end the process");
        check(first.heard.equals(List.of("stopped engine fault", "ended")), "the first view heard " + first.heard);
        check(second.heard.equals(List.of("stopped engine fault", "ended")), "the second view heard " + second.heard);
    }

    private static void destroy() throws Exception {
        NsgoEngine engine = start("wait");
        View view = new View();
        engine.attach(view);
        engine.destroy();
        check(view.ended.await(10, TimeUnit.SECONDS), "destroy did not end the process");
        check(view.heard.equals(List.of("ended")), "a view of a destroyed engine heard " + view.heard);
        check(engine.destroyed(), "destroy was not recorded");
    }

    private static void check(boolean ok, String why) {
        if (!ok) throw new AssertionError(why);
    }
}
