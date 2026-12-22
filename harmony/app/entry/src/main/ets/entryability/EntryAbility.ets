import { ExtensionBinding } from '../ExtensionBinding';
import { SessionKeepAlive } from '../SessionKeepAlive';
import { UIAbility } from '@kit.AbilityKit';
import { window } from '@kit.ArkUI';
import { hilog } from '@kit.PerformanceAnalysisKit';

const LOG_DOMAIN = 0x0000;
const LOG_TAG = 'XDial';

export default class EntryAbility extends UIAbility {
  onWindowStageCreate(stage: window.WindowStage): void {
    ExtensionBinding.attach(this.context);
    SessionKeepAlive.attach(this.context);
    stage.loadContent('pages/Index', err => {
      if (err.code) hilog.error(LOG_DOMAIN, LOG_TAG, 'page load failed %{public}d', err.code);
    });
  }

  onDestroy(): void {
    ExtensionBinding.detach();
    SessionKeepAlive.detach();
  }
}
