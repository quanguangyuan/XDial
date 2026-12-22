import { localize } from '../Language';
import { Account, updateAccount } from '../Catalog';

@Component
export struct Accounts {
  @Consume lang: string;
  private tr(zh: string, en: string): string { return this.lang === 'en' ? en : zh; }
  @Prop items: Account[];
  @Prop blocked: boolean = false;
  @Prop compact: boolean = false;
  open: (item: Account) => void = () => {};

  build() {
    Column({ space: this.compact ? 8 : 10 }) {
      Text(this.tr('账号', 'Account')).fontSize(this.compact ? 14 : 15).fontWeight(this.compact ? FontWeight.Medium : FontWeight.Bold)
        .fontColor($r('app.color.ink_secondary')).padding({ left: this.compact ? 12 : 0 })
      ForEach(this.items, (item: Account) => {
        Row({ space: 14 }) {
          Stack() {
            Image(this.compact || item.user ? $r('app.media.home_account') : $r('app.media.home_account_add'))
              .width(26).height(26).fillColor($r('app.color.accent')).accessibilityLevel('no')
          }.width(this.compact ? 30 : 44).height(this.compact ? 30 : 44)
          Column({ space: 3 }) {
            Text(item.name || this.tr('VPN 账号', 'VPN Account')).fontWeight(FontWeight.Bold).fontSize(17).fontColor($r('app.color.ink'))
            Text(item.user || this.tr('未登录', 'Not signed in')).fontSize(14).fontColor($r('app.color.ink_secondary')).maxLines(1)
              .textOverflow({ overflow: TextOverflow.Ellipsis })
          }.layoutWeight(1).alignItems(HorizontalAlign.Start)
          Image($r('app.media.home_chevron')).width(14).height(14).fillColor($r('app.color.account_chevron')).accessibilityLevel('no')
        }.width('100%').padding(16).backgroundColor($r('app.color.surface')).borderRadius(22)
        .enabled(!this.blocked).opacity(this.blocked ? 0.5 : 1)
        .accessibilityGroup(true).accessibilityText((item.name || this.tr('VPN 账号', 'VPN Account')) + '，' + (item.user || this.tr('未登录', 'Not signed in'))).onClick(() => this.open(item))
      }, (item: Account) => JSON.stringify(item))
    }.width('100%').alignItems(HorizontalAlign.Start)
  }
}

@Component
export struct AccountEditor {
  @Consume lang: string;
  private tr(zh: string, en: string): string { return this.lang === 'en' ? en : zh; }
  private local(value: string): string { return localize(value, this.lang); }
  @Prop item: Account;
  @Prop version: Uint8Array;
  @Prop idle: boolean;
  @Link busy: boolean;
  @State username: string = '';
  @State password: string = '';
  @State error: string = '';
  cancel: () => void = () => {};
  done: () => Promise<void> = async () => {};

  aboutToAppear(): void { this.username = this.item.user; }
  aboutToDisappear(): void { this.password = ''; }

  private canSave(): boolean {
    return this.idle && !this.busy && !!this.username.trim() && !!this.password;
  }

  private async save(clear: boolean): Promise<void> {
    if (!this.idle || this.busy) return;
    if (clear ? !this.item.user : !this.canSave()) return;
    this.error = '';
    this.busy = true;
    try {
      await updateAccount(this.getUIContext().getHostContext()!.filesDir, this.version, this.item.id,
        clear ? '' : this.username, clear ? '' : this.password);
      this.password = '';
      await this.done();
    } catch {
      this.error = '保存失败，请检查配置后重试';
    } finally {
      this.busy = false;
    }
  }

  private confirmSignOut(): void {
    if (!this.idle || this.busy) return;
    this.getUIContext().showAlertDialog({
      title: this.tr('退出账号？', 'Sign out?'),
      message: this.tr('将清除这条线路保存在本机的用户名和密码。', 'Remove the saved credentials for this line from this device.'),
      primaryButton: { value: this.tr('取消', 'Cancel'), action: () => {} },
      secondaryButton: { value: this.tr('退出', 'Sign Out'), action: () => this.save(true) }
    });
  }

