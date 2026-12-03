package com.xd.xdial.android;

import android.app.AlertDialog;
import android.text.InputType;
import android.view.View;
import android.view.WindowManager;
import android.view.inputmethod.EditorInfo;
import android.widget.*;
import java.net.InetAddress;
import java.net.IDN;
import java.net.URI;
import java.util.UUID;
import org.json.*;

final class RuleEditor {
 private static final java.util.concurrent.Executor IO=java.util.concurrent.Executors.newSingleThreadExecutor();
 private static final String[] FORMATS={"auto","srs","json","text"};
 private final LinesRulesActivity host;
 private final JSONObject draft,original;
 private final String id;
 private final int index;
 private EditText name,domains,cidrs,url;
 private CheckBox enabled;
 private Spinner format;
 private LinearLayout body;
 private AlertDialog editor;

 static void open(LinesRulesActivity host,String id){
  IO.execute(()->{
   try{RuleEditor session=new RuleEditor(host,id);host.runOnUiThread(()->{
    if(alive(host))session.show();
   });}catch(Exception failure){host.runOnUiThread(()->{if(alive(host))notice(host,host.t("无法打开规则，请刷新后重试。","Could not open rule. Refresh and try again."));});}
  });
 }
 private static boolean alive(LinesRulesActivity host){return !host.isFinishing()&&!host.isDestroyed();}
 private RuleEditor(LinesRulesActivity host,String requested)throws Exception{
  this.host=host;
  draft=new JSONObject(new ProfileStore(host).load());
  JSONArray rules=draft.optJSONArray("rule_sets");
  id=requested==null?"rule-"+UUID.randomUUID():requested;
  int found=-1;
  for(int pos=0;rules!=null&&pos<rules.length();pos++)if(id.equals(rules.getJSONObject(pos).getString("id"))){
   if(found>=0||requested==null)throw new JSONException("Duplicate rule");
   found=pos;
  }
  if(requested!=null&&found<0)throw new JSONException("Missing rule");
  index=found;original=index<0?new JSONObject():rules.getJSONObject(index);
 }
 private static void secureShow(AlertDialog dialog){
  dialog.getWindow().addFlags(WindowManager.LayoutParams.FLAG_SECURE);dialog.show();
 }
 private static void notice(LinesRulesActivity host,String message){
  secureShow(new AlertDialog.Builder(host).setMessage(message).setPositiveButton(android.R.string.ok,null).create());
 }
 private void show(){
  if(id.equals("xdial-connectivity-direct")||id.equals("xdial-connectivity-anyconnect")){
   notice(host,host.t("内建连接验收规则不可修改。","Built-in connectivity rules are read-only."));return;
  }
  if(index<0){
   secureShow(new AlertDialog.Builder(host).setTitle(host.t("新增规则","New rule"))
    .setItems(new String[]{host.t("手动规则","Manual rule"),"URL"},(dialog,choice)->form(choice==0))
    .setNegativeButton(android.R.string.cancel,null).create());return;
  }
  String type=original.optString("type");
  if(!type.equals("manual")&&!type.equals("url")){notice(host,host.t("此类型的规则只读。","This rule type is read-only."));return;}
  form(type.equals("manual"));
 }
 private EditText field(String label,String value,boolean multiline){
  TextView title=new TextView(host);title.setText(label);body.addView(title);
  EditText input=new EditText(host);input.setId(View.generateViewId());title.setLabelFor(input.getId());
  input.setImportantForAutofill(View.IMPORTANT_FOR_AUTOFILL_NO);input.setSaveEnabled(false);
  input.setSingleLine(!multiline);input.setMinLines(multiline?2:1);input.setText(value);body.addView(input);return input;
 }
 private String lines(String key){
  JSONArray values=original.optJSONArray(key);StringBuilder result=new StringBuilder();
  for(int pos=0;values!=null&&pos<values.length();pos++){if(pos>0)result.append('\n');result.append(values.optString(pos));}return result.toString();
 }
 private void form(boolean manual){
  ScrollView scroll=new ScrollView(host);body=new LinearLayout(host);body.setOrientation(LinearLayout.VERTICAL);
  int pad=Math.round(20*host.getResources().getDisplayMetrics().density);body.setPadding(pad,0,pad,0);scroll.addView(body);
  name=field(host.t("名称","Name"),original.optString("name"),false);
  enabled=new CheckBox(host);enabled.setText(host.t("启用","Enabled"));enabled.setChecked(original.optBoolean("enabled",index<0));body.addView(enabled);
  if(manual){domains=field(host.t("域名（每行一个）","Domains (one per line)"),lines("domains"),true);
   cidrs=field(host.t("IP CIDR（每行一个）","IP CIDRs (one per line)"),lines("cidrs"),true);
  }else{
   url=field("URL","",false);
   url.setInputType(InputType.TYPE_CLASS_TEXT|InputType.TYPE_TEXT_VARIATION_PASSWORD|InputType.TYPE_TEXT_FLAG_NO_SUGGESTIONS);
   url.setImeOptions(url.getImeOptions()|EditorInfo.IME_FLAG_NO_PERSONALIZED_LEARNING);
   if(!original.optString("url").isEmpty())url.setHint(host.t("留空保留已存地址","Leave blank to keep the saved URL"));
   TextView label=new TextView(host);label.setText(host.t("格式","Format"));body.addView(label);
   format=new Spinner(host);format.setAdapter(new ArrayAdapter<>(host,android.R.layout.simple_spinner_dropdown_item,FORMATS));body.addView(format);
   int selected=formatIndex(original.optString("format"));
   if(selected<0){notice(host,host.t("不支持此规则格式，仅可查看。","Unsupported rule format; editing is unavailable."));return;}format.setSelection(selected);
  }
  AlertDialog.Builder builder=new AlertDialog.Builder(host).setTitle(manual?host.t("手动规则","Manual rule"):host.t("URL 规则","URL rule"))
   .setView(scroll).setNegativeButton(android.R.string.cancel,null).setPositiveButton(host.t("保存","Save"),null);
  if(index>=0)builder.setNeutralButton(host.t("删除","Delete"),null);
  editor=builder.create();secureShow(editor);editor.getButton(AlertDialog.BUTTON_POSITIVE).setOnClickListener(view->commit(false));
  if(index>=0)editor.getButton(AlertDialog.BUTTON_NEUTRAL).setOnClickListener(view->secureShow(new AlertDialog.Builder(host)
   .setMessage(host.t("删除此规则？","Delete this rule?" )).setNegativeButton(android.R.string.cancel,null)
   .setPositiveButton(host.t("删除","Delete"),(dialog,which)->commit(true)).create()));
 }
 private static int formatIndex(String value){
  String normalized=value.toLowerCase(java.util.Locale.ROOT);
  if(normalized.isEmpty())return 0;
  if(normalized.equals("binary"))normalized="srs";
  if(normalized.equals("source"))normalized="json";
  return java.util.Arrays.asList(FORMATS).indexOf(normalized);
 }
 private static boolean validUrl(String value){
  try{URI parsed=new URI(value);int port=parsed.getPort();
   return ("https".equalsIgnoreCase(parsed.getScheme())||"http".equalsIgnoreCase(parsed.getScheme()))&&parsed.getHost()!=null&&
    parsed.getRawUserInfo()==null&&parsed.getRawFragment()==null&&!parsed.getRawAuthority().endsWith(":")&&port!=0&&port<=65535;
  }catch(java.net.URISyntaxException invalid){return false;}
 }
 private static boolean contains(JSONArray values,String id){
  for(int pos=0;values!=null&&pos<values.length();pos++)if(id.equals(values.optString(pos)))return true;return false;
 }
 private boolean referenced()throws JSONException{
  JSONArray scenes=draft.optJSONArray("scenarios");
  for(int pos=0;scenes!=null&&pos<scenes.length();pos++){
   JSONObject scene=scenes.getJSONObject(pos);if(contains(scene.optJSONArray("match_order"),id))return true;
   JSONArray bindings=scene.optJSONArray("bindings");for(int slot=0;bindings!=null&&slot<bindings.length();slot++){
    JSONObject binding=bindings.getJSONObject(slot);if(id.equals(binding.optString("rule_set_id"))||contains(binding.optJSONArray("condition_ids"),id))return true;
   }
  }return false;
 }
 private static boolean validDomain(String value){
  try{String suffix=value.startsWith(".")?value.substring(1):value;
   String ascii=IDN.toASCII(suffix,IDN.USE_STD3_ASCII_RULES);return !ascii.isEmpty()&&ascii.length()<=253&&!ascii.startsWith(".")&&!ascii.endsWith(".");
  }catch(IllegalArgumentException invalid){return false;}
 }
 private static boolean validCidr(String value){
  String[] parts=value.split("/",-1);if(parts.length!=2||!parts[1].matches("[0-9]{1,3}"))return false;
  String address=parts[0];int bits=Integer.parseInt(parts[1]);
  if(address.contains(":")){
   if(bits>128||!address.matches("[A-Fa-f0-9:.]+"))return false;
   try{InetAddress.getByName(address);return true;}catch(Exception invalid){return false;}
  }
  String[] octets=address.split("\\.",-1);if(bits>32||octets.length!=4)return false;
  for(String octet:octets)if(!octet.matches("0|[1-9][0-9]{0,2}")||Integer.parseInt(octet)>255)return false;return true;
 }
 private JSONArray values(EditText field,boolean domain){
  JSONArray result=new JSONArray();for(String raw:field.getText().toString().split("\n")){
   String value=raw.trim();if(value.isEmpty())continue;
   if(!(domain?validDomain(value):validCidr(value))){field.setError(domain?host.t("域名无效","Invalid domain"):host.t("CIDR 无效","Invalid CIDR"));field.requestFocus();return null;}
   result.put(value);
  }return result;
 }
 private void commit(boolean delete){
  try{
   if(index>=0&&(delete||(original.optBoolean("enabled")&&!enabled.isChecked()))&&referenced()){
    notice(host,host.t("请先解除场景对该规则的引用。","Remove scenario references to this rule first."));return;
   }
   JSONObject rule=new JSONObject();
   if(!delete){
    String title=name.getText().toString().trim();if(title.isEmpty()){name.setError(host.t("请输入名称","Enter a name"));name.requestFocus();return;}
    rule.put("id",id).put("name",title).put("enabled",enabled.isChecked());
    if(domains!=null){
     JSONArray domainList=values(domains,true);if(domainList==null)return;JSONArray ranges=values(cidrs,false);if(ranges==null)return;
     if(domainList.length()+ranges.length()==0){domains.setError(host.t("至少填写一个域名或 CIDR","Enter at least one domain or CIDR"));domains.requestFocus();return;}
     rule.put("type","manual").put("domains",domainList).put("cidrs",ranges);
    }else{
     String remote=url.getText().toString().trim();if(remote.isEmpty())remote=original.optString("url");
     if(!validUrl(remote)){
      url.setError(host.t("请输入有效的 HTTP(S) 地址","Enter a valid HTTP(S) URL"));url.requestFocus();return;}
     rule.put("type","url").put("url",remote);
     if(index<0||format.getSelectedItemPosition()!=formatIndex(original.optString("format")))rule.put("format",FORMATS[format.getSelectedItemPosition()]);
    }
   }
   editor.dismiss();IO.execute(()->save(delete,rule));
  }catch(Exception failure){notice(host,host.t("未保存。请断开连接并重新打开规则后重试。","Not saved. Disconnect and reopen the rule before retrying."));return;}
 }
 private void save(boolean delete,JSONObject changes){
  try{
   JSONObject next=new JSONObject(draft.toString());JSONArray rules=next.optJSONArray("rule_sets");
   if(rules==null){rules=new JSONArray();next.put("rule_sets",rules);}
   if(delete)rules.remove(index);else if(index<0)rules.put(changes);else{
    JSONObject rule=rules.getJSONObject(index);
    for(java.util.Iterator<String> keys=changes.keys();keys.hasNext();){String key=keys.next();rule.put(key,changes.get(key));}
   }
   new ProfileStore(host).saveIdleResource(next.toString());
  }catch(Exception failure){host.runOnUiThread(()->{if(alive(host))notice(host,host.t("未保存。请断开连接并重新打开规则后重试。","Not saved. Disconnect and reopen the rule before retrying."));});return;}
  host.runOnUiThread(()->{if(alive(host))host.reload();});
 }
}
