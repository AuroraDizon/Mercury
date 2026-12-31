package app.shell;

import android.Manifest;
import android.annotation.SuppressLint;
import android.app.*;
import android.content.*;
import android.content.pm.PackageManager;
import android.graphics.Insets;
import android.net.Uri;
import android.os.*;
import android.provider.*;
import android.view.*;
import android.webkit.*;
import android.widget.*;
import java.io.*;
import org.json.*;

/** The screen: the program's own window, shown in this app. */
public final class Main extends Activity {
    private WebView web; private TextView note; private Engine engine; private boolean allowed, sent;

    @SuppressLint("SetJavaScriptEnabled")
    @Override protected void onCreate(Bundle b) {
        super.onCreate(b); int night = 0xFF05060A; boolean test = (getApplicationInfo().flags & android.content.pm.ApplicationInfo.FLAG_DEBUGGABLE) != 0; if (test) WebView.setWebContentsDebuggingEnabled(true);
        FrameLayout root = new FrameLayout(this); root.setBackgroundColor(night); web = new WebView(this); web.setBackgroundColor(night); root.addView(web);
        note = new TextView(this); note.setGravity(Gravity.CENTER); note.setTextSize(17); note.setTextColor(0xFFD5DAE6); note.setPadding(60, 60, 60, 60); note.setText("Opening…"); root.addView(note); setContentView(root);
        if (Build.VERSION.SDK_INT >= 30) { getWindow().setDecorFitsSystemWindows(false); root.setOnApplyWindowInsetsListener((v, w) -> { Insets i = w.getInsets(WindowInsets.Type.systemBars() | WindowInsets.Type.displayCutout() | WindowInsets.Type.ime()); v.setPadding(i.left, i.top, i.right, i.bottom); return WindowInsets.CONSUMED; }); }
        WebSettings s = web.getSettings(); s.setJavaScriptEnabled(true); s.setDomStorageEnabled(true); s.setAllowFileAccess(false); s.setAllowContentAccess(false); s.setTextZoom(100); s.setUserAgentString(s.getUserAgentString() + " SollessPhone"); web.setOverScrollMode(View.OVER_SCROLL_NEVER);
        web.addJavascriptInterface(new Clip(), "PhoneClip");
        web.setWebViewClient(new WebViewClient() {
            private boolean ours(Uri u) { Uri own = Uri.parse(engine.url); return "http".equals(u.getScheme()) && "127.0.0.1".equals(u.getHost()) && u.getPort() == own.getPort(); }
            @Override public boolean shouldOverrideUrlLoading(WebView v, WebResourceRequest r) { return !ours(r.getUrl()); } // nothing else is ever shown in here
            @Override public void onPageFinished(WebView v, String u) { note.setVisibility(View.GONE); }
            @Override public boolean onRenderProcessGone(WebView v, RenderProcessGoneDetail d) { recreate(); return true; }
        });
        web.setWebChromeClient(new WebChromeClient());
        engine = new Engine(this, (what, with) -> runOnUiThread(() -> { if (what.equals("open")) open(with); else if (what.equals("pick")) pick(); }));
        allowed = mayUseFiles(); if (!allowed && !getPreferences(0).getBoolean("asked", false)) askForFiles();
        new Thread(() -> { String u = engine.start(Vault.key(this)); runOnUiThread(() -> { if (isDestroyed()) return; if (u.isEmpty()) note.setText(getApplicationInfo().loadLabel(getPackageManager()) + " couldn’t start on this phone."); else web.loadUrl(u); }); }, "start").start();
    }

    private boolean mayUseFiles() { return Build.VERSION.SDK_INT >= 30 ? Environment.isExternalStorageManager() : checkSelfPermission(Manifest.permission.WRITE_EXTERNAL_STORAGE) == PackageManager.PERMISSION_GRANTED; }
    private void askForFiles() {
        getPreferences(0).edit().putBoolean("asked", true).apply(); CharSequence name = getApplicationInfo().loadLabel(getPackageManager());
        new AlertDialog.Builder(this).setTitle("Files on this phone").setMessage(name + " can show, copy and move the files on this phone. Android asks you to allow that on its next page. Nothing leaves the phone unless you copy it to a server.")
            .setPositiveButton("Continue", (d, n) -> { if (Build.VERSION.SDK_INT < 30) requestPermissions(new String[]{Manifest.permission.WRITE_EXTERNAL_STORAGE, Manifest.permission.READ_EXTERNAL_STORAGE}, 2); else try { startActivity(new Intent(Settings.ACTION_MANAGE_APP_ALL_FILES_ACCESS_PERMISSION, Uri.fromParts("package", getPackageName(), null))); } catch (ActivityNotFoundException e) { startActivity(new Intent(Settings.ACTION_MANAGE_ALL_FILES_ACCESS_PERMISSION)); } })
            .setNegativeButton("Not now", null).show();
    }
    @Override protected void onResume() { super.onResume(); web.onResume(); if (allowed != mayUseFiles()) { allowed = !allowed; run("window.App&&App.filesAllowed&&App.filesAllowed()"); } }
    @Override public void onRequestPermissionsResult(int n, String[] p, int[] r) { super.onRequestPermissionsResult(n, p, r); if (allowed != mayUseFiles()) { allowed = !allowed; run("window.App&&App.filesAllowed&&App.filesAllowed()"); } }
    private void run(String js) { web.evaluateJavascript(js, null); }

