package com.xd.xdial.android;

/**
 * Android-only handling of an established session that drops.
 *
 * The core already retries the AnyConnect Line locally (0 / 2 / 5 s). When that
 * budget is spent it reports ErrCodeNetwork. A session that already carried
 * traffic keeps the user's connection intent and is re-dialed through the normal
 * startup path, whose structured classification still ends the intent on
 * credentials, certificates or config. Sessions that keep dropping right after
 * connecting are not re-dialed forever.
 */
final class RuntimeRecovery {
 /** A session that lasted this long counts as healthy before it dropped. */
 static final long STABLE_MS = 60_000;
 /** Consecutive short-lived sessions after which a drop is no longer re-dialed. */
 static final int QUICK_DROP_LIMIT = 3;

 private int quickDrops;

 // The first dial can already be waiting for recovery. Use the same preference
 // on failure and on screen-on, including changes made while waiting.
 static boolean enabled(boolean previouslyConnected,boolean retryAfterDrop,boolean resumeOnChange) {
  return previouslyConnected ? retryAfterDrop : resumeOnChange;
 }

 /** connectedForMs is how long the dropped session carried traffic; <= 0 if unknown. */
 boolean allowRedial(long connectedForMs) {
  if (connectedForMs >= STABLE_MS) {
   quickDrops = 0;
   return true;
  }
  quickDrops++;
  return quickDrops < QUICK_DROP_LIMIT;
 }

 void reset() { quickDrops = 0; }
}
