# HarmonyOS 验证摘要

## 共享核心检查

**验证环境**　主仓库基线 `e72c15d`，macOS arm64，Go 1.26.5。运行 `make test-harmony-core`，接口契约编译、7 个模拟描述符探测用例、15 项 libbox 测试和 Android arm64 交叉编译均通过。

15 项 libbox 测试包含 [#171](https://github.com/xindong/XDial/pull/171) 的 4 项回归。候选 MTU 与已建立入口不一致时，核心拒绝候选并保留原连接。TCP 握手未完成时，直接停止、切换后停止和退役旧连接均在测试时限内完成。

**与鸿蒙宿主的差异**　对照 [`cindy/HarmonyOS@2a8a304` 的切换代码](https://github.com/Jchen-oss/XDial/blob/2a8a3047e168b62d65c51ab7e8f2dd07a100eedf/harmony/native/scenario_android.go)，主仓库的 `AndroidPreparedSwitchReady` 要求传入毫秒超时值，分支调用只传入 Profile。分支使用的 `PrepareHarmonySwitch` 在该主仓库基线中不存在。接口契约按主仓库签名检查。该版本的宿主源码无法直接与这份核心一起编译。

## 构建工具链

**验证环境**　主仓库基线 `b02b664`，macOS arm64，Go 1.26.5，OpenHarmony SDK 26.0.1，Android NDK 27.1.12297006，HarmonyOS 模拟器 7.0.0.130（API 26，aarch64）。按[构建说明](../../harmony/README.md)执行 `bash harmony/scripts/check-compat.sh 127.0.0.1:5555`，在普通路径和含空格的检出路径下均全部通过。

- `build-core.sh` 在临时工作区应用鸿蒙依赖补丁，生成 AArch64 ELF 动态库，只依赖 `libc.so`。无法取得 Go 1.26.5 或传入 SDK 25.0.0 时，脚本均在编译前失败。
- 宿主上的 config、mobile、libbox 筛选测试通过。
- 模拟器动态加载后，4 个原生线程各执行 20 次实例创建、状态检查和停止，返回 `XDIAL_CHECK_OK`。设备上的临时目录已删除。
- Android 对照沿用 `scripts/build-android-core.sh` 的 API 26 和构建标签。鸿蒙构建前后，测试程序逐字节一致，SHA-256 为 `83eff660b94c29a69701c3a596df4da5907820b62e8016f369b30e744e21c4c5`。

检查不覆盖真机、系统 VPN 和联网，这些随原生桥接接入时验收。

## 鸿蒙分支真机结果

以下结果来自[鸿蒙分支截至 2026-12-16 的多轮验收记录](https://github.com/Jchen-oss/XDial/blob/2a8a3047e168b62d65c51ab7e8f2dd07a100eedf/docs/verification/harmony-checkpoint.md)。设备为 ALN-AL00（系统 7.0.0.111，API 26）。各项使用了不同的签名包，不能据此判定单一发布候选包已通过全量回归。

| 能力 | 观察结果 |
|---|---|
| 系统 VPN | 取消授权未创建隧道。重新授权后浏览器可访问网络，主动断开后扩展与隧道均消失。 |
| 分流 | 接收端和中继记录显示，Direct 与 Shadowsocks 两条线路均通过了 TCP 和 UDP 测试。独立追踪包中，代理端口不可用时，受测域名的 HTTPS DNS 交换失败，未观察到 UDP 回退。 |
| 恢复 | 同一扩展存活时，Wi-Fi 与蜂窝互切、完全断网再联网后，Direct 均恢复访问。故障注入包在退避期主动断开，超过重试期限后未出现新会话或 TUN。 |
| 配置 | 加密读写成功，篡改密文被拒绝，非法导入未覆盖旧配置。 |
| 场景 | 验收包连续注入 11 次保存失败，引擎只提交一次，期间仍能切网。另一次复测解除故障后保存成功，重连恢复所选场景。 |

## 验证边界

- **后台存活**　主应用冻结时扩展仍可转发。模拟扩展退出后，主应用回到前台可重建连接。
  一次约一小时待机中有短暂亮屏，最长连续熄屏约 35 分钟。另一次锁屏后扩展退出，原因未明。
- **首页**　真机已核对单场景与速率刷新。多场景卡片、断开重连和重开应用后的选择仍需对照实际出口。
- **跨端兼容**　[构建工具链](#构建工具链)检查只比较 Android arm64 测试程序，证明鸿蒙构建不改变该产物。
  其他平台的产物和 Android 真机的运行行为不在检查范围内。

参见[共享核心检查](../plans/harmony-client.md#共享核心检查)和[交付路线](../plans/harmony-roadmap.md)。
