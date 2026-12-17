package com.xd.xdial.android;

import android.app.Notification;
import android.app.NotificationChannel;
import android.app.NotificationManager;
import android.app.PendingIntent;
import android.app.job.JobInfo;
import android.app.job.JobParameters;
import android.app.job.JobScheduler;
import android.app.job.JobService;
import android.content.ComponentName;
import android.content.Context;
import android.content.Intent;
import android.content.SharedPreferences;
import android.os.Handler;
import android.os.Looper;
import java.time.LocalDate;
import java.util.concurrent.TimeUnit;

public final class UpdateJob extends JobService {
    private static final int ID = 6104;
    private static final String CHANNEL = "app_updates";
    static final String OPEN = "com.xd.xdial.android.CHECK_UPDATE";
    private Thread worker;

    static SharedPreferences preferences(Context context) {
        return context.getSharedPreferences(CHANNEL, MODE_PRIVATE);
    }

    static void schedule(Context context) {
        JobScheduler scheduler = context.getSystemService(JobScheduler.class);
        if (scheduler == null) return;
        // Replace an existing non-persisted job when upgrading an older install.
        JobInfo pending = scheduler.getPendingJob(ID);
        if (pending != null && pending.isPersisted()) return;
        try {
            scheduler.schedule(new JobInfo.Builder(ID, new ComponentName(context, UpdateJob.class))
                    .setRequiredNetworkType(JobInfo.NETWORK_TYPE_ANY)
                    .setPeriodic(TimeUnit.HOURS.toMillis(12))
                    .setPersisted(true).build());
        } catch (IllegalStateException | SecurityException unavailable) {
            // Manual and foreground checks are independent of the job quota.
        }
    }

    @Override public boolean onStartJob(JobParameters params) {
        UpdateFeed feed = UpdateFeed.configured(this);
        if (feed == null) return false;
        Handler main = new Handler(Looper.getMainLooper());
        worker = new Thread(() -> {
            Thread task = Thread.currentThread();
            try {
                UpdateFeed.Release release = feed.check();
                main.post(() -> {
                    if (worker == task && release != null) notifyOnce(release);
                });
            } catch (Exception unavailable) {
                // Leave the previous result alone. The next periodic run will retry.
            } finally {
                main.post(() -> {
                    if (worker != task) return;
                    worker = null;
                    jobFinished(params, false);
                });
            }
        }, "update-check");
        worker.start();
        return true;
    }

    @Override public boolean onStopJob(JobParameters params) {
        if (worker != null) worker.interrupt();
        worker = null;
        return false;
    }

    static void clear(Context context) {
        context.getSystemService(NotificationManager.class).cancel(ID);
    }

    private void notifyOnce(UpdateFeed.Release release) {
        NotificationManager manager = getSystemService(NotificationManager.class);
        SharedPreferences prefs = preferences(this);
        if (!manager.areNotificationsEnabled() || !UpdateReminder.shouldNotify(release.code,
                prefs.getInt("notified", 0), prefs.getInt("shown", 0), prefs.getString("shownDate", ""),
                prefs.getString("laterDate", ""), LocalDate.now())) return;
        boolean english = AppLanguage.english(this);
        manager.createNotificationChannel(new NotificationChannel(CHANNEL,
                english ? "App updates" : "应用更新", NotificationManager.IMPORTANCE_DEFAULT));
        NotificationChannel channel = manager.getNotificationChannel(CHANNEL);
        if (channel == null || channel.getImportance() == NotificationManager.IMPORTANCE_NONE) return;
        Intent open = new Intent(this, MainActivity.class).setAction(OPEN)
                .setFlags(Intent.FLAG_ACTIVITY_CLEAR_TOP | Intent.FLAG_ACTIVITY_SINGLE_TOP);
        PendingIntent tap = PendingIntent.getActivity(this, ID, open, PendingIntent.FLAG_IMMUTABLE);
        Notification alert = new Notification.Builder(this, CHANNEL)
                .setSmallIcon(android.R.drawable.stat_sys_download_done)
                .setContentTitle(english ? "XDial update available" : "XDial 有新版本")
                .setContentText(release.label())
                .setContentIntent(tap).setAutoCancel(true).build();
        manager.notify(ID, alert);
        prefs.edit().putInt("notified", release.code).apply();
    }
}
