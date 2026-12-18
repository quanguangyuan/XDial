package com.xd.xdial.android;

import android.app.Activity;
import android.app.AlertDialog;
import android.app.Dialog;
import android.content.Intent;
import android.content.SharedPreferences;
import android.net.Uri;
import android.os.Bundle;
import android.provider.Settings;
import android.widget.Button;
import android.widget.LinearLayout;
import android.widget.Toast;
import java.io.File;
import java.time.LocalDate;

/** Foreground checks never launch the installer without a user action. */
final class AppUpdates {
    private final Activity activity;
    private final UpdateFeed feed;
    private final SharedPreferences prefs;
    private Dialog dialog;
    private Button checkButton;
    private Thread task;
    private boolean checkedOnLaunch;
    private boolean foreground;
    private File awaitingPermission;
    private static final String PENDING_APK = "pendingUpdateApk";

    // Android may kill the caller when the install permission changes in Settings.
    void save(Bundle state) {
        if (awaitingPermission != null) state.putString(PENDING_APK, awaitingPermission.getName());
    }

    void restore(Bundle state) {
        String name = state.getString(PENDING_APK);
        if (name != null && name.matches("[0-9a-f]{64}[.]apk")) {
            awaitingPermission = new File(UpdateProvider.directory(activity), name);
            checkedOnLaunch = true;
        }
    }

    static AppUpdates attach(Activity activity, SettingsForm form, LinearLayout help) {
        UpdateFeed feed = UpdateFeed.configured(activity);
        if (feed == null) return null;
        AppUpdates updates = new AppUpdates(activity, feed);
        updates.checkButton = form.icon(help, "", R.drawable.settings_restore, true, () -> updates.check(true));
        updates.showCheckState(false);
        UpdateJob.schedule(activity);
        form.icon(help, updates.t("更新通知设置", "Update notifications"), R.drawable.settings_info,
                true, () -> activity.startActivity(new Intent(Settings.ACTION_APP_NOTIFICATION_SETTINGS)
                        .putExtra(Settings.EXTRA_APP_PACKAGE, activity.getPackageName())));
        form.foot(updates.t("允许系统通知后，可在后台收到更新提醒。", "Allow notifications for background update alerts."));
        return updates;
    }

    private AppUpdates(Activity activity, UpdateFeed feed) {
        this.activity = activity;
        this.feed = feed;
        prefs = UpdateJob.preferences(activity);
    }

    private String t(String zh, String en) { return AppLanguage.english(activity) ? en : zh; }

    void pause() {
        foreground = false;
    }

    void resume() {
        foreground = true;
        if (awaitingPermission != null) {
            File file = awaitingPermission;
            awaitingPermission = null;
            if (activity.getPackageManager().canRequestPackageInstalls()) install(file);
            else message(t("未获得安装权限", "Installation permission was not granted"));
            return;
        }
        if (!checkedOnLaunch) {
            dialog = UpdateNotes.afterUpgrade(activity, feed.installed, prefs);
            if (dialog != null) {
                checkedOnLaunch = true;
                dialog.setOnDismissListener(d -> {
                    if (!activity.isDestroyed() && !activity.isFinishing() && dialog == d) {
                        dialog = null;
                        if (foreground) check(false);
                    }
                });
                return;
            }
        }
        if (UpdateJob.OPEN.equals(activity.getIntent().getAction())) {
            activity.getIntent().setAction(null);
            check(true);
        } else if (task == null && !UpdateReminder.snoozed(prefs.getString("laterDate", ""), LocalDate.now())) {
            check(false);
        }
        checkedOnLaunch = true;
    }

    void close() {
        if (task != null) task.interrupt();
        task = null;
        Dialog previous = dialog;
        dialog = null;
        if (previous != null) previous.dismiss();
    }

    private void message(String text) {
        Toast.makeText(activity, text, Toast.LENGTH_LONG).show();
    }

    private AlertDialog progress(String title) {
        return new AlertDialog.Builder(activity).setTitle(title).setMessage(t("请稍候…", "Please wait…"))
                .setNegativeButton(t("取消", "Cancel"), (d, which) -> close())
                .setOnCancelListener(d -> close()).show();
    }

    private void showCheckState(boolean checking) {
        checkButton.setEnabled(!checking);
        checkButton.setText(checking ? t("正在检查更新…", "Checking for updates…")
                : t("检查更新", "Check for updates"));
    }

