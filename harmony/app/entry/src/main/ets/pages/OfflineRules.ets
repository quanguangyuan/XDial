import { picker } from '@kit.CoreFileKit';
import { util } from '@kit.ArkTS';
import bridge from 'libxdialbridge.so';
import { loadSessionProfile, readBounded, hasProfile } from '../Profile';

class Rule {
  id: string = '';
  name: string = '';
  cache_key: string = '';
  state: string = '';
}

@Component
export struct OfflineRules {
  @Prop idle: boolean;
  @Link busy: boolean;
  @Link notice: string;
  @Consume lang: string;
  @State rules: Rule[] = [];
  private profileDir: string = '';
  private tr(zh: string, en: string): string { return this.lang === 'en' ? en : zh; }

  aboutToAppear(): void {
    this.profileDir = this.getUIContext().getHostContext()!.filesDir;
    this.refresh();
  }

  private async refresh(): Promise<void> {
    try {
      if (!hasProfile(this.profileDir)) return;
      const stored = await loadSessionProfile(this.profileDir);
      this.rules = JSON.parse(bridge.document(stored.profile, 'offline_rules', this.profileDir, 0)) as Rule[];
    } catch {
      this.notice = this.tr('读取离线规则失败', 'Could not load offline rules');
    }
  }

  private async importRule(rule: Rule): Promise<void> {
    if (this.busy || !this.idle) return;
    this.busy = true;
    try {
      const files = await new picker.DocumentViewPicker(this.getUIContext().getHostContext()!).select({ maxSelectNumber: 1 });
      if (!files.length) return;
      const bytes = await readBounded(files[0], 1024 * 1024);
      const data = new util.Base64Helper().encodeToStringSync(bytes);
      const input = JSON.stringify({ base: this.profileDir, id: rule.id, key: rule.cache_key, data: data });
      const stored = await loadSessionProfile(this.profileDir);
      if (!this.idle) return;
      bridge.document(stored.profile, 'offline_import', input, 0);
      this.notice = this.tr('已校验并保存离线规则', 'Rule file verified and saved');
      await this.refresh();
    } catch {
      this.notice = this.tr('规则导入失败，请检查来源、格式和大小（最多 1 MiB）', 'Check the file source, format and size (1 MiB maximum).');
    } finally {
      this.busy = false;
    }
  }

  build() {
    Column({ space: 12 }) {
      ForEach(this.rules, (rule: Rule) => {
        Button({ type: ButtonType.Normal }) {
          Row({ space: 8 }) {
            Text(rule.name || rule.id).fontSize(16).fontColor($r('app.color.ink')).layoutWeight(1)
            Text(rule.state === 'valid' ? this.tr('已缓存', 'Cached') :
              rule.state === 'stale' ? this.tr('更新缓存', 'Update cache') : this.tr('导入文件', 'Import file'))
              .fontSize(14).fontColor($r('app.color.ink_secondary'))
            Text('›').fontSize(20).fontColor($r('app.color.ink_secondary'))
          }.width('100%').padding(16)
        }.width('100%').padding(0).borderRadius(16).backgroundColor($r('app.color.surface'))
          .enabled(this.idle && !this.busy).onClick(() => this.importRule(rule))
      }, (rule: Rule) => rule.cache_key + rule.state)
      Text(!this.rules.length ? this.tr('当前配置没有在线规则集', 'No remote rule sets in this configuration') :
        this.idle ? this.tr('请选择与规则集来源匹配的文件，最大 1 MiB。', 'Choose a matching rule file up to 1 MiB.') :
        this.tr('请先断开连接再导入。', 'Disconnect before importing.')).fontSize(14).fontColor($r('app.color.ink_secondary'))
    }.width('100%').alignItems(HorizontalAlign.Start)
  }
}
