package com.xd.xdial.android;

import android.app.Activity;
import android.app.AlertDialog;
import android.content.ActivityNotFoundException;
import android.content.Intent;
import android.provider.Settings;

public final class SystemVpnSettings {
 private SystemVpnSettings() {}

 public static void open(Activity activity) {
  try {
   activity.startActivity(new Intent(Settings.ACTION_VPN_SETTINGS));
  } catch (ActivityNotFoundException | SecurityException unavailable) {
   new AlertDialog.Builder(activity)
    .setTitle(R.string.hh_vpn_settings)
    .setMessage(R.string.hh_vpn_help)
    .setPositiveButton(R.string.hh_ok, null).show();
  }
 }
}
