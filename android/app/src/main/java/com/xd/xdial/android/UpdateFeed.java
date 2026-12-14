package com.xd.xdial.android;

import android.content.Context;
import android.content.pm.PackageInfo;
import android.content.pm.PackageManager;
import android.content.pm.Signature;
import android.os.Build;
import android.os.Bundle;
import java.io.ByteArrayOutputStream;
import java.io.File;
import java.io.FileOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.io.InterruptedIOException;
import java.net.URL;
import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.util.Arrays;
import java.util.function.IntConsumer;
import javax.net.ssl.HttpsURLConnection;
import org.json.JSONObject;

/** The build selects the origin. A release can only name a content-addressed APK there. */
final class UpdateFeed {
    private static final int MAX_MANIFEST = 32768;
    private static final long MAX_APK = 256L * 1024 * 1024;
    private final Context context;
    private final URL base;
    final PackageInfo installed;

    static UpdateFeed configured(Context context) {
        try {
            PackageManager pm = context.getPackageManager();
            Bundle metadata = pm.getApplicationInfo(context.getPackageName(), PackageManager.GET_META_DATA).metaData;
            String address = metadata == null ? null : metadata.getString("xdial.updateBase");
            if (address == null) return null;
            URL base = new URL(address);
            if (!"https".equals(base.getProtocol()) || !address.endsWith("/")) return null;
            return new UpdateFeed(context.getApplicationContext(), base);
        } catch (IOException | PackageManager.NameNotFoundException unavailable) {
            return null;
        }
    }

    private static int signatureFlags() {
        return Build.VERSION.SDK_INT >= 28 ? PackageManager.GET_SIGNING_CERTIFICATES : PackageManager.GET_SIGNATURES;
    }

    private UpdateFeed(Context context, URL base) throws PackageManager.NameNotFoundException {
        this.context = context;
        this.base = base;
        installed = context.getPackageManager().getPackageInfo(context.getPackageName(), signatureFlags());
    }

    static long code(PackageInfo info) {
        return Build.VERSION.SDK_INT >= 28 ? info.getLongVersionCode() : info.versionCode;
    }

    static final class Release {
        final int code;
        final String name, notes, sha256;
        final long size;

        Release(JSONObject data, JSONObject apk) throws Exception {
            long version = data.getLong("version_code");
            name = data.getString("version_name");
            notes = data.optString("notes", "");
            size = apk.getLong("size");
            sha256 = apk.getString("sha256");
            if (version < 1 || version > 2100000000 || !name.matches("[0-9][0-9A-Za-z.+_-]{0,79}")
                    || notes.length() > 4000 || !sha256.matches("[a-f0-9]{64}") || size <= 0 || size > MAX_APK) {
                throw new IOException("Invalid update metadata");
            }
            code = (int) version;
        }
    }

    private HttpsURLConnection open(String file, long limit) throws IOException {
        HttpsURLConnection connection = (HttpsURLConnection) new URL(base, file).openConnection();
        connection.setInstanceFollowRedirects(false);
        connection.setUseCaches(false);
        connection.setConnectTimeout(10000);
        connection.setReadTimeout(20000);
        connection.setRequestProperty("Accept-Encoding", "identity");
        try {
            if (connection.getResponseCode() != 200 || connection.getContentLengthLong() > limit) {
                throw new IOException("Invalid update response");
            }
            return connection;
        } catch (IOException failure) {
            connection.disconnect();
            throw failure;
        }
    }

    Release check() throws Exception {
        HttpsURLConnection connection = open("latest.json", MAX_MANIFEST);
        ByteArrayOutputStream bytes = new ByteArrayOutputStream();
        try (InputStream in = connection.getInputStream()) {
            byte[] buffer = new byte[4096];
            int count;
            while ((count = in.read(buffer)) != -1) {
                if (Thread.interrupted()) throw new InterruptedIOException();
                if (bytes.size() + count > MAX_MANIFEST) throw new IOException("Oversize manifest");
                bytes.write(buffer, 0, count);
            }
        } finally {
            connection.disconnect();
        }
        JSONObject data = new JSONObject(bytes.toString(StandardCharsets.UTF_8.name()));
        if (data.getInt("schema_version") != 1 || !installed.packageName.equals(data.getString("application_id"))) {
            throw new IOException("Incompatible update channel");
        }
        Signature[] trusted = signers(installed);
        if (trusted == null || trusted.length != 1 || !data.getString("certificate_sha256").equals(
                hex(MessageDigest.getInstance("SHA-256").digest(trusted[0].toByteArray())))) {
            throw new IOException("Incompatible update signing certificate");
        }
        JSONObject packages = data.getJSONObject("packages");
        for (String abi : Build.SUPPORTED_ABIS) {
            if (!packages.has(abi)) continue;
            Release release = new Release(data, packages.getJSONObject(abi));
            return release.code > code(installed) ? release : null;
        }
        throw new IOException("Missing compatible APK");
    }

    private static Signature[] signers(PackageInfo info) {
        if (Build.VERSION.SDK_INT >= 28) {
            return info.signingInfo == null ? null : info.signingInfo.getApkContentsSigners();
        }
        return info.signatures;
    }

    private static String hex(byte[] digest) {
        StringBuilder hex = new StringBuilder();
        for (byte value : digest) hex.append(Integer.toHexString((value & 255) + 256).substring(1));
        return hex.toString();
    }

    private void verify(File file, Release release, byte[] digest) throws IOException {
        if (!release.sha256.equals(hex(digest)) || file.length() != release.size) {
            throw new IOException("APK integrity check failed");
        }
        PackageInfo apk = context.getPackageManager().getPackageArchiveInfo(file.getPath(), signatureFlags());
        Signature[] trusted = signers(installed);
        if (apk == null || !installed.packageName.equals(apk.packageName) || code(apk) != release.code
                || code(apk) <= code(installed) || !release.name.equals(apk.versionName)
                || trusted == null || trusted.length != 1 || !Arrays.equals(trusted, signers(apk))) {
            throw new IOException("APK identity check failed");
        }
    }

    File download(Release release, IntConsumer progress) throws Exception {
        File temporary = File.createTempFile("download-", ".apk", UpdateProvider.directory(context));
        try {
            MessageDigest digest = MessageDigest.getInstance("SHA-256");
            HttpsURLConnection connection = open(release.sha256 + ".apk", release.size);
            try (InputStream in = connection.getInputStream(); FileOutputStream out = new FileOutputStream(temporary)) {
                byte[] buffer = new byte[65536];
                long total = 0;
                int count, previous = -1;
                while ((count = in.read(buffer)) != -1) {
                    if (Thread.interrupted()) throw new InterruptedIOException();
                    total += count;
                    if (total > release.size) throw new IOException("Oversize APK");
                    digest.update(buffer, 0, count);
                    out.write(buffer, 0, count);
                    int percent = (int) (100 * total / release.size);
                    if (percent != previous) progress.accept(percent);
                    previous = percent;
                }
            } finally {
                connection.disconnect();
            }
            verify(temporary, release, digest.digest());
            File verified = new File(temporary.getParentFile(), release.sha256 + ".apk");
            if (!temporary.renameTo(verified)) throw new IOException("Cannot stage APK");
            return verified;
        } finally {
            temporary.delete();
        }
    }
}
