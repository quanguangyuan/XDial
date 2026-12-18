package com.xd.xdial.android;

public final class RuntimeRecoveryTest {
 private static void check(boolean condition,String event){if(!condition)throw new AssertionError(event);}

 public static void main(String[] args){
  check(RuntimeRecovery.enabled(false,false,true),"first dial follows network-change preference");
  check(!RuntimeRecovery.enabled(false,true,false),"drop preference cannot restart first dial");
  check(RuntimeRecovery.enabled(true,true,false),"established session follows drop preference");
  check(!RuntimeRecovery.enabled(true,false,true),"disabling drop recovery while parked prevents wake");
  RuntimeRecovery recovery=new RuntimeRecovery();
  check(recovery.allowRedial(RuntimeRecovery.STABLE_MS),"drop after a stable session");
  check(recovery.allowRedial(59_999),"first quick drop");
  check(recovery.allowRedial(0),"second quick drop, unknown uptime");
  check(!recovery.allowRedial(5_000),"third consecutive quick drop stops");
  check(recovery.allowRedial(60_000),"stable session clears the quick-drop count");
  check(recovery.allowRedial(1_000)&&recovery.allowRedial(1_000),"budget restored");
  recovery.reset();
  check(recovery.allowRedial(1_000)&&recovery.allowRedial(1_000),"reset clears the count");
  System.out.println("RuntimeRecoveryTest passed");
 }
}
