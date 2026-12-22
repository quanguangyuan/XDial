import Foundation
@preconcurrency import Libbox

enum VPNClientIdentity {
    static func configure() {
        let app = Bundle.main.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String ?? ""
        let os = ProcessInfo.processInfo.operatingSystemVersion
        let version = "\(os.majorVersion).\(os.minorVersion).\(os.patchVersion)"
        #if os(macOS)
        LibboxSetClientIdentity(app, "macOS", version, "desktop")
        #elseif os(tvOS)
        LibboxSetClientIdentity(app, "tvOS", version, "tv")
        #elseif os(iOS)
        // Tunnel workers cannot access main-actor UIDevice. Only the family
        // leaves this function, never the model number.
        var info = utsname()
        uname(&info)
        let machine = withUnsafeBytes(of: &info.machine) {
            String(decoding: $0.prefix { $0 != 0 }, as: UTF8.self)
        }
        let model = ProcessInfo.processInfo.environment["SIMULATOR_MODEL_IDENTIFIER"] ?? machine
        let pad = model.hasPrefix("iPad")
        LibboxSetClientIdentity(app, pad ? "iPadOS" : "iOS", version, pad ? "tablet" : "phone")
        #endif
    }
}
