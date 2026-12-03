package com.xd.xdial.android;

import android.content.Intent;
import android.content.res.Configuration;
import android.os.Bundle;
import android.view.View;
import android.view.WindowManager;
import android.widget.*;
import java.util.ArrayList;
import java.util.HashMap;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import org.json.*;

public final class LinesRulesActivity extends LocalizedActivity {
 private static final String[] KEYS={"lines","rule_sets","subscriptions","scenarios"};
 private static final String[] ZH={"线路","规则","订阅","场景"},EN={"Lines","Rules","Subscriptions","Scenarios"};
 private static final class Entry {
  final String id,title,summary,details;
  Entry(String id,String title,String summary,String details){this.id=id;this.title=title;this.summary=summary;this.details=details;}
  @Override public String toString(){return title;}
 }
 private final ExecutorService reader=Executors.newSingleThreadExecutor();
 private ArrayList<ArrayList<Entry>> snapshot;
 private ListView list;
 private TextView status;
 private LinearLayout actions;
 private SettingsForm form;
 private Button add;
 private int section,generation;
 private boolean failed;
 String t(String chinese,String english){return AppLanguage.english(this)?english:chinese;}
 private int dp(int value){return Math.round(value*getResources().getDisplayMetrics().density);}

 @Override protected void onCreate(Bundle state){
  super.onCreate(state);getWindow().addFlags(WindowManager.LayoutParams.FLAG_SECURE);
  section=state==null?0:Math.max(0,Math.min(KEYS.length-1,state.getInt("section")));
  LinearLayout page=new LinearLayout(this);page.setOrientation(LinearLayout.VERTICAL);page.setFitsSystemWindows(true);
  LinearLayout body=new LinearLayout(this);body.setOrientation(LinearLayout.VERTICAL);body.setPadding(dp(16),dp(8),dp(16),dp(8));page.addView(body,-1,-1);
  boolean dark=(getResources().getConfiguration().uiMode&Configuration.UI_MODE_NIGHT_MASK)==Configuration.UI_MODE_NIGHT_YES;
  body.setBackgroundColor(dark?0xff1c2629:0xffe9edef);form=new SettingsForm(body,dark);
  LinearLayout bar=new LinearLayout(this);bar.setGravity(android.view.Gravity.CENTER_VERTICAL);body.addView(bar);
  Button back=new Button(this, null,android.R.attr.borderlessButtonStyle);back.setText(t("‹ 设置","‹ Settings"));back.setTextSize(16);back.setAllCaps(false);back.setTextColor(getColor(R.color.home_card_accent));back.setContentDescription(t("返回设置","Back to settings"));back.setOnClickListener(v->finish());bar.addView(back,dp(84),dp(52));
  TextView title=new TextView(this);title.setGravity(android.view.Gravity.CENTER);title.setTextColor(getColor(R.color.home_card_ink));title.setTextSize(18);title.setTypeface(null,1);title.setText(t("线路与规则","Lines & Rules"));bar.addView(title,new LinearLayout.LayoutParams(0,-2,1));
  add=new Button(this,null,android.R.attr.borderlessButtonStyle);add.setText("＋");add.setTextSize(24);add.setTextColor(getColor(R.color.home_card_accent));bar.addView(add,dp(84),dp(52));
  HorizontalScrollView strip=new HorizontalScrollView(this);strip.setHorizontalScrollBarEnabled(false);body.addView(strip);
  strip.setFillViewport(true);RadioGroup tabs=new RadioGroup(this);tabs.setOrientation(LinearLayout.HORIZONTAL);tabs.setPadding(dp(3),dp(3),dp(3),dp(3));tabs.setBackground(HomeCard.shape(getColor(R.color.home_card_hairline),dp(14)));strip.addView(tabs);
  for(int index=0;index<KEYS.length;index++){
   final int tab=index;RadioButton choice=new RadioButton(this);choice.setId(View.generateViewId());choice.setText(t(ZH[index],EN[index]));choice.setButtonDrawable(null);choice.setGravity(android.view.Gravity.CENTER);choice.setMinHeight(dp(36));choice.setMinimumHeight(dp(36));choice.setTextSize(14);choice.setPaddingRelative(dp(9),0,dp(9),0);choice.setTextColor(getColor(R.color.home_card_ink));
   android.graphics.drawable.StateListDrawable segment=new android.graphics.drawable.StateListDrawable();segment.addState(new int[]{android.R.attr.state_checked},HomeCard.shape(getColor(R.color.home_card_surface),dp(11)));segment.addState(new int[]{},HomeCard.shape(android.graphics.Color.TRANSPARENT,dp(11)));choice.setBackground(new android.graphics.drawable.RippleDrawable(android.content.res.ColorStateList.valueOf(0x335b808a),segment,null));tabs.addView(choice,new RadioGroup.LayoutParams(-2,-2,1));choice.setChecked(index==section);
   choice.setOnClickListener(view->{section=tab;render();});
  }
  status=new TextView(this);status.setPadding(dp(8),dp(12),dp(8),dp(8));status.setAccessibilityLiveRegion(View.ACCESSIBILITY_LIVE_REGION_POLITE);body.addView(status);
  list=new ListView(this);list.setSaveEnabled(false);list.setBackground(HomeCard.shape(getColor(R.color.home_card_surface),dp(10)));list.setClipToOutline(true);list.setDivider(new android.graphics.drawable.ColorDrawable(getColor(R.color.home_card_hairline)));list.setDividerHeight(dp(1));body.addView(list,new LinearLayout.LayoutParams(-1,0,1));
  actions=form.group(t("管理","Manage"));setContentView(page);
 }
 @Override protected void onSaveInstanceState(Bundle state){super.onSaveInstanceState(state);state.putInt("section",section);}
 @Override protected void onResume(){super.onResume();reload();}
 @Override protected void onDestroy(){generation++;reader.shutdownNow();super.onDestroy();}
 void reload(){
  if(isDestroyed()||isFinishing())return;
  final int request=++generation;snapshot=null;failed=false;render();
  reader.execute(()->{
   ArrayList<ArrayList<Entry>> result=null;
   try{result=summarize(new JSONObject(new ProfileStore(this).catalog().controllerProfile()));}catch(Exception ignored){}
   final ArrayList<ArrayList<Entry>> loaded=result;
   runOnUiThread(()->{if(request!=generation||isFinishing())return;snapshot=loaded;failed=loaded==null;render();});
  });
 }
 private static int count(JSONObject item,String key){JSONArray values=item.optJSONArray(key);return values==null?0:values.length();}
 private String name(JSONObject item){String value=item.optString("name").trim();return value.isEmpty()?t("未命名","Unnamed"):value;}
 private ArrayList<ArrayList<Entry>> summarize(JSONObject profile)throws JSONException{
  ArrayList<ArrayList<Entry>> sections=new ArrayList<>();HashMap<String,String> exits=new HashMap<>();exits.put("direct",t("直连","Direct"));
  JSONArray subscriptions=SubscriptionRefresh.summaries(profile);HashMap<String,String> subscriptionNames=new HashMap<>();
  for(int index=0;index<subscriptions.length();index++){JSONObject item=subscriptions.getJSONObject(index);subscriptionNames.put(item.getString("id"),t("订阅：","Subscription: ")+name(item));}
  for(int tab=0;tab<KEYS.length;tab++){
   ArrayList<Entry> rows=new ArrayList<>();sections.add(rows);JSONArray items=tab==2?subscriptions:profile.optJSONArray(KEYS[tab]);
   for(int index=0;items!=null&&index<items.length();index++){
    JSONObject item=items.getJSONObject(index);String title=name(item),detail;
    switch(tab){
     case 0:
      String anchor=item.optString("android_subscription_anchor");
      if(!anchor.isEmpty()&&item.getString("id").equals(ScenarioSubscriptions.PREFIX+anchor)){exits.put(item.getString("id"),subscriptionNames.get(anchor));continue;}
      exits.put(item.getString("id"),title);detail=LineKind.display(item.optString("type"),AppLanguage.english(this));break;
     case 1: detail=item.optString("type");if("manual".equals(detail))detail=t("手动规则","Manual rule")+" · "+count(item,"domains")+t(" 个域名"," domains")+" · "+count(item,"cidrs")+" CIDR";break;
     case 2: detail=item.getInt("node_count")+t(" 个节点"," nodes")+" · "+item.getInt("group_count")+t(" 个策略组"," groups")+" · "+item.getInt("rule_count")+t(" 条规则"," rules")+t(" · 点按刷新"," · Tap to refresh");break;
     default:
      String sub=item.optString("default_subscription_id"),exit=sub.isEmpty()?exits.get(item.optString("default_line_id")):subscriptionNames.get(sub);detail=t("默认：","Default: ")+(exit==null?t("未指定或不可用","Unspecified or unavailable"):exit)+" · "+count(item,"bindings")+t(" 条规则"," rules");

    }
    if(tab<2)detail+=(detail.isEmpty()?"":" · ")+(item.optBoolean("enabled")?t("已启用","Enabled"):t("已停用","Disabled"));
    rows.add(new Entry(item.getString("id"),title,detail,tab<2?details(tab,item,detail):tab==3&&item.getString("id").equals(profile.optString("active_scenario_id"))?"selected":""));
   }
  }
  return sections;
 }
 private String yesNo(boolean value){return value?t("是","Yes"):t("否","No");}
 private String details(int tab,JSONObject item,String summary){
  String type=item.optString("type");StringBuilder fields=new StringBuilder(summary);
  if(tab==0){
   if(type.equals("selector")||type.equals("urltest"))fields.append(t("\n成员线路数：","\nMember lines: ")).append(count(item,"group_members"));
   else if(type.equals("tailscale"))fields.append("\nMagicDNS: ").append(yesNo(item.optBoolean("tailscale_magic_dns")));
   else fields.append("\nTCP Fast Open: ").append(yesNo(item.optBoolean("tfo")));
   if(type.equals("vpn")||type.equals("trojan")||type.equals("anytls"))fields.append(t("\n跳过证书验证：","\nSkip certificate verification: ")).append(yesNo(item.optBoolean("allow_insecure")));
  }else{
   if(type.equals("url"))fields.append(t("\n已配置规则地址：","\nRule URL configured: ")).append(yesNo(!item.optString("url").isEmpty()));
   if(type.equals("application"))fields.append(t("\n应用数：","\nApplications: ")).append(count(item,"applications")).append(t("\n进程数：","\nProcesses: ")).append(count(item,"processes"));
   if(type.equals("group"))fields.append(t("\n子条件数：","\nConditions: ")).append(count(item,"conditions"));
   fields.append(t("\n反向匹配：","\nInvert match: ")).append(yesNo(item.optBoolean("invert")));
  }
  return fields.toString();
 }
 private void showDetails(Entry entry){
  android.app.AlertDialog dialog=new android.app.AlertDialog.Builder(this).setTitle(entry.title)
   .setMessage(entry.details)
   .setNeutralButton(t("编辑","Edit"),(button,which)->edit(entry.id))
   .setPositiveButton(section==0?t("返回线路","Back to lines"):t("返回规则","Back to rules"),null).create();
  dialog.getWindow().addFlags(WindowManager.LayoutParams.FLAG_SECURE);dialog.show();
 }
 private void edit(String id){
  if(TunnelService.active||TunnelService.settingUp){Toast.makeText(this,t("请先断开连接并结束账号设置。","Disconnect and finish account setup first."),Toast.LENGTH_LONG).show();return;}
  if(section==0)LineEditor.open(this,id);else if(section==1)RuleEditor.open(this,id);
 }
 private View scenarioRow(Entry entry){
  LinearLayout row=new LinearLayout(this);row.setGravity(android.view.Gravity.CENTER_VERTICAL);row.setPaddingRelative(dp(6),dp(6),dp(14),dp(6));row.setMinimumHeight(dp(62));boolean current="selected".equals(entry.details);
  ImageButton use=new ImageButton(this);use.setBackgroundColor(0);use.setImageResource(current?R.drawable.home_checked:R.drawable.home_circle);use.setColorFilter(current?0xff29b663:getColor(R.color.home_card_tertiary));use.setContentDescription((current?t("正在使用：","In use: "):t("使用场景：","Use scenario: "))+entry.title);use.setEnabled(!TunnelService.active&&!TunnelService.settingUp&&!current);row.addView(use,dp(48),dp(48));use.setOnClickListener(view->{try{if(TunnelService.active||TunnelService.settingUp)return;MobileSelection.get(this).select(entry.id);reload();}catch(Exception failure){Toast.makeText(this,t("未切换，请断开后重试","Not switched. Disconnect and retry."),Toast.LENGTH_LONG).show();}});
  LinearLayout copy=new LinearLayout(this);copy.setOrientation(1);row.addView(copy,new LinearLayout.LayoutParams(0,-2,1));TextView name=new TextView(this);name.setText(entry.title);name.setTextSize(17);name.setTextColor(getColor(R.color.home_card_ink));copy.addView(name);TextView summary=new TextView(this);summary.setText(entry.summary);summary.setTextSize(13);summary.setTextColor(getColor(R.color.home_card_secondary));copy.addView(summary);ImageView arrow=new ImageView(this);arrow.setImageResource(R.drawable.home_chevron);arrow.setColorFilter(getColor(R.color.home_card_tertiary));row.addView(arrow,dp(14),dp(18));row.setFocusable(true);row.setOnClickListener(view->startActivity(new Intent(this,ScenariosActivity.class).putExtra("scene",entry.id)));return row;
 }
 private void render(){
  String heading=t(ZH[section],EN[section]);ArrayList<Entry> rows=snapshot==null?new ArrayList<>():snapshot.get(section);
  status.setText(snapshot==null?(failed?t("无法读取配置库。","Could not read the profile library."):t("正在读取配置…","Reading configuration…")):rows.isEmpty()?t("暂无"+heading,"No "+heading.toLowerCase(java.util.Locale.ROOT)):heading+" · "+rows.size()+(section<2?t(" · 点按查看详情"," · Tap for details"):""));
  status.setGravity(rows.isEmpty()?android.view.Gravity.CENTER:android.view.Gravity.START);status.setVisibility(!rows.isEmpty()?View.INVISIBLE:View.VISIBLE);list.setVisibility(rows.isEmpty()?View.GONE:View.VISIBLE);list.setLayoutParams(new LinearLayout.LayoutParams(-1,section==1?0:-2,section==1?1:0));
  list.setAdapter(new ArrayAdapter<Entry>(this,android.R.layout.simple_list_item_2,android.R.id.text1,rows){
   @Override public View getView(int position,View recycled,android.view.ViewGroup parent){
    Entry entry=getItem(position);if(section==3)return scenarioRow(entry);View row=super.getView(position,recycled,parent);
    row.setPaddingRelative(dp(16),dp(9),dp(16),dp(9));TextView name=row.findViewById(android.R.id.text1);name.setText(entry.title);name.setCompoundDrawablesRelativeWithIntrinsicBounds(section==0?R.drawable.home_wifi:section==1?R.drawable.settings_sliders:R.drawable.settings_doc,0,R.drawable.home_chevron,0);name.setCompoundDrawableTintList(android.content.res.ColorStateList.valueOf(getColor(R.color.home_card_accent)));name.setCompoundDrawablePadding(dp(14));name.setTextSize(17);name.setTextColor(getColor(R.color.home_card_ink));
    TextView subtitle=row.findViewById(android.R.id.text2);subtitle.setText(entry.summary);subtitle.setPaddingRelative(dp(37),0,0,0);subtitle.setTextSize(13);subtitle.setTextColor(getColor(R.color.home_card_secondary));return row;
   }
   @Override public boolean areAllItemsEnabled(){return true;}
   @Override public boolean isEnabled(int position){return true;}
  });
  list.setOnItemClickListener((parent,view,position,id)->{Entry entry=rows.get(position);if(section==3)startActivity(new Intent(this,ScenariosActivity.class).putExtra("scene",entry.id));else if(section==2)SubscriptionRefresh.open(this,entry.id);else if(TunnelService.active||TunnelService.settingUp)showDetails(entry);else edit(entry.id);});
  actions.removeAllViews();if(failed)form.action(actions,t("重试","Retry"),this::reload);
  add.setVisibility(View.VISIBLE);add.setEnabled(snapshot!=null&&!TunnelService.active&&!TunnelService.settingUp);add.setContentDescription(section==0?t("添加线路","Add line"):section==1?t("添加规则","Add rule"):section==3?t("新建场景","New scenario"):t("添加订阅","Add subscription"));
  add.setOnClickListener(view->{if(section==3){try{if(new ProfileStore(this).catalog().enabled()){new android.app.AlertDialog.Builder(this).setTitle(t("新建个人场景？","Create a personal scenario?" )).setMessage(t("公司目录保留四个场景。切换到全部场景后可以新建、删除个人场景。","The employee list keeps four scenarios. Switch to all scenarios to create and delete personal scenarios." )).setNegativeButton(t("取消","Cancel"),null).setPositiveButton(t("继续","Continue"),(dialog,which)->{try{MobileSelection.setEmployeeCatalog(this,false);startActivity(new Intent(this,ScenariosActivity.class).putExtra("create",true));}catch(Exception failure){reload();}}).show();}else startActivity(new Intent(this,ScenariosActivity.class).putExtra("create",true));}catch(Exception failure){reload();}}else if(section==2)SubscriptionRefresh.open(this,null);else edit(null);});
  if(section==3)form.action(actions,t("管理全部场景","Manage all scenarios"),()->startActivity(new Intent(this,ScenariosActivity.class)));
  if(section==1)form.action(actions,t("规则与离线副本","Rules and offline copies"),()->startActivity(new Intent(this,OfflineRulesActivity.class)));

  actions.setVisibility(actions.getChildCount()==0?View.GONE:View.VISIBLE);((View)((LinearLayout)actions.getParent()).getChildAt(((LinearLayout)actions.getParent()).indexOfChild(actions)-1)).setVisibility(actions.getVisibility());
 }
}
