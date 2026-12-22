# ocserv 移动端策略检查

用于判断 XDial 核心显式启用 Platform 请求头后，网关是否会改变存活检测间隔（DPD）或空闲断开时间。以下命令只读，无需修改配置、重载服务或断开在线用户。

**快速判断**　先定位正在运行的实例，再分别比较 `dpd` 与 `mobile-dpd`、`idle-timeout` 与 `mobile-idle-timeout`。没搜到 `mobile-*` 也可能有默认差异。最终以目标版本、对应用户的配置和新连接日志为准。

## 1. 确认版本和配置文件

在运行 ocserv 的 Linux 主机上执行。Docker 部署请直接看第 5 节。

```bash
ocserv --version
sudo systemctl show ocserv -p MainPID -p ExecStart
```

查看启动参数里的 `-c` 或 `--config`。如果服务名不同，将命令中的 `ocserv` 换成实际单元名。若启动的是包装脚本，继续核对脚本传给 ocserv 的路径。

## 2. 检查主配置与覆盖项

把 `CONF` 改成上一步确认的路径。以下命令在同一个 shell 中执行，输出行号、虚拟主机分段和未注释的相关设置。

```bash
CONF=/etc/ocserv/ocserv.conf
POLICY='^[[:space:]]*(dpd|mobile-dpd|idle-timeout|mobile-idle-timeout|keepalive)[[:space:]]*='
SCOPE='^[[:space:]]*(\[|((config-per-user|config-per-group|default-user-config|default-group-config)[[:space:]]*=))'
sudo grep -nE -e "$POLICY" -e "$SCOPE" "$CONF"
```

如果有多个虚拟主机，按客户端连接的域名找到对应配置段。若启用了用户或组配置，检查实际账号、所属组及默认文件。以下为示例路径，只保留已启用的项，并替换为主配置中指定的路径。

```bash
sudo grep -rnE -e "$POLICY" /etc/ocserv/config-per-user/ /etc/ocserv/config-per-group/
sudo grep -nHE -e "$POLICY" /etc/ocserv/defaults/user.conf /etc/ocserv/defaults/group.conf
```

也可在默认配置目录内快速查漏。结果可能包含备份和未加载的文件，目录外的配置需要单独检查。

```bash
sudo grep -rnE -e "$POLICY" -e "$SCOPE" /etc/ocserv/
```

`grep` 没有匹配行时退出码为 1。若提示权限不足或文件不存在，先核对路径和访问权限。磁盘文件可能在服务启动后改过，单看文件不能确认当前进程加载的值。

## 3. 判断是否有差异

单位均为秒。下表数字仅作示例。

| 用途 | 普通连接 | 移动连接 | 示例解读 |
|---|---|---|---|
| 存活检测 | `dpd = 90` | `mobile-dpd = 1800` | 90 秒与 30 分钟 |
| 空闲断开 | `idle-timeout = 1200` | `mobile-idle-timeout = 2400` | 20 分钟与 40 分钟 |

- **两组值都相同**时，这两项没有差异。其他认证、路由或自定义脚本仍可能按平台处理。
- **只配置了普通参数**时，按所查上游主线，普通 DPD 默认 90 秒，移动 DPD 默认 1800 秒。显式设置 `mobile-dpd = 0` 时回退到普通 DPD。
- **未配置移动空闲超时**时，主线继承普通空闲超时。`idle-timeout = 0` 表示普通连接不因空闲断开，`mobile-idle-timeout = 0` 对移动连接含义相同。
- `keepalive` 是独立的保活参数，不能用它判断是否启用了移动策略。

