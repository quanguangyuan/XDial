// Keeps the host process connected to the running VPN extension.
//
// The system VPN service launches XDialVpnAbility, so no app process counts as
// connected to it and it sits in the first low-memory-kill tier (oom_score_adj
// 500, observed on ALN-AL00 7.0.0.111). Binding the host process to it moves the
// extension to the host's tier. connectServiceExtensionAbility is documented for
// ServiceExtensionAbility only; the vpn extension accepts it on the tested system
// version, so the bind is best effort and the host still restarts a lost extension.
import { hilog } from '@kit.PerformanceAnalysisKit';
import { bundleManager, common, Want } from '@kit.AbilityKit';
import { rpc } from '@kit.IPCKit';

// A bind starts its target when it is not running. Binding only against a
// heartbeat this recent keeps the host from launching an extension that just died.
const BIND_MAX_HEARTBEAT_AGE_MS: number = 3000;
const BIND_RETRY_MS: number = 10000;
export const BIND_ONLY_PARAM: string = 'bindOnly';

export class ExtensionBinding {
  private static ctx?: common.UIAbilityContext;
  private static token: string = '';
  private static connectionId: number = -1;
  private static generation: number = 0;
  private static nextBindAtMs: number = 0;
  // After a lost or refused bind, only a heartbeat written later proves a live extension.
  private static needsHeartbeatAfterMs: number = 0;

  static attach(ctx: common.UIAbilityContext): void {
    ExtensionBinding.ctx = ctx;
  }

  static detach(): void {
    ExtensionBinding.release();
    ExtensionBinding.ctx = undefined;
  }

  // A new request must have left the host after the last disconnection.
  static sync(token: string, heartbeatAtMs: number): void {
    const ctx = ExtensionBinding.ctx;
    if (!ctx || !token) return;
    if (token !== ExtensionBinding.token) {
      ExtensionBinding.release();
      ExtensionBinding.token = token;
    }
    const now = Date.now();
    if (ExtensionBinding.connectionId >= 0 || now < ExtensionBinding.nextBindAtMs ||
      heartbeatAtMs <= 0 || heartbeatAtMs <= ExtensionBinding.needsHeartbeatAfterMs ||
      heartbeatAtMs > now || now - heartbeatAtMs > BIND_MAX_HEARTBEAT_AGE_MS) {
      return;
    }
    const generation = ++ExtensionBinding.generation;
    const options: common.ConnectOptions = {
      onConnect: (_element: bundleManager.ElementName, _remote: rpc.IRemoteObject): void => {
        if (generation === ExtensionBinding.generation) hilog.info(0, 'XDialSession', 'VPN extension bound');
      },
      onDisconnect: (_element: bundleManager.ElementName): void => {
        if (generation !== ExtensionBinding.generation) return;
        // The extension process ended: stopped, or reclaimed by the system.
        ExtensionBinding.drop(false);
      },
      onFailed: (_code: number): void => {
        if (generation !== ExtensionBinding.generation) return;
        ExtensionBinding.drop(true);
      }
    };
    const parameters: Record<string, Object> = {};
    parameters[BIND_ONLY_PARAM] = true;
    const want: Want = { bundleName: ctx.applicationInfo.name, abilityName: 'XDialVpnAbility', parameters: parameters };
    try {
      const id = ctx.connectServiceExtensionAbility(want, options);
      if (generation !== ExtensionBinding.generation) {
        // A callback already ended this attempt; do not keep a stray connection.
        if (id >= 0) ctx.disconnectServiceExtensionAbility(id).catch((): void => {});
        return;
      }
      if (id < 0) {
        ExtensionBinding.drop(true);
        return;
      }
      ExtensionBinding.connectionId = id;
    } catch (e) {
      if (generation === ExtensionBinding.generation) ExtensionBinding.drop(true);
    }
  }

  // Releases the binding before a stop and whenever no session owns the extension.
  static release(): void {
    ExtensionBinding.token = '';
    const id = ExtensionBinding.connectionId;
    if (id < 0) return;
    ExtensionBinding.drop(false);
    ExtensionBinding.nextBindAtMs = 0;
    try {
      ExtensionBinding.ctx?.disconnectServiceExtensionAbility(id).catch((): void => {});
    } catch (e) {
      // The system drops the connection when either process exits.
    }
  }

  private static drop(retryLater: boolean): void {
    ExtensionBinding.generation++;
    ExtensionBinding.connectionId = -1;
    ExtensionBinding.needsHeartbeatAfterMs = Date.now();
    if (retryLater) ExtensionBinding.nextBindAtMs = Date.now() + BIND_RETRY_MS;
  }
}
