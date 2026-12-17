package com.xd.xdial.android;

import java.util.regex.Matcher;
import java.util.regex.Pattern;

/** Turns the core's sanitized cause chain into one readable sentence. Unknown causes are shown as they are. */
final class FailureReason {
 private static final Pattern RULE=Pattern.compile("rule set \"((?:\\\\.|[^\"\\\\])*)\" is unavailable");
 private static final Pattern HOST=Pattern.compile("https?://([^/\\s\"]+)");
 private static final Pattern STATUS=Pattern.compile("\\bHTTP ([0-9]{3})\\b");
 private static final int MAX_UNKNOWN=160;
 private FailureReason(){}

 /** A headline more specific than the failed stage, or "" to keep the stage. */
 static String headline(String detail){return detail!=null&&RULE.matcher(detail).find()?"规则下载失败":"";}

 static String describe(String detail,boolean english){
  if(detail==null||detail.isEmpty())return "";
  Matcher rule=RULE.matcher(detail);
  String cause=cause(detail,english);
  if(!rule.find())return cause;
  return (english?"Rule set “"+name(rule)+"”: ":"规则「"+name(rule)+"」：")+cause;
 }

 /** The core quotes names with Go's %q, which escapes quotes and backslashes. */
 private static String name(Matcher rule){return rule.group(1).replaceAll("\\\\(.)","$1");}

 private static String cause(String detail,boolean english){
  Matcher found=HOST.matcher(detail);
  String host=found.find()?found.group(1):(english?"the server":"服务器");
  Matcher status=STATUS.matcher(detail);
  if(detail.contains("could not be resolved")||detail.contains("no such host"))return english?"Could not resolve "+host:"无法解析 "+host+" 的地址";
  if(status.find())return english?host+" returned HTTP "+status.group(1):host+" 返回 HTTP "+status.group(1);
  if(detail.contains("x509:")||detail.contains("tls: "))return english?"Certificate or TLS check failed for "+host:host+" 的证书或 TLS 校验失败";
  if(detail.contains("deadline exceeded")||detail.contains("Client.Timeout")||detail.contains("i/o timeout")||detail.contains("timed out"))return english?"Timed out connecting to "+host:"连接 "+host+" 超时";
  if(detail.contains("could not be reached")||detail.contains("connection refused")||detail.contains("connection reset")||detail.contains("no route to host")||detail.contains("network is unreachable"))return english?"Could not reach "+host:"连不上 "+host;
  if(detail.contains("AnyConnect credentials are missing"))return english?"The company VPN account or password is missing":"公司 VPN 账号或密码未填写";
  if(detail.contains("remote rule set is missing an address"))return english?"A remote rule set has no address":"有远程规则没有填写地址";
  if(detail.contains("no valid offline cache"))return english?"There is no offline copy yet":"本机还没有离线副本";
  if(detail.contains("VPN permission revoked"))return english?"VPN permission was revoked":"VPN 授权已撤销";
  if(detail.contains("protected network unavailable"))return english?"Could not open a connection on the current network":"无法在当前网络上建立连接";
  return detail.length()>MAX_UNKNOWN?detail.substring(0,MAX_UNKNOWN)+"…":detail;
 }
}
