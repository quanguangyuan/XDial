package com.xd.xdial.android;

import android.app.Activity;
import android.app.Dialog;
import android.content.SharedPreferences;
import android.content.pm.PackageInfo;
import android.graphics.Color;
import android.graphics.Typeface;
import android.graphics.drawable.ColorDrawable;
import android.view.Gravity;
import android.view.Window;
import android.widget.Button;
import android.widget.ImageView;
import android.widget.LinearLayout;
import android.widget.ScrollView;
import android.widget.TextView;
import java.io.IOException;
import java.io.InputStreamReader;
import java.nio.charset.StandardCharsets;

/** Only describe the installed build. The online feed may already point to a later one. */
final class UpdateNotes {
    static void remember(SharedPreferences prefs, UpdateFeed.Release release) {
        prefs.edit().putLong("notesFor", release.code).putString("notes", release.notes.trim()).apply();
    }

    private static String bundled(Activity activity) {
        try (InputStreamReader reader = new InputStreamReader(
                activity.getAssets().open("update-notes.txt"), StandardCharsets.UTF_8)) {
            char[] buffer = new char[4001];
            int n = 0, count;
            while (n < buffer.length && (count = reader.read(buffer, n, buffer.length - n)) > 0) n += count;
            return n < buffer.length ? new String(buffer, 0, n).trim() : "";
        } catch (IOException absent) {
            return "";
        }
    }

    static Dialog afterUpgrade(Activity activity, PackageInfo installed, SharedPreferences prefs) {
        long version = UpdateFeed.code(installed);
        long last = prefs.getLong("notesSeen", 0);
        if (version <= last) return null;
        boolean upgraded = last > 0 || installed.lastUpdateTime > installed.firstInstallTime;
        String notes = upgraded ? bundled(activity) : "";
        long pending = prefs.getLong("notesFor", 0);
        if (upgraded && notes.isEmpty() && pending == version) notes = prefs.getString("notes", "");
        SharedPreferences.Editor editor = prefs.edit().putLong("notesSeen", version);
        if (pending <= version) editor.remove("notesFor").remove("notes");
        Dialog card = notes.isEmpty() ? null : show(activity, UpdateFeed.label(installed), notes);
        editor.apply();
        return card;
    }

    private static Dialog show(Activity activity, String version, String notes) {
        Dialog card = new Dialog(activity);
        card.requestWindowFeature(Window.FEATURE_NO_TITLE);
        Window window = card.getWindow();
        window.setBackgroundDrawable(new ColorDrawable(Color.TRANSPARENT));
        window.setDimAmount(0.28f);
        boolean english = AppLanguage.english(activity);
        float density = activity.getResources().getDisplayMetrics().density;
        int pad = Math.round(20 * density);
        int accent = activity.getColor(R.color.home_card_accent);
        int surface = activity.getColor(R.color.home_card_surface);
        LinearLayout body = new LinearLayout(activity);
        body.setOrientation(LinearLayout.VERTICAL);
        body.setPadding(pad, pad, pad, pad);
        body.setBackground(HomeCard.shape(surface, pad));
        LinearLayout header = new LinearLayout(activity);
        header.setGravity(Gravity.CENTER_VERTICAL);
        ImageView icon = new ImageView(activity);
        icon.setImageResource(R.drawable.home_checked);
        icon.setColorFilter(accent);
        header.addView(icon, pad * 2, pad * 2);
        LinearLayout labels = new LinearLayout(activity);
        labels.setOrientation(LinearLayout.VERTICAL);
        labels.setPaddingRelative(pad * 2 / 3, 0, 0, 0);
        TextView title = new TextView(activity);
        title.setText(english ? "What’s new" : "本次更新");
        title.setTextSize(21);
        title.setTypeface(null, Typeface.BOLD);
        title.setTextColor(activity.getColor(R.color.home_card_ink));
        labels.addView(title);
        TextView subtitle = new TextView(activity);
        subtitle.setText("XDial  " + version);
        subtitle.setTextSize(14);
        subtitle.setTextColor(activity.getColor(R.color.home_card_secondary));
        labels.addView(subtitle);
        header.addView(labels);
        body.addView(header);
        ScrollView scroll = new ScrollView(activity);
        TextView changes = new TextView(activity);
        changes.setText(notes);
        changes.setTextSize(16);
        changes.setTextColor(activity.getColor(R.color.home_card_ink));
        changes.setLineSpacing(0, 1.18f);
        changes.setPadding(0, pad, 0, pad);
        scroll.addView(changes);
        body.addView(scroll, new LinearLayout.LayoutParams(-1, -2, 1));
        Button done = new Button(activity);
        done.setText(english ? "Got it" : "知道了");
        done.setAllCaps(false);
        done.setTextSize(16);
        done.setTextColor(surface);
        done.setBackground(HomeCard.shape(accent, pad * 2 / 3));
        done.setOnClickListener(v -> card.dismiss());
        body.addView(done);
        card.setContentView(body);
        card.show();
        int width = Math.min(activity.getResources().getDisplayMetrics().widthPixels - 2 * pad, 22 * pad);
        window.setLayout(width, -2);
        return card;
    }
}
