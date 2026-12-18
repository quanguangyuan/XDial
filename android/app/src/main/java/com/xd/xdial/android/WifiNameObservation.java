package com.xd.xdial.android;

/** Session-local Wi-Fi observations, confined to the tunnel lifecycle worker. */
final class WifiNameObservation {
 // Three survey intervals. Only a real reading can extend the window.
 private static final long MAX_AGE_MS=15_000;
 private long networkHandle,readAt;
 private String path="",name="";

 String observe(long network,String currentPath,String sample,long now){
  if(!sample.trim().isEmpty()){
   networkHandle=network;
   path=currentPath;
   name=sample;
   readAt=now;
  }else if(network!=networkHandle||!path.equals(currentPath)||now-readAt>=MAX_AGE_MS){
   clear();
  }
  return name;
 }

 void clear(){
  name=path="";
  networkHandle=readAt=0;
 }
}
