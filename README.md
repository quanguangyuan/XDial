# XDial

> [!NOTE]
> **使用与协作说明**：本仓库是心动公司完全内部使用的工具，仅限公司内部研发与使用，不对外提供支持，也不接受外部功能 PR。如果你有定制或二次开发需求，欢迎按 [MIT 协议](LICENSE) 自行 fork 出去修改和维护。
>
> **Notice**: This repository is maintained strictly for internal use at XD. We do not provide external support or accept external feature PRs. You are welcome to fork this repository under the [MIT License](LICENSE) for your own modifications.

macOS 菜单栏网络分流工具。场景将规则绑定到线路，统一决定 DNS 与连接出口；支持 Direct、
AnyConnect、Tailscale 及 sing-box 代理协议。iOS / tvOS 共用 Go 核心。

macOS 使用 Transparent Proxy 接入 TCP、UDP 和 DNS，叠加在系统现有网络之上。
ICMP 不在其接管范围内，`ping` 不经过 XDial 的规则裁决。

## AnyConnect 网关兼容性

XDial 已使用精简 User-Agent（如 `AnyConnect XDial/1.2.3 (Android)`）在
**ocserv 1.1.3 和 1.3.0** 上验证账号认证和隧道建立。Android 真机拨入 ocserv 1.1.3
生产网关后，已核对网关日志，确认 UA 完整、DeviceType 为 `Phone`。
**Cisco ASA / ASAv 尚未实测**，暂不承诺兼容。
具体 UA 格式、测试条件和限制见[网关验证记录](docs/verification/ocserv-mobile-policy.md#gateway-compatibility)。

### 平台请求头

图形客户端默认省略 `X-AnyConnect-Identifier-Platform`，不提供用户设置项，也不读取旧版开关偏好。
设备类别通过 DeviceType 发送，UA 附带已识别的运行系统名称。只有网关需要按平台下发策略时，集成方才需要在
拨号前显式调用 `SetAnyConnectPlatformHeader(true)`。Linux 和 macOS 命令行可在启动连接进程时
设置 `XDIAL_ANYCONNECT_PLATFORM_HEADER=1`，未设置或其他值均为关闭。

开启后，ocserv 可能对 iPhone、iPad 和 Android 设备改用移动端心跳和空闲超时策略。
关闭只省略该请求头，Android 与 OpenHarmony 仍可通过 UA 区分。
网关管理员可按 [ocserv 移动端策略检查](docs/verification/ocserv-mobile-policy.md) 核对配置与实际下发的参数。

## 项目

- [架构与边界](ARCHITECTURE.md)
- [产品设计](DESIGN.md)
- [构建、签名与安装](docs/agent/development-builds.md)
- [诊断接口](docs/agent/debug-server.md)
- [更新与发布](docs/agent/updates.md)

## 构建

macOS 构建需要 Xcode、XcodeGen、Go，以及 System Extension 签名环境。版本和依赖以
[go.mod](go.mod)、[Makefile](Makefile) 和 [macOS 工程](macos/project.yml) 为准。

| 入口 | 结果 |
|---|---|
| `make app` | 构建本地 Debug 候选，不安装或启动 |
| `make restart` | 构建、退出旧 Debug、安装并启动新 Debug，影响当前连接 |
| `make test` | Go 与补丁测试 |
| `make test-macos-transaction` | macOS 事务与构建身份测试 |
| `make release` | 正式签名、公证和归档；参数及发布关系见更新文档 |

## License

[MIT](LICENSE)
