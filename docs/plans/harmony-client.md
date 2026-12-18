# HarmonyOS 原生接入方案

延续 [RFC #154](https://github.com/xindong/XDial/issues/154)，建议用 ArkUI 构建原生界面，
由 VPN 扩展持有系统隧道和活动会话，复用 XDial 的 Go 核心与 sing-box。
首版面向 arm64 手机，支持本地 Profile、手动切换场景及 Direct / Shadowsocks 分流。

本次只提交文档。请重点评审系统隧道的归属、鸿蒙构建隔离方式和共享核心修复范围。

## 连接架构

虚线表示控制与状态交互，实线表示流量路径。

```mermaid
flowchart TB
    UI["ArkUI 主应用"] -.->|用户操作| VPN["VPN 扩展"]
    VPN -.->|会话快照| UI
    VPN -.->|Node-API / C ABI| Go["Go 适配层与共享核心"]
    Go -.->|编译配置、管理引擎| Box["sing-box"]
    VPN -.->|创建与销毁| TUN["系统 TUN"]
    Apps["其他应用"] <--> TUN <--> Box
    Box <--> Line["Direct / Shadowsocks"]
```

主应用负责导入配置、用 HUKS 保护凭据和展示状态。扩展负责系统 VPN、出站套接字绑定和网络事件。
Go 核心根据活动 Scenario 编译配置并协调恢复。sing-box 决定 DNS、路由和转发，已知目标先选 Line，再经该线路解析和连接。

| 事件 | 处理方式 |
|---|---|
| 切换网络 | 扩展保留系统 TUN，引擎使用描述符副本。根据新网络事实重启引擎，旧 TCP 流可能中断。 |
| 切换场景 | 旧引擎继续转发，候选就绪后再切换。准备失败保留原场景，提交后保存失败则独立重试。 |
| 主应用重开 | 查询扩展快照。扩展已退出时按用户意图恢复，主动断开后取消待执行的重试。 |

## 构建隔离

使用 OHOS Clang 和 Go 的 `android/arm64` 目标，通过 `harmony` 标签、独立工作区和输出目录隔离构建。
原型未修改 Go Runtime、根模块依赖或其他平台的构建参数。

真机允许使用系统 TUN，但读取接口名和探测设备类型可能返回权限错误。
适配层处理接口名读取限制，临时工作区内的 sing-tun 和 gVisor 补丁仅对明确标记的系统 TUN 处理探测权限错误。
普通套接字和未知设备保留原检查。依赖提供等价能力后移除补丁。

## 对现有平台的影响

RFC 发布后，原型发现两处共享问题。建议将修复与鸿蒙专属代码分开评审。

- **场景切换**　完整比较 TUN 参数，避免遗漏 MTU。Android 接口不变，但不兼容的候选会被拒绝。
- **停止连接**　先取消未完成的 TCP 握手等待，再关闭连接，避免停止时卡住。Android 共用此路径。

Apple 各端当前未启用该稳定 TUN 入口。Linux 和 Windows 原生流复用关闭逻辑，取消函数为空操作。
以上为代码路径分析，回归进度见[验证摘要](../verification/harmony-checkpoint.md)。后续提交见[交付路线](harmony-roadmap.md)。
