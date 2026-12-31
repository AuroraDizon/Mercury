package app.shell;

import android.content.*;
import android.database.*;
import android.net.Uri;
import android.os.ParcelFileDescriptor;
import android.provider.OpenableColumns;
import android.webkit.MimeTypeMap;
import java.io.*;
import java.util.*;
import java.util.concurrent.ConcurrentHashMap;

/** Lets another app open one file, and only the one that was picked. */
public final class Share extends ContentProvider {
    private static final Map<String, File> files = new ConcurrentHashMap<>();
    static Uri of(Context c, File f) { String id = UUID.randomUUID().toString(); files.put(id, f); return new Uri.Builder().scheme("content").authority(c.getPackageName() + ".share").appendPath(id).appendPath(f.getName()).build(); }
    static String type(String name) { int i = name.lastIndexOf('.'); String t = i < 0 ? null : MimeTypeMap.getSingleton().getMimeTypeFromExtension(name.substring(i + 1).toLowerCase(Locale.ROOT)); return t == null ? "application/octet-stream" : t; }
    private static File file(Uri u) throws FileNotFoundException { File f = u.getPathSegments().isEmpty() ? null : files.get(u.getPathSegments().get(0)); if (f == null) throw new FileNotFoundException(); return f; }

    @Override public boolean onCreate() { return true; }
    @Override public ParcelFileDescriptor openFile(Uri u, String mode) throws FileNotFoundException { return ParcelFileDescriptor.open(file(u), ParcelFileDescriptor.parseMode(mode)); }
    @Override public String getType(Uri u) { try { return type(file(u).getName()); } catch (FileNotFoundException e) { return null; } }
    @Override public Cursor query(Uri u, String[] want, String s, String[] a, String o) {
        try { File f = file(u); MatrixCursor m = new MatrixCursor(new String[]{OpenableColumns.DISPLAY_NAME, OpenableColumns.SIZE}); m.addRow(new Object[]{f.getName(), f.length()}); return m; } catch (FileNotFoundException e) { return null; }
    }
    @Override public Uri insert(Uri u, ContentValues v) { return null; }
    @Override public int delete(Uri u, String s, String[] a) { return 0; }
    @Override public int update(Uri u, ContentValues v, String s, String[] a) { return 0; }
}
