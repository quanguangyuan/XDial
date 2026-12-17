package com.xd.xdial.android;

/** Network callbacks may arrive while the lifecycle worker is blocked in Go.
 * Record the selected network immediately, without waiting for that worker.
 * A duplicate callback or the loss of an unrelated network is not a handover. */
final class UnderlayAttempt<N,L> {
 private N selected,network;
 private L links;
 private boolean moved;

 synchronized void available(N next){
  selected=next;
  if(network!=null&&!network.equals(next))moved=true;
 }
 synchronized void lost(N previous){
  if(previous.equals(selected))selected=null;
  if(previous.equals(network))moved=true;
 }
 synchronized void begin(N captured,L snapshot){
  network=captured;links=snapshot;
  moved=selected!=null&&!captured.equals(selected);
 }
 synchronized void clear(){selected=null;network=null;links=null;moved=false;}
 synchronized N network(){return network;}
 synchronized boolean changed(L current){
  return network!=null&&(moved||current==null||!current.equals(links));
 }

 static boolean retryable(boolean stopped,boolean denied,boolean transientCause,boolean retryOnChange,boolean changed){
  return !stopped&&!denied&&(transientCause||(retryOnChange&&changed));
 }
}