    private void open(String what) {
        try {
            if (what.startsWith("https://") || what.startsWith("http://")) { startActivity(new Intent(Intent.ACTION_VIEW, Uri.parse(what))); return; }
            File f = new File(what); Intent i = new Intent(Intent.ACTION_VIEW).setDataAndType(Share.of(this, f), Share.type(f.getName())).addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION | Intent.FLAG_GRANT_WRITE_URI_PERMISSION); startActivity(Intent.createChooser(i, f.getName()));
        } catch (RuntimeException e) { Toast.makeText(this, "No app on this phone opens that.", Toast.LENGTH_LONG).show(); }
    }

    /** A key file: a copy goes into the app's own folder, which other apps can't read. */
    private void pick() { try { startActivityForResult(new Intent(Intent.ACTION_OPEN_DOCUMENT).setType("*/*").addCategory(Intent.CATEGORY_OPENABLE), 3); } catch (RuntimeException e) { picked(""); } }
    private void picked(String p) { new Thread(() -> { try { engine.say(new JSONObject().put("Picked", p)); } catch (JSONException ignored) { } }).start(); }
    @Override protected void onActivityResult(int n, int ok, Intent i) {
        super.onActivityResult(n, ok, i); if (n != 3) return; Uri u = i == null ? null : i.getData(); if (ok != RESULT_OK || u == null) { picked(""); return; }
        String name = "key"; try (android.database.Cursor q = getContentResolver().query(u, null, null, null, null)) { if (q != null && q.moveToFirst()) { int k = q.getColumnIndex(OpenableColumns.DISPLAY_NAME); if (k >= 0 && q.getString(k) != null) name = q.getString(k); } } catch (RuntimeException ignored) { }
        File d = new File(getFilesDir(), "keys"), f = new File(d, name.replaceAll("[^\\w.-]", "_").replaceAll("^\\.+", "_")); d.mkdirs();
        try (InputStream in = getContentResolver().openInputStream(u); OutputStream o = new FileOutputStream(f)) { byte[] b = new byte[8192]; int all = 0; for (int k; (k = in.read(b)) > 0; ) { if ((all += k) > 1 << 20) throw new IOException("too big for a key"); o.write(b, 0, k); } picked(f.getPath()); }
        catch (IOException | RuntimeException e) { f.delete(); picked(""); Toast.makeText(this, "That file couldn’t be read as a key.", Toast.LENGTH_LONG).show(); }
    }

    /** Android's web view doesn't let a page read the clipboard. This only answers while the app is in front. */
    private final class Clip { @JavascriptInterface public String read() { if (!hasWindowFocus()) return ""; ClipData d = getSystemService(ClipboardManager.class).getPrimaryClip(); CharSequence s = d == null || d.getItemCount() == 0 ? null : d.getItemAt(0).coerceToText(Main.this); return s == null ? "" : s.toString(); }
        @JavascriptInterface public void write(String s) { getSystemService(ClipboardManager.class).setPrimaryClip(ClipData.newPlainText("", s)); } }

    /** Back closes what's open, then goes a folder up. At the top it closes the app, unless something is still running. */
    @SuppressWarnings("deprecation") @Override public void onBackPressed() { web.evaluateJavascript("window.App&&App.back?App.back():''", r -> { if ("\"busy\"".equals(r)) moveTaskToBack(true); else if (!"true".equals(r)) finish(); }); }
    @Override protected void onPause() { super.onPause(); web.onPause(); }
    @Override protected void onDestroy() { engine.stop(); web.destroy(); super.onDestroy(); }
}
