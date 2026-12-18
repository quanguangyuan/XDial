package com.xd.xdial.android;

import java.time.LocalDate;

final class UpdateReminder {
    private UpdateReminder() {}

    static boolean shouldNotify(int candidate, int notified, int shown, String shownDate,
                                String laterDate, LocalDate today) {
        if (snoozed(laterDate, today) || notified >= candidate) return false;
        return shown != candidate || !today.toString().equals(shownDate);
    }

    static boolean snoozed(String laterDate, LocalDate today) {
        return today.toString().equals(laterDate);
    }
}
