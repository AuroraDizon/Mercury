package app.shell;

import android.content.Context;
import android.net.*;
import android.util.Log;
import java.io.*;
import java.net.InetAddress;
import java.nio.charset.StandardCharsets;
import org.json.*;

/** The program itself: the same one as on a computer, running beside this app and stopping with it. */
final class Engine {
    interface Asks { void ask(String what, String with); }
    private final Context c; private final Asks asks; private Process it; private OutputStream line; private ConnectivityManager.NetworkCallback watch;
    volatile String url = "";

    Engine(Context x, Asks a) { c = x.getApplicationContext(); asks = a; }

    /** Starts it and gives the address of its window, or "" when it won't. It takes a moment, so never on the main thread. */
    synchronized String start(byte[] key) {
        for (String name : new String[]{"libengine.so", "libengine2.so"}) { // the second is built another way, for phones where the first won't start
            File f = new File(c.getApplicationInfo().nativeLibraryDir, name); if (f.isFile() && start(f, key)) return url;
        }
        return "";
    }
    private boolean start(File program, byte[] key) {
        try {
            File d = new File(c.getFilesDir(), "data"); d.mkdirs(); new File(d, "session.json").delete();
            ProcessBuilder b = new ProcessBuilder(program.getPath(), "-phone", "-no-window", "-data", d.getPath()).redirectErrorStream(true); b.environment().put("TMPDIR", c.getCacheDir().getPath());
            Process p = it = b.start(); line = p.getOutputStream(); JSONObject first = new JSONObject().put("DNS", new JSONArray()); if (key != null) first.put("Key", android.util.Base64.encodeToString(key, android.util.Base64.NO_WRAP)); say(first); network();
            BufferedReader r = new BufferedReader(new InputStreamReader(p.getInputStream(), StandardCharsets.UTF_8)); String l;
            while ((l = r.readLine()) != null && !l.startsWith("http://127.0.0.1:")) Log.i("Engine", l);
            if (l == null) throw new IOException("it stopped"); url = l.trim();
            Thread t = new Thread(() -> { try { for (String s; (s = r.readLine()) != null; ) if (s.startsWith("@")) try { JSONObject o = new JSONObject(s.substring(1)); asks.ask(o.getString("do"), o.optString("with")); } catch (JSONException ignored) { } } catch (IOException ignored) { } }, "engine");
            t.setDaemon(true); t.start(); return true;
        } catch (IOException | JSONException | RuntimeException e) { Log.w("Engine", program.getName() + " didn't start", e); stop(); return false; }
    }
    void say(JSONObject o) { OutputStream l = line; if (l != null) try { synchronized (l) { l.write((o + "\n").getBytes(StandardCharsets.UTF_8)); l.flush(); } } catch (IOException ignored) { } }

    /** Android tells only the app which servers know the internet's names. */
    private void network() {
        ConnectivityManager m = c.getSystemService(ConnectivityManager.class); names(m.getLinkProperties(m.getActiveNetwork())); if (watch != null) return;
        m.registerDefaultNetworkCallback(watch = new ConnectivityManager.NetworkCallback() { @Override public void onLinkPropertiesChanged(Network n, LinkProperties l) { names(l); } });
    }
    private void names(LinkProperties l) { if (l == null) return; JSONArray a = new JSONArray(); for (InetAddress i : l.getDnsServers()) a.put(i.getHostAddress()); try { say(new JSONObject().put("DNS", a)); } catch (JSONException ignored) { } }

    void stop() {
        if (watch != null) try { c.getSystemService(ConnectivityManager.class).unregisterNetworkCallback(watch); } catch (RuntimeException ignored) { } watch = null;
        if (line != null) try { line.close(); } catch (IOException ignored) { } if (it != null) it.destroy(); it = null; line = null; url = "";
    }
}
