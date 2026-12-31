package app.shell;

import android.content.*;
import android.security.keystore.*;
import android.util.Base64;
import java.security.*;
import javax.crypto.*;
import javax.crypto.spec.GCMParameterSpec;

/** The key that locks saved passwords. It's kept locked itself, by one that never leaves the phone's key store. */
final class Vault {
    static byte[] key(Context c) {
        try {
            SharedPreferences p = c.getSharedPreferences("vault", 0); KeyStore s = KeyStore.getInstance("AndroidKeyStore"); s.load(null); String kept = p.getString("key", "");
            if (!kept.isEmpty()) { SecretKey k = (SecretKey) s.getKey("vault", null); if (k != null) try { byte[] b = Base64.decode(kept, 0); Cipher x = Cipher.getInstance("AES/GCM/NoPadding"); x.init(Cipher.DECRYPT_MODE, k, new GCMParameterSpec(128, b, 0, 12)); return x.doFinal(b, 12, b.length - 12); } catch (GeneralSecurityException e) { android.util.Log.w("Vault", e); } }
            KeyGenerator g = KeyGenerator.getInstance("AES", "AndroidKeyStore"); g.init(new KeyGenParameterSpec.Builder("vault", KeyProperties.PURPOSE_ENCRYPT | KeyProperties.PURPOSE_DECRYPT).setBlockModes(KeyProperties.BLOCK_MODE_GCM).setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE).build());
            byte[] fresh = new byte[32]; new SecureRandom().nextBytes(fresh); Cipher x = Cipher.getInstance("AES/GCM/NoPadding"); x.init(Cipher.ENCRYPT_MODE, g.generateKey()); byte[] iv = x.getIV(), shut = x.doFinal(fresh), all = new byte[12 + shut.length];
            System.arraycopy(iv, 0, all, 0, 12); System.arraycopy(shut, 0, all, 12, shut.length); p.edit().putString("key", Base64.encodeToString(all, Base64.NO_WRAP)).commit(); return fresh;
        } catch (Exception e) { android.util.Log.w("Vault", e); return null; } // passwords just aren't remembered then
    }
}
