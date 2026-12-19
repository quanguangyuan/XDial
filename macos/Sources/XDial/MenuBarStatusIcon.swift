import AppKit

/// 菜单栏状态图标「电话拨号盘 Rotary」：几何来自 `RotaryDial`（设计稿 16 网格），
/// 绘制时整体缩放到 `canvasSize`；用 drawingHandler 而不是预烘焙位图，使 1x / 2x
/// 菜单栏都按目标分辨率重画。
///
/// 更新圆点和线路告警使用非模板图，保留各自的颜色。调用方从 label 的
/// colorScheme 取得菜单栏实际明暗，不受 App 外观覆盖影响。
enum MenuBarStatusIcon {
    enum ConnectionState: Equatable {
        case disconnected
        case connecting
        case connected
        /// 仅本机 SOCKS5、不接管系统：已连接的实心盘右下咬口并加一枚端口点。
        /// 模板图只能靠形状与“已连接”区分。
        case connectedProxyOnly
    }

    /// 连接或安装错误优先于线路告警，告警优先于更新。
    /// 错误是一张独立字形（空心环 + 叹号），不与连接底图叠加。
    enum Badge: Equatable {
        case none
        case update
        case error
        case lineFailure(allFailed: Bool)

        static func resolve(hasError: Bool, updateAvailable: Bool, lineAlert: LineHealthAlert? = nil) -> Badge {
            if hasError { return .error }
            if let lineAlert { return .lineFailure(allFailed: lineAlert.allFailed) }
            if updateAvailable { return .update }
            return .none
        }
    }

    /// 只影响带颜色的非模板图。
    enum MenuBarTone: Equatable {
        case light
        case dark
    }

    /// 设计稿几何在 16 网格上；菜单栏按 20 × 20 pt 绘制（外环直径约 17 pt），
    /// 与相邻圆形状态符号的视觉大小接近。整体缩放只改这里，不改几何常量。
    static let designGrid = RotaryDial.grid
    static let canvasSize: CGFloat = 20

    /// 连接中：六个指孔按拨号顺序脉动，设计稿每孔 0.25 → 1 → 0.25 线性往复、
    /// 周期 0.9s、相邻孔相差 0.15s（1/6 周期）。菜单栏不需要 60fps，一个周期
    /// 切成 12 帧（75ms），每帧恰好推进半个孔位，读得出“逐个点亮”的方向。
    static let animationFramesPerCycle = 12
    static let animationFrameInterval: Duration = .milliseconds(75)
    static let pulseMinimumOpacity: CGFloat = 0.25

    static var fingerHoles: [NSPoint] { RotaryDial.fingerHoles }

    /// 第 `frame` 帧时第 `hole` 个指孔的透明度（0.25…1）。
    static func holeOpacity(hole: Int, frame: Int) -> CGFloat {
        let frames = animationFramesPerCycle
        let step = ((frame % frames) + frames) % frames
        // 每个孔比前一个晚 1/6 周期到达峰值。
        var phase = CGFloat(step) / CGFloat(frames)
            - CGFloat(hole) / CGFloat(RotaryDial.fingerHoles.count)
        phase -= phase.rounded(.down)
        let triangle = 1 - abs(2 * phase - 1)
        return pulseMinimumOpacity + (1 - pulseMinimumOpacity) * triangle
    }

    static func image(
        connection: ConnectionState,
        badge: Badge,
        menuBarTone: MenuBarTone,
        animationFrame: Int = 0
    ) -> NSImage {
        let isTemplate = badge == .none || badge == .error
        let ink: NSColor = isTemplate
            ? .black
            : (menuBarTone == .dark ? .white : .black)
        let dark = menuBarTone == .dark
        let accent = badge == .lineFailure(allFailed: false)
            ? XDialBrandPalette.color(dark ? XDialBrandPalette.warningDarkHex : XDialBrandPalette.warningLightHex)
            : XDialBrandPalette.color(dark ? XDialBrandPalette.dangerDarkHex : XDialBrandPalette.dangerLightHex)

        let image = NSImage(
            size: NSSize(width: canvasSize, height: canvasSize),
            flipped: true
        ) { rect in
            NSGraphicsContext.current?.shouldAntialias = true
            RotaryDial.withGrid(in: rect, flipped: true) {
                draw(
                    connection: connection,
                    badge: badge,
                    ink: ink,
                    accent: accent,
                    frame: animationFrame
                )
            }
            return true
        }
        image.isTemplate = isTemplate
        image.accessibilityDescription = XDialBuildIdentity.productTitle
        return image
    }

    /// Four monospaced characters per rate, including its decimal unit.
    static func compactRate(_ bytesPerSecond: Double?) -> String {
        guard let bytesPerSecond, bytesPerSecond.isFinite, bytesPerSecond >= 0 else { return "—" }
        if bytesPerSecond == 0 { return "0" }
        if bytesPerSecond < 1 { return "<1B" }
        var value = bytesPerSecond
        for unit in ["B", "K", "M", "G", "T"] {
            if value.rounded() < 1_000 {
                let tenths = (value * 10).rounded()
                if tenths < 100 {
                    return String(format: "%.1f", tenths / 10) + unit
                }
                return String(Int(value.rounded())) + unit
            }
            value /= 1_000
        }
        return value >= 1 ? "≥1P" : "1P"
    }