  @Builder
  header() {
    Row() {
      Button(this.tr('取消', 'Cancel')).type(ButtonType.Normal).width(80).height(44)
        .fontSize(16).fontColor($r('app.color.accent')).backgroundColor(Color.Transparent)
        .enabled(!this.busy).onClick(() => {
          this.password = '';
          this.cancel();
        })
      Text(this.tr('VPN 账号', 'VPN Account')).fontSize(18).fontWeight(FontWeight.Bold)
        .fontColor($r('app.color.ink')).layoutWeight(1).textAlign(TextAlign.Center)
      Row() {
        Button(this.tr('保存', 'Save')).type(ButtonType.Capsule).height(36).padding({ left: 16, right: 16 })
          .fontSize(15).fontWeight(FontWeight.Medium).fontColor($r('app.color.surface'))
          .backgroundColor($r('app.color.accent')).enabled(this.canSave()).opacity(this.canSave() ? 1 : 0.45)
          .onClick(() => this.save(false))
      }.width(80).justifyContent(FlexAlign.End)
    }.width('100%').padding({ left: 8, right: 16, top: 8, bottom: 4 })
  }

  @Builder
  credentials() {
    Column() {
      Row({ space: 8 }) {
        Text(this.tr('用户名', 'Username')).width(84).fontSize(16).fontColor($r('app.color.ink'))
        TextInput({ text: this.username, placeholder: this.tr('输入用户名', 'Enter username') })
          .type(InputType.USER_NAME).layoutWeight(1).height(52).fontSize(16)
          .backgroundColor(Color.Transparent).padding(0).fontColor($r('app.color.ink'))
          .accessibilityText(this.tr('用户名', 'Username')).enabled(this.idle && !this.busy)
          .enterKeyType(EnterKeyType.Next)
          .onSubmit(() => { this.getUIContext().getFocusController().requestFocus('vpn-account-password'); })
          .onChange((v: string) => { this.username = v; this.error = ''; })
      }.width('100%').padding({ left: 16, right: 16 })
      Divider().margin({ left: 16, right: 16 }).color($r('app.color.hairline'))
      Row({ space: 8 }) {
        Text(this.tr('密码', 'Password')).width(84).fontSize(16).fontColor($r('app.color.ink'))
        TextInput({ text: this.password, placeholder: this.item.user ? this.tr('重新输入密码', 'Re-enter password') :
          this.tr('输入密码', 'Enter password') }).id('vpn-account-password')
          .type(InputType.Password).layoutWeight(1).height(52).fontSize(16).showPasswordIcon(true)
          .backgroundColor(Color.Transparent).padding(0).fontColor($r('app.color.ink'))
          .accessibilityText(this.tr('密码', 'Password')).enabled(this.idle && !this.busy)
          .enterKeyType(EnterKeyType.Done)
          .onChange((v: string) => { this.password = v; this.error = ''; })
      }.width('100%').padding({ left: 16, right: 16 })
    }.width('100%').backgroundColor($r('app.color.surface')).borderRadius(22)
  }

  build() {
    Column() {
      this.header()
      Scroll() {
        Column({ space: 20 }) {
          Column({ space: 8 }) {
            Image(this.item.user ? $r('app.media.home_account') : $r('app.media.home_account_add'))
              .width(54).height(54).fillColor($r('app.color.accent')).accessibilityLevel('no')
            Text(this.item.name || this.tr('VPN 账号', 'VPN Account')).fontSize(22).fontWeight(FontWeight.Bold)
              .fontColor($r('app.color.ink')).textAlign(TextAlign.Center)
            Text(this.item.user ? this.tr('已保存账号', 'Account saved') : this.tr('未设置账号', 'No account saved'))
              .fontSize(14).fontColor($r('app.color.ink_secondary'))
          }.width('100%').padding({ top: 12, bottom: 4 })
          Column({ space: 10 }) {
            this.credentials()
            if (this.error) {
              Text(this.local(this.error)).fontSize(14).fontColor($r('app.color.danger')).padding({ left: 14, right: 14 })
            }
            Text(this.idle ? this.tr('凭据在本机加密保存，连接时由公司网关验证。',
              'Credentials are encrypted on this device. Your company gateway verifies them when you connect.') :
              this.tr('断开 VPN 后可修改或退出账号。', 'Disconnect the VPN to edit or sign out.'))
              .fontSize(14).fontColor($r('app.color.ink_secondary')).padding({ left: 14, right: 14 })
          }.width('100%').alignItems(HorizontalAlign.Start)
          if (this.item.user) {
            Button(this.tr('退出账号', 'Sign Out')).width('100%').height(50).borderRadius(18)
              .fontSize(16).fontColor($r('app.color.danger')).backgroundColor($r('app.color.surface'))
              .enabled(this.idle && !this.busy).onClick(() => this.confirmSignOut())
          }
        }.width('100%').constraintSize({ maxWidth: 520 }).padding({ left: 16, right: 16, top: 12, bottom: 28 })
      }.width('100%').layoutWeight(1).align(Alignment.Top)
    }.width('100%').height('100%')
  }
}
