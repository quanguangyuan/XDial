package com.xd.xdial.android;

import android.app.Activity;
import android.app.AlertDialog;
import android.content.ClipData;
import android.content.ClipboardManager;
import android.content.pm.PackageInfo;
import android.content.pm.PackageManager;
import android.os.Build;
import android.content.res.Configuration;
import android.widget.LinearLayout;
import android.widget.ScrollView;

public final class SettingsHelp {
 private SettingsHelp() {}

 private static final class Reader {
  final AlertDialog.Builder dialog;
  final SettingsForm form;
  final LinearLayout content;
  Reader(Activity activity,int title){
   boolean dark=(activity.getResources().getConfiguration().uiMode & Configuration.UI_MODE_NIGHT_MASK)==Configuration.UI_MODE_NIGHT_YES;
   dialog=new AlertDialog.Builder(activity,dark?android.R.style.Theme_Material_Dialog_Alert:android.R.style.Theme_Material_Light_Dialog_Alert);
   ScrollView scroll=new ScrollView(dialog.getContext());content=new LinearLayout(dialog.getContext());content.setOrientation(LinearLayout.VERTICAL);
   int inset=Math.round(16*activity.getResources().getDisplayMetrics().density);content.setPadding(inset,0,inset,inset);scroll.addView(content);
   scroll.setBackgroundColor(dark?0xff1d292d:0xffedf1f2);form=new SettingsForm(content,dark);
   dialog.setTitle(title).setView(scroll).setPositiveButton(R.string.hh_done,null);
  }
 }

 public static void showPrivacy(Activity activity,String policyTitle,Runnable openPolicy) {
  Reader reader=new Reader(activity,R.string.hh_privacy);
  for(String section:activity.getString(R.string.hh_privacy_body).split("\n\n")){
   int split=section.indexOf('\n');
   if(split<0)reader.form.passage(reader.content,section,false);
   else reader.form.passage(reader.form.group(section.substring(0,split)),section.substring(split+1),false);
  }
  reader.form.action(reader.content,policyTitle,openPolicy);reader.dialog.show();
 }

 public static void showDiagnostics(Activity activity,Runnable checks) {
  int status = TunnelService.settingUp ? R.string.hh_setup : TunnelService.active ? R.string.hh_started : R.string.hh_stopped;
  String report = activity.getString(R.string.hh_report, buildNumber(activity), Build.VERSION.SDK_INT, activity.getString(status), TunnelService.recentEvents(activity));
  Reader reader=new Reader(activity,R.string.hh_diagnostics);
  reader.form.passage(reader.content,report,true);
  reader.form.foot(activity.getString(R.string.hh_note, "").trim());
  reader.form.action(reader.content,AppLanguage.english(activity)?"Connection checks":"连接检查工具",checks);
  reader.dialog
   .setNeutralButton(R.string.hh_copy, (dialog, which) -> {
    ClipboardManager clipboard = activity.getSystemService(ClipboardManager.class);
    if (clipboard != null) clipboard.setPrimaryClip(ClipData.newPlainText(activity.getString(R.string.hh_clip), report));
   })
   .show();
 }

 private static String buildNumber(Activity activity) {
  try {
   PackageInfo info = activity.getPackageManager().getPackageInfo(activity.getPackageName(), 0);
   return Long.toString(Build.VERSION.SDK_INT >= 28 ? info.getLongVersionCode() : info.versionCode);
  } catch (PackageManager.NameNotFoundException unavailable) {
   return activity.getString(R.string.hh_unknown);
  }
 }
}
