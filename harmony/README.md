# HarmonyOS 核心构建

用 OHOS Clang 和 Go 的 `android/arm64` 目标构建共享核心的动态库，验证工具链隔离。本目录暂只包含构建检查，原生桥接、VPN 扩展和 HAP 按[交付路线](../docs/plans/harmony-roadmap.md)后续接入。

## 环境

macOS arm64，安装以下工具，可用 `OHOS_SDK` 和 `ANDROID_NDK_HOME` 指定路径。

| 工具 | 版本 | 用途 |
|---|---|---|
| Go | [go.mod](../go.mod) 指定的版本 | 依赖准备、鸿蒙动态库和 Android 对照 |
| OpenHarmony SDK（DevEco Studio） | 26.0.1 | OHOS Clang、`hdc` |
| Android NDK | 27.1.12297006 | 提供 `jni.h` 和 Android 对照编译器 |

脚本通过 `GOTOOLCHAIN` 使用 `go.mod` 指定的版本。无法取得该版本或 SDK 版本不符时，脚本在编译前失败。

## 构建与检查

- `bash harmony/scripts/build-core.sh`：经 `prepare-patched-go-mod.sh --harmony` 在 `build/harmony/compat.XXXXXX` 临时工作区应用[鸿蒙依赖补丁](../patches/harmony/)，生成 `build/harmony/libcheck.so`。根模块依赖和其他平台的构建参数不变。
- `bash harmony/scripts/check-compat.sh <hdc 目标>`：在 arm64 模拟器上验证，不需要真机。依次执行以下步骤。
  1. 运行宿主上的 config、mobile、libbox 筛选测试。
  2. 按 `scripts/build-android-core.sh` 的 API 级别和构建标签，构建 Android arm64 的 libbox 测试程序作为对照。
  3. 构建鸿蒙动态库，推送到目标设备。加载器在 4 个原生线程中各执行 20 次实例创建、状态检查和停止，输出 `XDIAL_CHECK_OK`。
  4. 再次构建 Android 对照程序，要求与第 2 步逐字节一致。

测试入口 `harmony/tests/` 不进入产品包。检查不覆盖 Android 运行行为、VPN 会话和真机网络，结果见[验证摘要](../docs/verification/harmony-checkpoint.md)。
