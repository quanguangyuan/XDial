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

/** The build selects the origin. The manifest cannot change the origin or signing identity. */
final class UpdateFeed {
    private static final String EMPLOYEE = "employee";
    private static final int MAX_MANIFEST = 32768;
    static final class AccessDenied extends IOException {}
    private final Context context;
    private final URL base;
    final PackageInfo installed;

    static UpdateFeed configured(Context context) {
        try {
            PackageManager pm = context.getPackageManager();
            Bundle metadata = pm.getApplicationInfo(context.getPackageName(), PackageManager.GET_META_DATA).metaData;
            if (!employee(metadata)) return null;
            String address = metadata.getString("xdial.updateBase");
            if (address == null) return null;
            URL base = new URL(address);
            if (!"https".equals(base.getProtocol()) || !address.endsWith("/")) return null;
            return new UpdateFeed(context.getApplicationContext(), base);
        } catch (IOException | PackageManager.NameNotFoundException unavailable) {
            return null;
        }
    }

    private static boolean employee(Bundle metadata) {
        return metadata != null && EMPLOYEE.equals(metadata.getString("xdial.channel"));
    }

    private static int signatureFlags() {
        return Build.VERSION.SDK_INT >= 28 ? PackageManager.GET_SIGNING_CERTIFICATES : PackageManager.GET_SIGNATURES;
    }

    private UpdateFeed(Context context, URL base) throws PackageManager.NameNotFoundException {
        this.context = context;
        this.base = base;
        installed = context.getPackageManager().getPackageInfo(context.getPackageName(), signatureFlags() | PackageManager.GET_META_DATA);
    }

    static long code(PackageInfo info) {
        return Build.VERSION.SDK_INT >= 28 ? info.getLongVersionCode() : info.versionCode;
    }

    // Only versionCode participates in upgrade ordering and version-specific state.
    static long displayBuild(PackageInfo info) {
        Bundle meta = info.applicationInfo == null ? null : info.applicationInfo.metaData;
        int number = meta == null ? 0 : meta.getInt("xdial.displayBuild", 0);
        return number > 0 ? number : code(info);
    }

    static String label(PackageInfo info) {
        return info.versionName + " (" + displayBuild(info) + ")";
    }

    static final class Release {
        final int code, displayBuild;
        String label() { return name + " (" + displayBuild + ")"; }
        final String name, notes, sha256, transportHash;
        final URL url;
        final boolean zipped;
        final long size;

        Release(URL base, JSONObject data, JSONObject apk, boolean zipped) throws Exception {
            this.zipped = zipped;
            long version = data.getLong("version_code");
            name = data.getString("version_name");
            notes = data.optString("notes", "");
            size = apk.getLong("size");
            transportHash = apk.getString("sha256");
            sha256 = zipped ? apk.getString("apk_sha256") : transportHash;
            if (version < 1 || version > 2100000000 || !name.matches("[0-9][0-9A-Za-z.+_-]{0,79}")
                    || notes.length() > 4000 || !sha256.matches("[a-f0-9]{64}")
                    || !transportHash.matches("[a-f0-9]{64}") || size <= 0 || size > UpdateArchive.LIMIT) {
                throw new IOException("Invalid update metadata");
            }
            code = (int) version;
            Object number = data.opt("display_build");
            if (data.has("display_build") && (!(number instanceof Integer) || (int) number <= 0)) {
                throw new IOException("Invalid display build");
            }
            displayBuild = number == null ? code : (int) number;
            url = zipped ? UpdateArchive.downloadURL(base, apk.getString("url"), code)
                    : new URL(base, sha256 + ".apk");
        }
    }

