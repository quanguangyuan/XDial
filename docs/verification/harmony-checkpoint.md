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

## 原生桥接与系统 VPN

**范围**　共享核心不变，所用接口均在[接口契约](../../core/libbox/harmony_contract_test.go)内。双出口编译测试按主仓库编译器核对：直连 DNS 由 `xdial-underlay` 传输以 `use_captured_dns` 转发到宿主传入的受保护 UDP 服务器。

**验证环境**　同[构建工具链](#构建工具链)，另用 DevEco Studio 自带的 hvigor 和 Node，本机调试签名。

- `check-host.sh`：适配层与验收探针的单元测试通过，覆盖 TUN 参数取自编译结果、系统 DNS 只保留地址项、借用描述符不被消耗、验收 Profile 校验、双出口编译，以及句柄占用与释放后的判定；竞态检测下同样通过。Node 加载桥接模块，参数错误同步抛出、核心错误经 Promise 拒绝，输出 `NODE_ABI_OK 80` 和 `VPN_ABI_OK`。
- `build-hap.sh` 的 `app`、`device`、`egress` 三种包均构建成功，通过包名、桥接依赖、导出符号和追踪入口检查。`check-compat.sh` 全部通过，鸿蒙构建前后 Android arm64 libbox 测试程序逐字节一致。
- 模拟器安装 `device` 包：启动时 80 次创建、错误返回和释放通过。「验证 Direct」经系统 DNS（UDP）解析后，TCP/HTTPS 返回 200。异步准备返回地址 `198.18.0.1/15`、`fd00::1/126`，路由 `0.0.0.0/0`、`::/0`，DNS `198.18.0.2`，MTU 4064，均与编译结果一致；重复准备被拒绝，准备途中释放句柄以「已释放」拒绝。Direct 的 TLS 使用 Go 默认找到的系统根证书，不指定证书目录。
- 模拟器上报的系统 DNS 为 `10.0.2.3, *`。共享核心遇到非地址项会整份拒绝，适配层只把地址项交给核心，上面的准备结果即在该列表下取得。
- 模拟器缺少系统 VPN 授权组件 `com.huawei.hmos.vpndialog`，`startVpnExtensionAbility` 不弹授权，未创建隧道。以下各项在真机完成。

**真机**　ALN-AL00，系统 7.0.0.130，API 26，Wi-Fi（`wlan0`，DNS 一个）。2026-12-21 用本节的 Debug 包验收，各项使用同一份源码，故障注入副本除外。

- **桥接验收包**：80 次创建、错误返回和释放通过。「验证 Direct」经系统 DNS（UDP）解析后 TCP/HTTPS 返回 200，未指定证书目录，使用 Go 默认找到的系统根证书。异步准备返回的地址、路由、DNS 和 MTU（4064）与编译结果一致，重复准备被拒绝。连续 3 次运行中，释放都发生在工作线程开始前，按「句柄无效」拒绝。真机 DNS 列表只有 IP，没有 `*`。
- **授权**：卸载重装以清除既有授权。取消授权后没有 `vpn-tun`，也没有扩展进程，页面提示未获授权。允许授权但设备上没有配置时，扩展记录读取失败并销毁，未建隧道。
- **系统 VPN**：`vpn-tun` 地址 `198.18.0.1/15`、IPv6 `fd00::1/126`，系统接受 MTU 4064。系统浏览器打开新网址，隧道接收约 8.7 MB。断开后 `vpn-tun` 与扩展进程消失，日志记录核心流量，另一新网址直连可用。再重复连接和断开两轮，结果相同。
- **绑定故障注入**：独立副本把 `netId` 加 1000，扩展报 `underlay bind failed (101)` 后销毁，未建隧道。随后覆盖安装原包。
- **双出口**：Mac 与手机同一 Wi-Fi，测试服务只放行测试目的地。浏览器访问 `http://<Mac>:18086/probe`，接收端 TCP 和 STUN 对端均为手机；访问 `http://192.0.2.6:18086/probe`，中继记录解密后的 TCP 与 UDP 目标 `192.0.2.6:18086`，接收端对端为 Mac。页面两条 UDP 探测均成功。
- **DNS 分流**：`egress` 包中，`xdial-trace-*.example.org` 经 `xdial-underlay`（系统 DNS）应答，`example.net` 经 HTTPS 应答，中继出现 `1.1.1.1:443`。把 Shadowsocks 端口改为未监听端口后，`example.net` 仅尝试 HTTPS 且全部失败（返回码 -1），未改走 UDP；`example.org` 仍正常应答。

未覆盖：蜂窝网络、切网和后台存活，随「会话、恢复与场景切换」验收。

## 鸿蒙分支真机结果

以下结果来自[鸿蒙分支截至 2026-12-16 的多轮验收记录](https://github.com/Jchen-oss/XDial/blob/2a8a3047e168b62d65c51ab7e8f2dd07a100eedf/docs/verification/harmony-checkpoint.md)。设备为 ALN-AL00（系统 7.0.0.111，API 26）。各项使用了不同的签名包，不能据此判定单一发布候选包已通过全量回归。系统 VPN 与双出口已由[原生桥接与系统 VPN](#原生桥接与系统-vpn)在主仓库源码上验收，下表只列其余能力。

| 能力 | 观察结果 |
|---|---|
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
