package com.xd.xdial.android;

import java.io.File;
import java.io.FileOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.io.InterruptedIOException;
import java.net.URL;
import java.security.MessageDigest;
import java.security.NoSuchAlgorithmException;
import java.util.Enumeration;
import java.util.zip.ZipEntry;
import java.util.zip.ZipFile;

/** A flat feed can only reference the sibling downloads directory in the same site. */
final class UpdateArchive {
    static final long LIMIT = 256L * 1024 * 1024;

    static URL downloadURL(URL base, String address, int version) throws IOException {
        String prefix = new URL(base, "../downloads/").toExternalForm();
        if (!base.getPath().endsWith("/android/") || !address.startsWith(prefix)
                || !address.substring(prefix.length()).matches("[A-Za-z0-9][A-Za-z0-9._-]{0,150}[.]apk[.]zip")) {
            throw new IOException("Unexpected archive URL");
        }
        return new URL(address + "?v=" + version);
    }

    static MessageDigest digest() {
        try {
            return MessageDigest.getInstance("SHA-256");
        } catch (NoSuchAlgorithmException impossible) {
            throw new AssertionError(impossible);
        }
    }

    static String hex(byte[] digest) {
        StringBuilder hex = new StringBuilder();
        for (byte value : digest) hex.append(Integer.toHexString((value & 255) + 256).substring(1));
        return hex.toString();
    }

    // The manifest supplies both digests. Never trust a checksum supplied inside the ZIP.
    static void extract(File archive, File target, String expected) throws IOException {
        try (ZipFile zip = new ZipFile(archive)) {
            if (zip.size() > 2) throw new IOException("Unexpected ZIP contents");
            Enumeration<? extends ZipEntry> entries = zip.entries();
            ZipEntry apk = null;
            while (entries.hasMoreElements()) {
                ZipEntry entry = entries.nextElement();
                if (entry.getName().equals("SHA256SUMS.txt") && entry.getSize() <= 4096) continue;
                if (apk != null || !entry.getName().matches("[A-Za-z0-9][A-Za-z0-9._-]{0,150}[.]apk")
                        || entry.getSize() <= 0 || entry.getSize() > LIMIT) {
                    throw new IOException("Invalid APK entry");
                }
                apk = entry;
            }
            if (apk == null) throw new IOException("Missing APK");
            MessageDigest sha = digest();
            try (InputStream in = zip.getInputStream(apk); FileOutputStream out = new FileOutputStream(target)) {
                byte[] buffer = new byte[65536];
                int count;
                long total = 0;
                while ((count = in.read(buffer)) != -1) {
                    if (Thread.interrupted()) throw new InterruptedIOException();
                    total += count;
                    if (total > apk.getSize()) throw new IOException("Oversize APK");
                    sha.update(buffer, 0, count);
                    out.write(buffer, 0, count);
                }
                if (total != apk.getSize() || !hex(sha.digest()).equals(expected)) {
                    throw new IOException("Invalid APK digest");
                }
            }
        }
    }
}