    private HttpsURLConnection open(URL url, long limit) throws IOException {
        HttpsURLConnection connection = (HttpsURLConnection) url.openConnection();
        connection.setInstanceFollowRedirects(false);
        connection.setUseCaches(false);
        connection.setConnectTimeout(10000);
        connection.setReadTimeout(20000);
        connection.setRequestProperty("Accept-Encoding", "identity");
        try {
            connection.setRequestProperty("Cache-Control", "no-cache");
            int status = connection.getResponseCode();
            String type = connection.getHeaderField("Content-Type");
            if (status == 403 || status == 401 || (status >= 300 && status < 400)
                    || (status == 200 && type != null && type.regionMatches(true, 0, "text/html", 0, 9))) {
                throw new AccessDenied();
            }
            if (status != 200 || connection.getContentLengthLong() > limit) {
                throw new IOException("Invalid update response");
            }
            return connection;
        } catch (IOException failure) {
            connection.disconnect();
            throw failure;
        }
    }

    Release check() throws Exception {
        HttpsURLConnection connection = open(new URL(base, "latest.json"), MAX_MANIFEST);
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
        if (!EMPLOYEE.equals(data.optString("channel")) || !installed.packageName.equals(data.getString("application_id"))) {
            throw new IOException("Incompatible update channel");
        }
        Signature[] trusted = signers(installed);
        if (trusted == null || trusted.length != 1 || !data.getString("certificate_sha256").equals(
                UpdateArchive.hex(UpdateArchive.digest().digest(trusted[0].toByteArray())))) {
            throw new IOException("Incompatible update signing certificate");
        }
        if (!data.has("schema_version") && !data.has("packages")) {
            if (!Arrays.asList(Build.SUPPORTED_ABIS).contains(data.getString("abi"))) {
                throw new IOException("Unsupported archive ABI");
            }
            Release release = new Release(base, data, data, true);
            return release.code > code(installed) ? release : null;
        }
        if (data.getInt("schema_version") != 1) throw new IOException("Unsupported update schema");
        JSONObject packages = data.getJSONObject("packages");
        for (String abi : Build.SUPPORTED_ABIS) {
            if (!packages.has(abi)) continue;
            Release release = new Release(base, data, packages.getJSONObject(abi), false);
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

    private void verify(File file, Release release) throws IOException {
        PackageInfo apk = context.getPackageManager().getPackageArchiveInfo(file.getPath(),
                signatureFlags() | PackageManager.GET_META_DATA);
        Signature[] trusted = signers(installed);
        if (apk == null || apk.applicationInfo == null || !employee(apk.applicationInfo.metaData)
                || !base.toExternalForm().equals(apk.applicationInfo.metaData.getString("xdial.updateBase"))
                || !installed.packageName.equals(apk.packageName) || code(apk) != release.code
                || displayBuild(apk) != release.displayBuild || code(apk) <= code(installed) || !release.name.equals(apk.versionName)
                || trusted == null || trusted.length != 1 || !Arrays.equals(trusted, signers(apk))) {
            throw new IOException("APK identity check failed");
        }
    }

    File download(Release release, IntConsumer progress) throws Exception {
        File dir = UpdateProvider.directory(context);
        File temporary = File.createTempFile("download-", release.zipped ? ".zip" : ".apk", dir);
        File apk = temporary;
        try {
            MessageDigest digest = UpdateArchive.digest();
            HttpsURLConnection connection = open(release.url, release.size);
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
            if (temporary.length() != release.size || !UpdateArchive.hex(digest.digest()).equals(release.transportHash)) {
                throw new IOException("Download integrity check failed");
            }
            if (release.zipped) {
                apk = File.createTempFile("unpack-", ".apk", dir);
                UpdateArchive.extract(temporary, apk, release.sha256);
            }
            verify(apk, release);
            if (Thread.interrupted()) throw new InterruptedIOException();
            File verified = new File(temporary.getParentFile(), release.sha256 + ".apk");
            if (!apk.renameTo(verified)) throw new IOException("Cannot stage APK");
            return verified;
        } finally {
            if (release.zipped) apk.delete();
            temporary.delete();
        }
    }
}