    private void check(boolean manual) {
        if (dialog != null && dialog.isShowing()) return;
        close();
        if (manual) showCheckState(true);
        task = new Thread(() -> {
            try {
                UpdateProvider.prune(activity);
                UpdateFeed.Release release = feed.check();
                finish(() -> {
                    showCheckState(false);
                    if (release == null) {
                        UpdateJob.clear(activity);
                        if (manual) message(t("已是最新版本", "XDial is up to date"));
                    } else if (foreground) {
                        offer(release);
                    }
                });
            } catch (Exception failed) {
                finish(() -> {
                    showCheckState(false);
                    if (manual) failure(failed, false);
                });
            }
        }, "check-update");
        task.start();
    }

    private void failure(Exception error, boolean downloading) {
        if (error instanceof UpdateFeed.AccessDenied) {
            message(t("暂时无法访问更新站点，请检查网络或访问权限。", "Update site unavailable. Check your network or access permissions."));
        } else if (downloading) {
            message(t("下载或校验失败，未安装更新", "Download or verification failed. Update not installed."));
        } else {
            message(t("暂时无法检查更新，请稍后重试", "Could not check for updates. Try again later."));
        }
    }

    private void finish(Runnable action) {
        Thread completed = Thread.currentThread();
        activity.runOnUiThread(() -> {
            if (task != completed || activity.isFinishing() || activity.isDestroyed()) return;
            task = null;
            if (dialog != null) dialog.dismiss();
            action.run();
        });
    }

    private void later() {
        // The user may have opened this offer from a notification. Re-arm it for tomorrow.
        prefs.edit().putString("laterDate", LocalDate.now().toString()).remove("notified").apply();
    }

    private void offer(UpdateFeed.Release release) {
        String current = UpdateFeed.label(feed.installed), next = release.label();
        String versions = current.equals(next) ? next : current + " → " + next;
        String body = release.notes.isEmpty() ? versions : versions + "\n\n" + release.notes;
        dialog = new AlertDialog.Builder(activity).setTitle(t("发现新版本", "Update available"))
                .setMessage(body).setNegativeButton(t("稍后", "Later"), (d, which) -> later())
                .setOnCancelListener(d -> later())
                .setPositiveButton(t("下载更新", "Download"), (d, which) -> download(release)).show();
        prefs.edit().putInt("shown", release.code).putString("shownDate", LocalDate.now().toString()).apply();
        UpdateJob.clear(activity);
    }

    private void download(UpdateFeed.Release release) {
        AlertDialog progress = progress(t("正在下载更新", "Downloading update"));
        dialog = progress;
        task = new Thread(() -> {
            Thread downloading = Thread.currentThread();
            try {
                File file = feed.download(release, percent -> activity.runOnUiThread(() -> {
                    if (task == downloading) progress.setMessage(percent == 100 ? t("正在验证…", "Verifying…") : percent + "%");
                }));
                UpdateNotes.remember(prefs, release);
                finish(() -> dialog = new AlertDialog.Builder(activity)
                        .setTitle(t("更新已就绪", "Ready to install"))
                        .setMessage(t("安装时 XDial 会退出，当前 VPN 连接将中断。", "Installing closes XDial and interrupts any active VPN connection."))
                        .setNegativeButton(t("取消", "Cancel"), null)
                        .setPositiveButton(t("安装", "Install"), (d, which) -> install(file)).show());
            } catch (Exception failed) {
                finish(() -> failure(failed, true));
            }
        }, "download-update");
        task.start();
    }

    private void install(File file) {
        if (!file.isFile()) {
            message(t("更新文件已清理，请重新下载", "The update was removed. Download it again."));
            return;
        }
        try {
            if (!activity.getPackageManager().canRequestPackageInstalls()) {
                awaitingPermission = file;
                activity.startActivity(new Intent(Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES,
                        Uri.parse("package:" + activity.getPackageName())));
                return;
            }
            Uri uri = new Uri.Builder().scheme("content").authority(activity.getPackageName() + ".update")
                    .appendPath(file.getName()).build();
            // Keep the system installer's Done/Open screen outside the task being replaced.
            activity.startActivity(new Intent(Intent.ACTION_VIEW).setDataAndType(uri, UpdateProvider.TYPE)
                    .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK | Intent.FLAG_GRANT_READ_URI_PERMISSION));
        } catch (RuntimeException unavailable) {
            awaitingPermission = null;
            message(t("无法打开系统安装程序", "Unable to open the system installer"));
        }
    }
}