不同发行版和版本可能有不同默认值。核对[官方配置手册](https://ocserv.openconnect-vpn.net/ocserv.8.html)、[默认常量](https://gitlab.com/openconnect/ocserv/-/blob/master/src/vpn.h)和[配置回退逻辑](https://gitlab.com/openconnect/ocserv/-/blob/master/src/config.c)时，应尽量选择与部署版本一致的源码标签。

## 4. 核对在线连接与日志

```bash
sudo occtl show users
sudo occtl show user '替换为用户名'
sudo occtl show id 12345
```

将 `12345` 换成列表中的连接 ID。同一账号有多个设备时优先按 ID 查询。记录连接时间、User-Agent、用户组和可见的 DPD 字段。重连后 ID 可能变化。各版本输出不同，管理端展示的 DPD 不能单独证明实际下发值。详见 [occtl 手册](https://ocserv.openconnect-vpn.net/occtl.8.html)。

```bash
sudo journalctl -u ocserv --since '24 hours ago' --no-pager |
  grep -Ei 'Platform:|Device-type:|User-agent:|suggesting DPD'
```

按时间和同一 worker 的进程 ID 对照，避免把不同设备的日志拼在一起。以下为示例。

```text
Platform: 'apple-ios' (mobile)
Device-type: 'iPhone'
suggesting DPD of 1800 secs
```

`(mobile)` 表示该请求被识别为移动端。`suggesting DPD` 是网关建议的间隔，客户端还可能设置上限。该日志不能证明空闲超时值。若没有匹配项，检查日志级别、日志去向和时间范围，暂记为「未验证」。无需为本次检查开启可能记录敏感内容的详细日志。

## 5. Docker 部署

先找到容器名称，核对启动参数和挂载路径。下面的 `ocserv` 和配置文件路径均需按实际环境替换。启动参数可能含敏感信息，只在本机查看。

```bash
sudo docker ps --format 'table {{.Names}}\t{{.Image}}'
C=ocserv
sudo docker inspect --format '{{.Path}} {{json .Args}}' "$C"
sudo docker inspect --format '{{range .Mounts}}{{println .Source "->" .Destination}}{{end}}' "$C"
sudo docker exec "$C" ocserv --version
```

使用容器内路径检查配置。如果容器缺少 grep，可在宿主机对挂载源文件执行第 2 节命令。配置覆盖目录也应按容器实际路径核对。

```bash
CONF=/etc/ocserv/ocserv.conf
sudo docker exec "$C" grep -nE '^[[:space:]]*(\[|(dpd|mobile-dpd|idle-timeout|mobile-idle-timeout|keepalive|config-per-user|config-per-group|default-user-config|default-group-config)[[:space:]]*=)' "$CONF"
sudo docker exec "$C" occtl show users
sudo docker logs --since 24h "$C" 2>&1 |
  grep -Ei 'Platform:|Device-type:|User-agent:|suggesting DPD'
```

`docker logs` 只能看到容器日志驱动收集的输出。若 ocserv 写入 syslog 或独立日志文件，需查询对应日志源。

## 6. 可选验证与记录

XDial 默认省略 `X-AnyConnect-Identifier-Platform`。UA 和 DeviceType 仍可显示系统与设备类别，仅凭它们无法判断是否触发了移动策略。所查 ocserv 主线将 `apple-ios` 和 `android` 前缀识别为移动端，包含 iPad 和 Android TV。`apple-tvos` 与 `openharmony` 不匹配这两个前缀。参见[请求头判断](https://gitlab.com/openconnect/ocserv/-/blob/master/src/worker-http.c)和[隧道参数下发](https://gitlab.com/openconnect/ocserv/-/blob/master/src/worker-vpn.c)。

图形客户端不提供开关。如需对照，在专用测试设备上使用同一账号、同一网关，分别在 CLI 未设置和设置 `XDIAL_ANYCONNECT_PLATFORM_HEADER=1` 时启动新的连接进程。记录各自的连接 ID 与时间，重复第 4 节。仅检查现有服务器配置可跳过此步骤。测试后恢复原设置。

| 检查项 | 记录 |
|---|---|
| ocserv 版本、部署方式、目标虚拟主机 | |
| 用户或组是否有覆盖配置 | |
| 普通 / 移动 DPD（秒） | |
| 普通 / 移动空闲超时（秒） | |
| 关闭 / 开启时的移动端识别与下发 DPD | |
| 结论 | 有差异 / 两项相同 / 证据不足 |

对外分享前请脱敏用户名、内部域名、IP 和路径。只摘录相关参数与日志行，不要发送完整配置、认证信息、Cookie 或令牌。

<a id="gateway-compatibility"></a>

## 7. AnyConnect 网关兼容性与 UA 验证

| 网关 | 验证结果 | 范围 |
|---|---|---|
| ocserv 1.1.3、1.3.0 | 精简 UA 已通过 | 隔离环境各 24 次，覆盖认证、建隧道、标识字段及 DPD |
| ocserv 1.1.3 生产网关 | UA 和 DeviceType 已验证 | Android 真机拨号、出口就绪、UDP DNS 和 HTTPS 检查均通过，网关日志中的两个字段与预期一致 |
| Cisco ASA / ASAv | 尚未实测 | 未确认 XDial 的认证、隧道建立及访问策略匹配情况 |

后续验证项包括 macOS、iOS、iPadOS、tvOS 真机使用精简 UA 拨号，以及在 Cisco ASA / ASAv
上核对认证和隧道建立。完成后按客户端和网关版本分别记录结果。

### Android 真机与生产网关日志对照

同一台 Android 手机使用相同的 Debug 版本号，分别在精简 UA 前后拨号。生产网关登录日志的
查询结果如下，仅列出本次核对的两个字段。

| 测试构建 | `user_agent` | `device_type` |
|---|---|---|
| 精简前 | `AnyConnect Android_arm64 4.10.07062 XDial/0.1.0-dev (Android)` | `Phone` |
| 精简后 | `AnyConnect XDial/0.1.0-dev (Android)` | `Phone` |

精简后，网关完整记录了应用版本和运行系统，设备类别保持不变。客户端使用默认配置，未启用
Platform。生产日志查询结果未展示 Platform 或下发的 DPD，无法据此确认这两项的服务端取值。

### 隔离环境请求头示例

隔离环境的连接脚本在 Platform 关闭时收到了以下 Android 手机标识。

```http
User-Agent: AnyConnect XDial/1.2.3 (Android)
X-AnyConnect-Identifier-DeviceType: Phone
```

精简格式保留 `AnyConnect` 前缀、XDial 产品标识和已识别的运行系统。版本号非法或导致总长超过
63 字节时，UA 降级为 `AnyConnect XDial (Android)`。兼容版本 `4.10.07062` 仍用于认证 XML。

### UA 格式的依据

- [RFC 9110 §10.1.5](https://www.rfc-editor.org/rfc/rfc9110.html#section-10.1.5)
  定义 HTTP 产品标识、可选版本和注释的语法，没有规定 VPN 专用字段顺序或 63 字节上限。
- [OpenConnect 协议草案](https://datatracker.ietf.org/doc/html/draft-mavrogiannopoulos-openconnect-04)
  将 UA 描述为客户端软件标识。该[个人草案已过期](https://datatracker.ietf.org/doc/draft-mavrogiannopoulos-openconnect/)，未成为 RFC。
- ocserv 1.1.3 的[缓冲区定义](https://gitlab.com/openconnect/ocserv/-/blob/1.1.3/src/vpn.h#L425)
  和[请求头处理](https://gitlab.com/openconnect/ocserv/-/blob/1.1.3/src/worker-http.c#L387)
  决定了 UA 最多保存 63 字节。内置客户端分类检查 `AnyConnect` 前缀，移动端策略另看 Platform。
- [Cisco ASA 日志说明 722055、722056](https://www.cisco.com/c/en/us/td/docs/security/asa/syslog/asa-syslog.pdf#page=501)
  描述了 UA 通常包含的版本和系统信息。未查到 Cisco 要求第三方客户端固定使用
  `Android_arm64 4.10.07062` 的公开规范。ASA 兼容性需在目标版本和策略下另行实测。

### ocserv 隔离环境测试

在隔离的 ocserv 1.1.3 和 1.3.0 上，以本地测试账号、TLS 和 CSTP 验证 XDial 的 Go 核心及打补丁后的 sslcon。
测试时指定各端的构建目标与运行身份，使用无 TUN 模式，不接管宿主流量。检查认证、CONNECT、
隧道地址、连接脚本中的 `USER_AGENT`、`DEVICE_TYPE`、`DEVICE_PLATFORM` 和 worker 的
`suggesting DPD` 日志。测试配置为 `dpd = 60`、`mobile-dpd = 1800`，普通和移动空闲超时均设为
1800 秒。以下数值仅代表该测试环境。

| 身份样本 | Platform 开启时的值 | 关闭 / 开启时下发的 DPD（秒） |
|---|---|---|
| macOS arm64、amd64 | mac-intel | 60 / 60 |
| iPhone、iPad | apple-ios | 60 / 1800 |
| Apple TV | apple-tvos | 60 / 60 |
| Android 手机、平板、电视 | android | 60 / 1800 |
| OpenHarmony 手机、平板、电脑 | openharmony | 60 / 60 |
| Linux amd64 | linux-64 | 60 / 60 |

每个版本均对 12 种身份测试关闭和开启两种状态，各 24 次，合计 48 次均成功，两个版本结果一致。关闭时脚本的 Platform 值为空，设备类别和 UA
均可读取。开启时脚本收到表中原值。自定义值可传递，不代表 ocserv 内置了相应平台的专属策略。
这 48 次隔离测试不包含上面的生产真机拨号，也未覆盖 SSO、DTLS 或长时间空闲断开。

**1.1.3 环境说明**　主进程和 worker 均来自 Debian arm64 的 `ocserv 1.1.3-1`。
在 Debian 13 测试容器中，首次连接时 worker 报 futex 错误并退出。仅在该临时容器内将
`isolate-workers` 设为 false 后完成上述测试。该结果验证协议字段，不覆盖生产环境的
worker 隔离配置，不建议据此调整生产安全设置。

**兼容性注意事项**　两个版本对两个标识请求头的名称大小写敏感。Go 的 `Header.Set` 会把
`AnyConnect` 和 `DeviceType` 改写成 `Anyconnect` 和 `Devicetype`。测试中隧道仍能建立，
但连接脚本两项均为空，iPad 开启 Platform 后仍下发 60 秒。按 ocserv 的
[请求头名称表](https://gitlab.com/openconnect/ocserv/-/blob/1.1.3/src/http-heads.gperf)
原样写出后，两项均恢复，iPad 下发 1800 秒。回归测试须检查序列化后的 HTTP/1 请求头，
仅用 `Header.Get` 无法检出大小写变化。

XDial 自身的 DPD 上限保留桌面与 tvOS 5 秒、iOS 与 Android 30 秒。上述两种网关建议值均大于
客户端上限，切换开关不会放宽该上限。上限不代表固定发包周期。
