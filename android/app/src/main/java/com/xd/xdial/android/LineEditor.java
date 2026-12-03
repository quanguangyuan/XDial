package com.xd.xdial.android;

import android.app.AlertDialog;
import android.text.InputType;
import android.view.View;
import android.view.WindowManager;
import android.widget.*;
import java.util.LinkedHashMap;
import java.util.Map;
import java.util.UUID;
import org.json.JSONArray;
import org.json.JSONObject;

final class LineEditor {
 private static final String[] TYPES={"vpn","trojan","shadowsocks","vmess","anytls","tailscale"};
 private final LinesRulesActivity host;
 private final JSONObject draft,line;
 private final int index;
 private final LinearLayout fields;
 private final Map<String,EditText> inputs=new LinkedHashMap<>();
 private final Map<String,CheckBox> options=new LinkedHashMap<>();
 private final CheckBox enabled;
 static void open(LinesRulesActivity host,String id){
  if(TunnelService.active){notice(host,"请先断开连接。","Disconnect before editing.");return;}
  try{
   JSONObject draft=new JSONObject(new ProfileStore(host).load());JSONArray lines=draft.getJSONArray("lines");
   if(id==null||id.isEmpty()){
    String[] names={"AnyConnect","Trojan","Shadowsocks","VMess","AnyTLS","Tailscale"};
    new AlertDialog.Builder(host).setTitle(host.t("新线路类型","New line type")).setItems(names,(dialog,which)->{
     try{JSONObject line=new JSONObject().put("id",UUID.randomUUID().toString()).put("type",TYPES[which]).put("enabled",false);
      new LineEditor(host,draft,line,-1).show();}catch(Exception error){failed(host);}
    }).setNegativeButton(android.R.string.cancel,null).show();return;
   }
   for(int pos=0;pos<lines.length();pos++){
    JSONObject line=lines.getJSONObject(pos);if(!id.equals(line.getString("id")))continue;
    if("direct".equals(id)||"direct".equals(line.getString("type"))){notice(host,"内置直连不可编辑。","The built-in direct line cannot be edited.");return;}
    new LineEditor(host,draft,line,pos).show();return;
   }
   failed(host);
  }catch(Exception error){failed(host);}
 }
 private LineEditor(LinesRulesActivity host,JSONObject draft,JSONObject line,int index){
  this.host=host;this.draft=draft;this.line=line;this.index=index;
  fields=new LinearLayout(host);fields.setOrientation(LinearLayout.VERTICAL);int pad=Math.round(20*host.getResources().getDisplayMetrics().density);fields.setPadding(pad,0,pad,pad);
  enabled=new CheckBox(host);enabled.setText(host.t("启用","Enabled"));enabled.setChecked(line.optBoolean("enabled"));fields.addView(enabled);
 }
 private static void notice(LinesRulesActivity host,String zh,String en){Toast.makeText(host,host.t(zh,en),Toast.LENGTH_LONG).show();}
 private static void failed(LinesRulesActivity host){notice(host,"未保存。请重新打开并检查配置与连接状态。","Nothing saved. Reopen the editor and check the configuration and connection state.");}
 private static boolean secret(String key){return key.endsWith("_password")||key.equals("vmess_uuid");}
 private void field(String key,String zh,String en){
  TextView title=new TextView(host);title.setText(host.t(zh,en));fields.addView(title);EditText value=new EditText(host);value.setSingleLine(true);
  value.setInputType(key.endsWith("_port")||key.equals("vmess_alt_id")?InputType.TYPE_CLASS_NUMBER:InputType.TYPE_CLASS_TEXT|(secret(key)?InputType.TYPE_TEXT_VARIATION_PASSWORD:InputType.TYPE_TEXT_FLAG_NO_SUGGESTIONS));
  value.setSaveEnabled(false);value.setImportantForAutofill(View.IMPORTANT_FOR_AUTOFILL_NO);value.setId(View.generateViewId());title.setLabelFor(value.getId());
  if(secret(key)){if(!line.optString(key).isEmpty())value.setHint(host.t("已保存；留空保留","Saved; leave blank to keep"));}else value.setText(line.optString(key));
  fields.addView(value);inputs.put(key,value);
 }
 private void option(String key,String zh,String en){CheckBox box=new CheckBox(host);box.setText(host.t(zh,en));box.setChecked(line.optBoolean(key));fields.addView(box);options.put(key,box);}
 private void show(){
  field("name","名称","Name");String type=line.optString("type"),prefix=type.equals("shadowsocks")?"ss":type;
  if(type.equals("tailscale")){field("tailscale_exit_node","出口节点（可选）","Exit node (optional)");option("tailscale_magic_dns","使用 MagicDNS","Use MagicDNS");}
  else if(type.equals("ss")||java.util.Arrays.asList(TYPES).contains(type)){
   field(prefix+"_server","服务器","Server");if(!type.equals("vpn"))field(prefix+"_port","端口","Port");
   if(type.equals("vpn"))field("vpn_username","用户名","Username");if(prefix.equals("ss"))field("ss_method","加密方法","Cipher method");
   if(type.equals("vmess"))field("vmess_uuid","UUID","UUID");else field(prefix+"_password","密码","Password");
   if(type.equals("trojan")||type.equals("anytls"))field(prefix+"_sni","SNI","SNI");
   if(type.equals("vmess"))field("vmess_alt_id","Alter ID","Alter ID");
   if(type.equals("vpn")||type.equals("trojan")||type.equals("anytls"))option("allow_insecure","跳过证书验证","Skip certificate verification");
  }
  ScrollView scroll=new ScrollView(host);scroll.addView(fields);
  AlertDialog.Builder builder=new AlertDialog.Builder(host).setTitle((index<0?host.t("添加线路","Add line"):host.t("编辑线路","Edit line"))+" · "+type).setView(scroll).setNegativeButton(android.R.string.cancel,null).setPositiveButton(host.t("保存","Save"),null);
  if(index>=0)builder.setNeutralButton(host.t("删除","Delete"),null);
  AlertDialog dialog=builder.create();dialog.getWindow().addFlags(WindowManager.LayoutParams.FLAG_SECURE);dialog.show();
  dialog.getButton(AlertDialog.BUTTON_POSITIVE).setOnClickListener(view->submit(dialog,false));
  if(index>=0)dialog.getButton(AlertDialog.BUTTON_NEUTRAL).setOnClickListener(view->new AlertDialog.Builder(host).setTitle(host.t("删除这条线路？","Delete this line?")).setMessage(host.t("保存后无法撤销。","This cannot be undone.")).setNegativeButton(android.R.string.cancel,null).setPositiveButton(host.t("删除","Delete"),(confirm,which)->submit(dialog,true)).show());
 }
 private JSONObject edited()throws Exception{
  JSONObject result=new JSONObject(line.toString()).put("enabled",enabled.isChecked());
  for(Map.Entry<String,CheckBox> entry:options.entrySet())result.put(entry.getKey(),entry.getValue().isChecked());
  for(Map.Entry<String,EditText> entry:inputs.entrySet()){
   String key=entry.getKey();EditText input=entry.getValue();String value=input.getText().toString();if(!secret(key))value=value.trim();
   if(secret(key)&&value.isEmpty()&&!line.optString(key).isEmpty())continue;
   if(value.isEmpty()){
    if((key.equals("name")||enabled.isChecked())&&!key.endsWith("_sni")&&!key.equals("vmess_alt_id")&&!key.equals("tailscale_exit_node")){input.setError(host.t("请填写此项","Required"));return null;}
    result.remove(key);continue;
   }
   if(key.equals("vmess_alt_id")){
    try{int number=Integer.parseInt(value);if(number<0||number>65535)throw new NumberFormatException();result.put(key,number);}catch(NumberFormatException invalid){input.setError(host.t("请输入 0–65535","Enter 0 to 65535"));return null;}
   }else if(key.endsWith("_port")){
    int port;try{port=Integer.parseInt(value);}catch(NumberFormatException invalid){port=0;}
    if(port<1||port>65535){input.setError(host.t("端口须为 1–65535","Enter a port from 1 to 65535"));return null;}result.put(key,port);
   }else if(key.equals("vmess_uuid")&&!value.matches("(?i)[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}")){input.setError(host.t("UUID 无效","Invalid UUID"));return null;}
   else result.put(key,value);
  }
  return result;
 }
 private void submit(AlertDialog dialog,boolean delete){
  try{
   if(TunnelService.active){notice(host,"请先断开连接。","Disconnect before editing.");return;}
   ProfileStore store=new ProfileStore(host);
   if(index>=0&&(delete||line.optBoolean("enabled")&&!enabled.isChecked())&&referenced(draft,new JSONObject(store.librarySnapshot()),line.getString("id"))){notice(host,"线路仍被使用，请先解除引用。","Remove this line from scenarios, groups and downloads first.");return;}
   JSONObject candidate=new JSONObject(draft.toString());JSONArray lines=candidate.getJSONArray("lines");
   if(delete)lines.remove(index);else{JSONObject change=edited();if(change==null)return;if(index<0)lines.put(change);else lines.put(index,change);}
   store.saveIdleResource(candidate.toString());dialog.dismiss();host.reload();
  }catch(Exception error){failed(host);}
 }
 static boolean referenced(JSONObject draft,JSONObject library,String id)throws Exception{
  JSONArray scenes=draft.getJSONArray("scenarios");for(int pos=0;pos<scenes.length();pos++){
   JSONObject scene=scenes.getJSONObject(pos);if(id.equals(scene.optString("default_line_id")))return true;
   JSONArray bindings=scene.optJSONArray("bindings");for(int item=0;bindings!=null&&item<bindings.length();item++)if(id.equals(bindings.getJSONObject(item).optString("line_id")))return true;
  }
  JSONArray lines=draft.getJSONArray("lines");for(int pos=0;pos<lines.length();pos++){
   JSONObject line=lines.getJSONObject(pos);if(id.equals(line.optString("group_default")))return true;
   JSONArray members=line.optJSONArray("group_members");for(int item=0;members!=null&&item<members.length();item++)if(id.equals(members.getString(item)))return true;
  }
  JSONArray rules=draft.optJSONArray("rule_sets");for(int pos=0;rules!=null&&pos<rules.length();pos++)if(id.equals(rules.getJSONObject(pos).optString("fetch_line_id")))return true;
  JSONArray profiles=library.getJSONArray("profiles");for(int pos=0;pos<profiles.length();pos++){
   JSONObject source=profiles.getJSONObject(pos).optJSONObject("source");if(source!=null&&id.equals(source.optString("fetchLineID")))return true;
  }
  return false;
 }
}