    static func imageWithTrafficRates(
        icon: NSImage,
        menuBarTone: MenuBarTone,
        download: Double?,
        upload: Double?
    ) -> NSImage {
        let height: CGFloat = 22
        let arrowX = icon.size.width + 3
        let ink: NSColor = icon.isTemplate || menuBarTone == .light ? .black : .white
        let attributes: [NSAttributedString.Key: Any] = [
            .font: NSFont.monospacedSystemFont(ofSize: 9, weight: .medium),
            .foregroundColor: ink,
        ]
        let valueX = arrowX + ("↓" as NSString).size(withAttributes: attributes).width + 2
        let valueWidth = ("999M" as NSString).size(withAttributes: attributes).width
        let size = NSSize(width: ceil(valueX + valueWidth), height: height)
        let image = NSImage(size: size, flipped: false) { _ in
            icon.draw(in: NSRect(
                x: 0, y: (height - icon.size.height) / 2,
                width: icon.size.width, height: icon.size.height
            ))
            for (arrow, value, y) in [("↓", compactRate(download), 11.0), ("↑", compactRate(upload), 0.0)] {
                (arrow as NSString).draw(at: NSPoint(x: arrowX, y: y), withAttributes: attributes)
                let text = value as NSString
                let x = size.width - text.size(withAttributes: attributes).width
                text.draw(at: NSPoint(x: x, y: y), withAttributes: attributes)
            }
            return true
        }
        image.isTemplate = icon.isTemplate
        return image
    }

    // MARK: - Drawing (16 网格，y 向下)

    /// 有更新：右上圆点。
    private static let updateDotCenter = NSPoint(x: 12.9, y: 3.1)
    private static let updateDotRadius: CGFloat = 2.6

    private static func draw(
        connection: ConnectionState,
        badge: Badge,
        ink: NSColor,
        accent: NSColor,
        frame: Int
    ) {
        switch badge {
        case .error:
            drawErrorGlyph(ink: ink)
            return
        case .lineFailure:
            drawErrorGlyph(ink: accent)
            return
        case .none, .update:
            break
        }

        switch connection {
        case .disconnected:
            // 整组（外环 + 指孔）作为一层降到 0.45；圆点在层外按全墨绘制。
            RotaryDial.withGroupOpacity(RotaryDial.idleOpacity) {
                RotaryDial.strokeRing(ink: ink)
                RotaryDial.fillHoles(ink: ink)
            }
        case .connecting:
            RotaryDial.strokeRing(ink: ink)
            RotaryDial.fillHoles(ink: ink) { holeOpacity(hole: $0, frame: frame) }
        case .connected:
            RotaryDial.fillDiscWithCutouts(ink: ink)
        case .connectedProxyOnly:
            drawProxyOnlyGlyph(ink: ink)
        }

        if badge == .update {
            accent.setFill()
            RotaryDial.circle(at: updateDotCenter, radius: updateDotRadius).fill()
        }
    }

    /// 端口点在右下，与右上的更新圆点分处两角，二者可以同时出现。
    private static let proxyOnlyPortCenter = NSPoint(x: 13.4, y: 13.4)
    private static let proxyOnlyPortRadius: CGFloat = 1.9
    private static let proxyOnlyPortGap: CGFloat = 1.2

    /// 已连接的实心盘，右下咬掉一口后放一枚实心端口点。
    private static func drawProxyOnlyGlyph(ink: NSColor) {
        RotaryDial.fillDiscWithCutouts(ink: ink)
        NSGraphicsContext.saveGraphicsState()
        NSGraphicsContext.current?.compositingOperation = .destinationOut
        NSColor.black.setFill()
        RotaryDial.circle(
            at: proxyOnlyPortCenter,
            radius: proxyOnlyPortRadius + proxyOnlyPortGap
        ).fill()
        NSGraphicsContext.restoreGraphicsState()
        ink.setFill()
        RotaryDial.circle(at: proxyOnlyPortCenter, radius: proxyOnlyPortRadius).fill()
    }

    /// 错误：空心环 + 叹号，独立字形。
    private static func drawErrorGlyph(ink: NSColor) {
        RotaryDial.strokeRing(ink: ink)
        ink.setStroke()
        ink.setFill()
        let bar = NSBezierPath()
        bar.lineWidth = 1.7
        bar.lineCapStyle = .round
        bar.move(to: NSPoint(x: 8, y: 4.6))
        bar.line(to: NSPoint(x: 8, y: 9.2))
        bar.stroke()
        RotaryDial.circle(at: NSPoint(x: 8, y: 11.3), radius: 1.05).fill()
    }
}
