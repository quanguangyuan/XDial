import XCTest
@testable import XDial

/// Dash 在 #142 的 P1：只开着系统设置连接时，断开后改了场景 B 的 AnyConnect 密码，场景 A 缺规则缓存。
/// 即使 B 自己的条目被凭据规则拦下，A 的准备配置（preparation_profile）若带着整份 Profile，
/// B 的新密码仍会随 A 写进共享钥匙串。这里用两条独立 AnyConnect 线路的真实 Profile 结构和虚构、
/// 唯一的凭据，走生产路径生成启动包和目录，再解码最终要写入的数据逐字检查。
@MainActor
final class ColdStartPreparationProfileTests: XCTestCase {
    // 虚构、唯一的凭据，只为在序列化结果里逐字搜索。
    private static let aServer = "a-gateway.fixture.invalid"
    private static let aPassword = "fixture-A-pass-7Q2x"
    private static let bServer = "b-gateway.fixture.invalid"
    private static let bUsername = "fixture-b-user-Lm4"
    private static let bOldPassword = "fixture-B-old-3Kd9"
    private static let bNewPassword = "fixture-B-new-Zx81"

    private var basePath: String!

    override func setUpWithError() throws {
        try super.setUpWithError()
        let directory = FileManager.default.temporaryDirectory
            .appendingPathComponent("cold-start-preparation-" + UUID().uuidString, isDirectory: true)
        try FileManager.default.createDirectory(at: directory, withIntermediateDirectories: true)
        basePath = directory.path
    }

    override func tearDownWithError() throws {
        if let basePath { try? FileManager.default.removeItem(atPath: basePath) }
        basePath = nil
        try super.tearDownWithError()
    }

    private func makeApp() -> AppState {
        let context = AppPersistenceContext.testing(identifier: "unit-" + UUID().uuidString)
        XCTAssertTrue(context.clearForTesting())
        addTeardownBlock { XCTAssertTrue(context.clearForTesting()) }
        context.defaults.set(AppState.dataUseNoticeVersion, forKey: context.dataUseNoticeKey)
        return AppState(engine: GoEngine(), persistence: context)
    }

    /// 场景 A、B 各走一条独立的 AnyConnect 线路；A 绑定一条还没缓存的远程规则（经 A 的线路下载），
    /// 另有只用直连的 home 场景。bPassword 是 B 当前（断开后改过）的密码。
    private func makeProfile(bPassword: String) -> Profile {
        var profile = Profile.bootstrap()
        profile.lines.append(Line(
            id: "line-a", name: "A AnyConnect", type: "vpn",
            vpnServer: Self.aServer, vpnUsername: "fixture-a-user", vpnPassword: Self.aPassword
        ))
        profile.lines.append(Line(
            id: "line-b", name: "B AnyConnect", type: "vpn",
            vpnServer: Self.bServer, vpnUsername: Self.bUsername, vpnPassword: bPassword
        ))
        profile.ruleSets.append(RuleSet(
            id: "a-remote", name: "A remote", type: "url",
            url: "https://rules.fixture.invalid/a.srs", format: "srs", fetchLineID: "line-a"
        ))
        profile.scenarios = [
            Scenario(id: "scenario-a", name: "A",
                     bindings: [RuleBinding(ruleSetID: "a-remote", lineID: "line-a")], defaultLineID: "line-a"),
            Scenario(id: "scenario-b", name: "B", defaultLineID: "line-b"),
            Scenario(id: "home", name: "Home", defaultLineID: "direct"),
        ]
        profile.activeScenarioID = "scenario-a"
        profile.ensureConnectivityTestConfiguration()
        return profile
    }

    /// 走生产路径：AppState 生成目录输入，TunnelManager 生成启动包（只用缓存，缺的留给冷启动补）。
    private func envelope(_ scenarioID: String, in profile: Profile, app: AppState) throws -> OnDemandStartEnvelope {
        // 生产中输入按 App 当前配置核对场景能否连接，测试里让当前配置就是这份。
        app.profile = profile
        let input = try XCTUnwrap(app.scenarioCatalogInput(for: scenarioID, in: profile), scenarioID)
        return try XCTUnwrap(TunnelManager.catalogEnvelope(
            for: input, basePath: basePath, preparingUncached: false, deferCacheMiss: true
        ), scenarioID)
    }

    private func assertNoSecretOfB(_ data: Data, _ label: String, file: StaticString = #filePath, line: UInt = #line) {
        let text = String(decoding: data, as: UTF8.self)
        for secret in [Self.bNewPassword, Self.bOldPassword, Self.bServer, Self.bUsername] {
            XCTAssertFalse(text.contains(secret), "\(label) contains a credential of line B", file: file, line: line)
        }
    }

    /// 目录里的启动包以 Data 存（JSON 里是 base64），要逐个解出来查，连同嵌套的准备配置。
    private func assertCatalogHasNoSecretOfB(_ data: Data, file: StaticString = #filePath, line: UInt = #line) throws {
        assertNoSecretOfB(data, "scenario catalog", file: file, line: line)
        let catalog = try JSONDecoder().decode(ScenarioSwitchCatalog.self, from: data)
        let all = catalog.entries.merging(catalog.deferredStarts ?? [:]) { first, _ in first }
        for (scenarioID, raw) in all {
            assertNoSecretOfB(raw, "catalog entry \(scenarioID)", file: file, line: line)
            let envelope = try JSONDecoder().decode(OnDemandStartEnvelope.self, from: raw)
            if let preparation = envelope.parameters["preparation_profile"] {
                assertNoSecretOfB(Data(preparation.utf8), "catalog entry \(scenarioID) preparation_profile", file: file, line: line)
            }
        }
    }

    /// 解码启动包里嵌套的准备配置：B 的连接信息已去掉、结构还在；A 的线路完整，仍是 A 场景。
    private func assertPreparationKeepsOnlyA(_ envelope: OnDemandStartEnvelope, file: StaticString = #filePath, line: UInt = #line) throws {
        let raw = try XCTUnwrap(envelope.parameters["preparation_profile"], "A should defer to cold start", file: file, line: line)
        assertNoSecretOfB(Data(raw.utf8), "preparation_profile", file: file, line: line)
        let preparation = try JSONDecoder().decode(Profile.self, from: Data(raw.utf8))
        XCTAssertEqual(preparation.activeScenarioID, "scenario-a", file: file, line: line)
        let a = try XCTUnwrap(preparation.lines.first { $0.id == "line-a" }, file: file, line: line)
        XCTAssertEqual(a.vpnServer, Self.aServer, file: file, line: line)
        XCTAssertEqual(a.vpnPassword, Self.aPassword, file: file, line: line)
        let b = try XCTUnwrap(preparation.lines.first { $0.id == "line-b" }, "structure kept", file: file, line: line)
        XCTAssertTrue(b.vpnServer.isEmpty && b.vpnUsername.isEmpty && b.vpnPassword.isEmpty, file: file, line: line)
        XCTAssertEqual(preparation.scenarios.map(\.id), ["scenario-a", "scenario-b", "home"], file: file, line: line)

        // A 仍能准备：扩展冷启动用同一份准备配置生成，结果与完整配置一样是「缺缓存、可补」，
        // 而不是配置损坏；联网时据此下载 A 的规则。
        let scoped = TunnelManager.generateStartSession(
            profileJSON: raw, server: Self.aServer, basePath: basePath,
            scenarioID: "scenario-a", scenarioName: "A", cachedOnly: true, deferCacheMiss: true
        )
        guard case .success(let session) = scoped else {
            return XCTFail("scoped preparation profile no longer generates: \(scoped)", file: file, line: line)
        }
        XCTAssertNotNil(session.parameters["preparation_profile"], file: file, line: line)
    }

    /// A 是当前场景：A 的包是系统设置主启动包，B 改了密码、被拦下。
    func testCurrentScenarioPreparationDoesNotCarryAnotherLinesNewPassword() throws {
        let app = makeApp()
        let verified = makeProfile(bPassword: Self.bOldPassword)
        var edited = verified
        edited.lines[edited.lines.firstIndex { $0.id == "line-b" }!].vpnPassword = Self.bNewPassword

        let existingB = try envelope("scenario-b", in: verified, app: app)
        let a = try envelope("scenario-a", in: edited, app: app)
        let b = try envelope("scenario-b", in: edited, app: app)

        var generation = TunnelManager.ScenarioCatalogGeneration()
        generation.include(a, scenarioID: "scenario-a", heldScenarioID: "scenario-a")
        generation.include(b, scenarioID: "scenario-b", heldScenarioID: "scenario-a")
        let startup = try XCTUnwrap(generation.startupEnvelope)
        let credentials = SystemSettingsCatalogCredentials(
            stored: startup, existingEntries: ["scenario-b": try JSONEncoder().encode(existingB)]
        )
        XCTAssertTrue(credentials.admitsHeldScenario(startup))
        let admission = generation.admitted(by: credentials, inputCount: 2)
        XCTAssertNil(admission.entries["scenario-b"])
        XCTAssertEqual(admission.withheld, 1)

        // 最终要写进钥匙串的两样：系统设置主启动包、场景目录。
        let package = try JSONEncoder().encode(startup)
        let catalog = try JSONEncoder().encode(ScenarioSwitchCatalog(
            policy: ScenarioAutoPolicy(enabled: true, wifiRules: [], regionScenarios: [:],
                                       scenarioIDs: ["scenario-a", "scenario-b"]),
            entries: admission.entries, deferredStarts: admission.deferredStarts
        ))
        assertNoSecretOfB(package, "system settings package")
        try assertCatalogHasNoSecretOfB(catalog)
        // A 的冷启动包由主启动包保存，B 被拦下：目录里没有条目。
        XCTAssertTrue(admission.entries.isEmpty && admission.deferredStarts.isEmpty)
        try assertPreparationKeepsOnlyA(try JSONDecoder().decode(OnDemandStartEnvelope.self, from: package))
    }

    /// A 是候选场景（当前在 home）：A 缺缓存，进目录里仅供冷启动的条目。
    func testCandidateScenarioDeferredEntryDoesNotCarryAnotherLinesNewPassword() throws {
        let app = makeApp()
        let verified = makeProfile(bPassword: Self.bOldPassword)
        var edited = verified
        edited.activeScenarioID = "home"
        edited.lines[edited.lines.firstIndex { $0.id == "line-b" }!].vpnPassword = Self.bNewPassword

        let existingA = try envelope("scenario-a", in: verified, app: app)
        let existingB = try envelope("scenario-b", in: verified, app: app)
        let home = try envelope("home", in: edited, app: app)
        let a = try envelope("scenario-a", in: edited, app: app)
        let b = try envelope("scenario-b", in: edited, app: app)

        var generation = TunnelManager.ScenarioCatalogGeneration()
        generation.include(home, scenarioID: "home", heldScenarioID: "home")
        generation.include(a, scenarioID: "scenario-a", heldScenarioID: "home")
        generation.include(b, scenarioID: "scenario-b", heldScenarioID: "home")
        XCTAssertNotNil(generation.deferredStarts["scenario-a"])
        let startup = try XCTUnwrap(generation.startupEnvelope)
        let credentials = SystemSettingsCatalogCredentials(stored: startup, existingEntries: [
            "scenario-a": try JSONEncoder().encode(existingA),
            "scenario-b": try JSONEncoder().encode(existingB),
        ])
        let admission = generation.admitted(by: credentials, inputCount: 3)
        XCTAssertNil(admission.entries["scenario-b"])
        XCTAssertNil(admission.deferredStarts["scenario-b"])
        let deferredA = try XCTUnwrap(admission.deferredStarts["scenario-a"], "A keeps its cold-start entry")
        // A 账号没变、只是缺缓存：仍要下次再补。
        XCTAssertTrue(admission.retryLater)

        let package = try JSONEncoder().encode(startup)
        let catalogData = try JSONEncoder().encode(ScenarioSwitchCatalog(
            policy: ScenarioAutoPolicy(enabled: true, wifiRules: [], regionScenarios: [:],
                                       scenarioIDs: ["home", "scenario-a", "scenario-b"]),
            entries: admission.entries, deferredStarts: admission.deferredStarts
        ))
        assertNoSecretOfB(package, "system settings package")
        try assertCatalogHasNoSecretOfB(catalogData)
        let catalog = try JSONDecoder().decode(ScenarioSwitchCatalog.self, from: catalogData)
        let entry = try XCTUnwrap(catalog.coldStartEntry(for: "scenario-a"))
        XCTAssertEqual(entry, deferredA)
        try assertPreparationKeepsOnlyA(try JSONDecoder().decode(OnDemandStartEnvelope.self, from: entry))
    }

    /// 收窄只去掉别的线路的连接信息：生成出来的配置与用完整 Profile 生成的完全相同。
    func testScopedProfileGeneratesTheSameConfigAsTheFullProfile() throws {
        var profile = makeProfile(bPassword: Self.bNewPassword)
        profile.scenarios[0].bindings.removeAll { $0.ruleSetID == "a-remote" }
        let full = String(decoding: try JSONEncoder().encode(profile), as: UTF8.self)
        let scoped = try XCTUnwrap(TunnelManager.coldStartPreparationProfileJSON(full, scenarioID: "scenario-a"))
        XCTAssertFalse(scoped.contains(Self.bNewPassword))
        func generate(_ json: String) -> TunnelManager.StartSession? {
            let result = TunnelManager.generateStartSession(
                profileJSON: json, server: Self.aServer, basePath: basePath,
                scenarioID: "scenario-a", scenarioName: "A", cachedOnly: true
            )
            guard case .success(let session) = result else {
                XCTFail("generation failed: \(result)")
                return nil
            }
            return session
        }
        let fromFull = try XCTUnwrap(generate(full))
        let fromScoped = try XCTUnwrap(generate(scoped))
        XCTAssertNotEqual(fromFull.configJSON, "{}", "needs a ready config to compare")
        XCTAssertEqual(fromScoped.configJSON, fromFull.configJSON)
        XCTAssertEqual(fromScoped.parameters, fromFull.parameters)
    }

    /// 冷启动可能用到的线路一条不少：默认出口、绑定出口、远程规则（含规则组条件）的下载线路、线路组成员（含嵌套）。
    func testColdStartLineSetKeepsFetchLinesAndGroupMembers() {
        var profile = Profile.bootstrap()
        profile.lines += [
            Line(id: "fetch", name: "Fetch", type: "trojan", trojanServer: "fetch.fixture.invalid", trojanPassword: "fetch-pass"),
            Line(id: "inner-fetch", name: "Inner fetch", type: "trojan", trojanServer: "inner.fixture.invalid", trojanPassword: "inner-pass"),
            Line(id: "leaf", name: "Leaf", type: "trojan", trojanServer: "leaf.fixture.invalid", trojanPassword: "leaf-pass"),
            Line(id: "other", name: "Other", type: "trojan", trojanServer: "other.fixture.invalid", trojanPassword: "other-pass"),
        ]
        var inner = Line(id: "inner-group", name: "Inner", type: "selector")
        inner.groupMembers = ["leaf"]
        var outer = Line(id: "outer-group", name: "Outer", type: "urltest")
        outer.groupMembers = ["inner-group"]
        profile.lines += [inner, outer]
        var group = RuleSet(id: "rule-group", name: "Group", type: "group")
        group.conditions = [RuleSet(id: "inner-remote", name: "Inner remote", type: "url",
                                    url: "https://rules.fixture.invalid/i.srs", fetchLineID: "inner-fetch")]
        profile.ruleSets += [
            RuleSet(id: "remote", name: "Remote", type: "url", url: "https://rules.fixture.invalid/r.srs", fetchLineID: "fetch"),
            group,
        ]
        let scenario = Scenario(id: "s", name: "S", bindings: [
            RuleBinding(ruleSetID: "remote", lineID: "direct"),
            RuleBinding(ruleSetID: "rule-group", lineID: "outer-group"),
        ], defaultLineID: "direct")
        profile.scenarios = [scenario]
        profile.activeScenarioID = "s"

        XCTAssertEqual(profile.coldStartLineIDs(for: scenario),
                       ["direct", "fetch", "inner-fetch", "outer-group", "inner-group", "leaf"])
        let scoped = try? XCTUnwrap(profile.coldStartPreparationProfile(for: "s"))
        XCTAssertEqual(scoped?.lines.first { $0.id == "leaf" }?.trojanPassword, "leaf-pass")
        XCTAssertEqual(scoped?.lines.first { $0.id == "fetch" }?.trojanPassword, "fetch-pass")
        XCTAssertEqual(scoped?.lines.first { $0.id == "other" }?.trojanPassword, "")
        XCTAssertEqual(scoped?.lines.first { $0.id == "other" }?.trojanServer, "")
        XCTAssertNil(profile.coldStartPreparationProfile(for: "missing"))
    }

    /// 没用到的订阅：去掉订阅地址和其中线路的连接信息；用到的订阅原样保留。
    func testUnusedSubscriptionsLoseTheirSecrets() {
        var profile = Profile.bootstrap()
        var used = Subscription(id: "used", name: "Used", url: "https://sub.fixture.invalid/used?token=used-token")
        used.lines = [Line(id: "u1", name: "U1", type: "trojan", trojanServer: "u1.fixture.invalid", trojanPassword: "u1-pass")]
        var unused = Subscription(id: "unused", name: "Unused", url: "https://sub.fixture.invalid/unused?token=unused-token")
        unused.lines = [Line(id: "n1", name: "N1", type: "trojan", trojanServer: "n1.fixture.invalid", trojanPassword: "n1-pass")]
        profile.subscriptions = [used, unused]
        profile.scenarios = [Scenario(id: "s", name: "S", defaultLineID: "", defaultSubscriptionID: "used")]
        profile.activeScenarioID = "s"

        let scoped = profile.coldStartPreparationProfile(for: "s")
        XCTAssertEqual(scoped?.subscriptions.first { $0.id == "used" }, used)
        let stripped = scoped?.subscriptions.first { $0.id == "unused" }
        XCTAssertEqual(stripped?.url, "")
        XCTAssertEqual(stripped?.lines.first?.trojanPassword, "")
        XCTAssertEqual(stripped?.lines.first?.id, "n1")
    }

    // MARK: - 已关闭规则（Dash 在 #142 批准时的后续建议）

    /// 只被已关闭规则引用的线路、订阅、下载线路：它们的虚构凭据都不应进入冷启动准备配置。
    private static let offOnlySecrets = [
        "off-only-egress.fixture.invalid", "fixture-OFF-line-Q7",
        "fixture-OFF-sub-tok-K5", "fixture-OFF-sub-node-P2",
        "fixture-OFF-fetch-T6", "fixture-OFF-cond-Y1",
    ]
    /// 同时被开着的规则引用、或本场景冷启动要用的：必须原样保留。
    private static let sharedLinePassword = "fixture-SHARED-line-W3"
    private static let sharedSubToken = "fixture-SHARED-sub-tok-M8"
    private static let sharedSubNodePassword = "fixture-SHARED-sub-node-R4"

    private func trojan(_ id: String, server: String, password: String) -> Line {
        Line(id: id, name: id, type: "trojan", trojanServer: server, trojanPassword: password)
    }

    /// 场景 A：默认出口和一条缺缓存的远程规则走 AnyConnect A；另有一组已关闭的规则，分别独占线路、
    /// 订阅、下载线路，或与开着的规则共用线路、订阅；还有一个开着的规则组，所选条件已关闭。
    private func makeRuleProfile() -> Profile {
        var profile = Profile.bootstrap()
        profile.lines += [
            Line(id: "line-a", name: "A AnyConnect", type: "vpn",
                 vpnServer: Self.aServer, vpnUsername: "fixture-a-user", vpnPassword: Self.aPassword),
            trojan("line-off", server: "off-only-egress.fixture.invalid", password: "fixture-OFF-line-Q7"),
            trojan("line-shared", server: "shared-egress.fixture.invalid", password: Self.sharedLinePassword),
            trojan("line-fetch-off", server: "fetch-off.fixture.invalid", password: "fixture-OFF-fetch-T6"),
            trojan("line-cond-off", server: "cond-off.fixture.invalid", password: "fixture-OFF-cond-Y1"),
        ]
        profile.subscriptions = [
            Subscription(id: "sub-off", name: "Off", url: "https://sub.fixture.invalid/off?token=fixture-OFF-sub-tok-K5",
                         lines: [trojan("sub-off-node", server: "sub-off-node.fixture.invalid", password: "fixture-OFF-sub-node-P2")]),
            Subscription(id: "sub-shared", name: "Shared", url: "https://sub.fixture.invalid/shared?token=\(Self.sharedSubToken)",
                         lines: [trojan("sub-shared-node", server: "sub-shared-node.fixture.invalid", password: Self.sharedSubNodePassword)]),
        ]
        func manual(_ id: String, enabled: Bool) -> RuleSet {
            RuleSet(id: id, name: id, type: "manual", enabled: enabled, domains: ["\(id).fixture.invalid"])
        }
        profile.ruleSets += [
            RuleSet(id: "a-remote", name: "A remote", type: "url",
                    url: "https://rules.fixture.invalid/a.srs", format: "srs", fetchLineID: "line-a"),
            manual("off-line", enabled: false),
            manual("off-shared-line", enabled: false),
            manual("on-shared-line", enabled: true),
            manual("off-sub", enabled: false),
            manual("off-shared-sub", enabled: false),
            manual("on-shared-sub", enabled: true),
            RuleSet(id: "off-remote", name: "Off remote", type: "url", enabled: false,
                    url: "https://rules.fixture.invalid/off.srs", format: "srs", fetchLineID: "line-fetch-off"),
            RuleSet(id: "group-cond-off", name: "Group", type: "group", conditions: [
                RuleSet(id: "cond-off", name: "Cond", type: "manual", enabled: false, domains: ["cond.fixture.invalid"]),
            ]),
        ]
        profile.scenarios = [
            Scenario(id: "scenario-a", name: "A", bindings: [
                RuleBinding(ruleSetID: "a-remote", lineID: "line-a"),
                RuleBinding(ruleSetID: "off-line", lineID: "line-off"),
                RuleBinding(ruleSetID: "off-shared-line", lineID: "line-shared"),
                RuleBinding(ruleSetID: "on-shared-line", lineID: "line-shared"),
                RuleBinding(ruleSetID: "off-sub", subscriptionID: "sub-off"),
                RuleBinding(ruleSetID: "off-shared-sub", subscriptionID: "sub-shared"),
                RuleBinding(ruleSetID: "on-shared-sub", subscriptionID: "sub-shared"),
                RuleBinding(ruleSetID: "off-remote", lineID: "direct"),
                RuleBinding(ruleSetID: "group-cond-off", lineID: "line-cond-off"),
            ], defaultLineID: "line-a"),
            Scenario(id: "home", name: "Home", defaultLineID: "direct"),
        ]
        profile.activeScenarioID = "scenario-a"
        profile.ensureConnectivityTestConfiguration()
        return profile
    }

    private func assertNoOffOnlySecret(_ data: Data, _ label: String, file: StaticString = #filePath, line: UInt = #line) {
        let text = String(decoding: data, as: UTF8.self)
        for secret in Self.offOnlySecrets {
            XCTAssertFalse(text.contains(secret), "\(label) contains \(secret)", file: file, line: line)
        }
    }

    /// 解码嵌套准备配置：已关闭规则独占的信息已清空，绑定与规则原样；共用与必要的连接信息都在，A 仍能准备。
    private func assertDisabledRulePreparation(
        _ envelope: OnDemandStartEnvelope, original: Profile, file: StaticString = #filePath, line: UInt = #line
    ) throws {
        let raw = try XCTUnwrap(envelope.parameters["preparation_profile"], "A should defer to cold start", file: file, line: line)
        assertNoOffOnlySecret(Data(raw.utf8), "preparation_profile", file: file, line: line)
        let preparation = try JSONDecoder().decode(Profile.self, from: Data(raw.utf8))
        XCTAssertEqual(preparation.activeScenarioID, "scenario-a", file: file, line: line)
        // 原始绑定、规则（含已关闭的）不变。
        XCTAssertEqual(preparation.scenarios, original.scenarios, file: file, line: line)
        XCTAssertEqual(preparation.ruleSets, original.ruleSets, file: file, line: line)
        func find(_ id: String) -> Line? { preparation.lines.first { $0.id == id } }
        XCTAssertEqual(find("line-a")?.vpnPassword, Self.aPassword, file: file, line: line)
        XCTAssertEqual(find("line-shared")?.trojanPassword, Self.sharedLinePassword, file: file, line: line)
        for id in ["line-off", "line-fetch-off", "line-cond-off"] {
            XCTAssertEqual(find(id)?.trojanServer, "", id, file: file, line: line)
            XCTAssertEqual(find(id)?.trojanPassword, "", id, file: file, line: line)
        }
        let shared = preparation.subscriptions.first { $0.id == "sub-shared" }
        XCTAssertTrue(shared?.url.contains(Self.sharedSubToken) == true, file: file, line: line)
        XCTAssertEqual(shared?.lines.first?.trojanPassword, Self.sharedSubNodePassword, file: file, line: line)
        let off = preparation.subscriptions.first { $0.id == "sub-off" }
        XCTAssertEqual(off?.url, "", file: file, line: line)
        XCTAssertEqual(off?.lines.first?.id, "sub-off-node", "structure kept", file: file, line: line)

        let again = TunnelManager.generateStartSession(
            profileJSON: raw, server: Self.aServer, basePath: basePath,
            scenarioID: "scenario-a", scenarioName: "A", cachedOnly: true, deferCacheMiss: true
        )
        guard case .success(let session) = again else {
            return XCTFail("scoped preparation profile no longer generates: \(again)", file: file, line: line)
        }
        XCTAssertNotNil(session.parameters["preparation_profile"], file: file, line: line)
    }

    /// A 为当前场景：系统设置主启动包。
    func testCurrentScenarioPreparationExcludesLinesOnlyReferencedByDisabledRules() throws {
        let app = makeApp()
        let profile = makeRuleProfile()
        let a = try envelope("scenario-a", in: profile, app: app)
        var generation = TunnelManager.ScenarioCatalogGeneration()
        generation.include(a, scenarioID: "scenario-a", heldScenarioID: "scenario-a")
        let startup = try XCTUnwrap(generation.startupEnvelope)
        XCTAssertTrue(generation.entries.isEmpty && generation.deferredStarts.isEmpty)

        let package = try JSONEncoder().encode(startup)
        assertNoOffOnlySecret(package, "system settings package")
        try assertDisabledRulePreparation(try JSONDecoder().decode(OnDemandStartEnvelope.self, from: package), original: profile)
    }

    /// A 为候选场景（当前 home）：目录 deferred_starts 里 A 的条目。
    func testCandidateDeferredEntryExcludesLinesOnlyReferencedByDisabledRules() throws {
        let app = makeApp()
        var profile = makeRuleProfile()
        profile.activeScenarioID = "home"
        let home = try envelope("home", in: profile, app: app)
        let a = try envelope("scenario-a", in: profile, app: app)
        var generation = TunnelManager.ScenarioCatalogGeneration()
        generation.include(home, scenarioID: "home", heldScenarioID: "home")
        generation.include(a, scenarioID: "scenario-a", heldScenarioID: "home")
        let startup = try XCTUnwrap(generation.startupEnvelope)
        // A 的 AnyConnect 账号此前已验证过（目录里原有 A 条目），凭据核对放行 A。
        let credentials = SystemSettingsCatalogCredentials(
            stored: startup, existingEntries: ["scenario-a": try JSONEncoder().encode(a)]
        )
        let admission = generation.admitted(by: credentials, inputCount: 2)
        let catalogData = try JSONEncoder().encode(ScenarioSwitchCatalog(
            policy: ScenarioAutoPolicy(enabled: true, wifiRules: [], regionScenarios: [:],
                                       scenarioIDs: ["home", "scenario-a"]),
            entries: admission.entries, deferredStarts: admission.deferredStarts
        ))
        assertNoOffOnlySecret(try JSONEncoder().encode(startup), "system settings package")
        assertNoOffOnlySecret(catalogData, "scenario catalog")
        let catalog = try JSONDecoder().decode(ScenarioSwitchCatalog.self, from: catalogData)
        let entry = try XCTUnwrap(catalog.deferredStarts?["scenario-a"], "A keeps its cold-start entry")
        assertNoOffOnlySecret(entry, "catalog entry scenario-a")
        // A 没有 AnyConnect 账号变化，只是缺缓存：仍要下次再补。
        XCTAssertTrue(admission.retryLater)
        try assertDisabledRulePreparation(try JSONDecoder().decode(OnDemandStartEnvelope.self, from: entry), original: profile)
    }

    /// 收窄后生成的运行配置与完整 Profile 完全相同：已关闭规则独占的信息运行时本来就不用，
    /// 共用线路、共用订阅仍完整进入配置。
    func testScopedProfileWithDisabledRulesGeneratesTheSameConfig() throws {
        var profile = makeRuleProfile()
        profile.scenarios[0].bindings.removeAll { $0.ruleSetID == "a-remote" }
        let full = String(decoding: try JSONEncoder().encode(profile), as: UTF8.self)
        let scoped = try XCTUnwrap(TunnelManager.coldStartPreparationProfileJSON(full, scenarioID: "scenario-a"))
        for secret in Self.offOnlySecrets { XCTAssertFalse(scoped.contains(secret), secret) }
        func generate(_ json: String) -> TunnelManager.StartSession? {
            let result = TunnelManager.generateStartSession(
                profileJSON: json, server: Self.aServer, basePath: basePath,
                scenarioID: "scenario-a", scenarioName: "A", cachedOnly: true
            )
            guard case .success(let session) = result else {
                XCTFail("generation failed: \(result)")
                return nil
            }
            return session
        }
        let fromFull = try XCTUnwrap(generate(full))
        let fromScoped = try XCTUnwrap(generate(scoped))
        XCTAssertNotEqual(fromFull.configJSON, "{}", "needs a ready config to compare")
        XCTAssertTrue(fromFull.configJSON.contains("shared-egress.fixture.invalid"), "shared line is in the runtime config")
        XCTAssertTrue(fromFull.configJSON.contains("sub-shared-node.fixture.invalid"), "shared subscription is in the runtime config")
        XCTAssertEqual(fromScoped.configJSON, fromFull.configJSON)
        XCTAssertEqual(fromScoped.parameters, fromFull.parameters)
    }

    /// 线路与订阅集合按运行时口径：已关闭规则独占的不算；与开着的规则共用、默认出口、开着的远程规则
    /// 下载线路、生效出口的线路组成员仍在；规则组按所选条件和条件开关判断。
    func testColdStartTargetsFollowRuntimeEnabledRules() {
        var profile = Profile.bootstrap()
        profile.lines += ["default", "off", "shared", "fetch-on", "fetch-off", "member", "sel-on", "sel-off", "grp-off",
                          "missing-rule"].map { trojan($0, server: "\($0).fixture.invalid", password: "\($0)-pass") }
        var group = Line(id: "line-group", name: "Group", type: "selector")
        group.groupMembers = ["member"]
        profile.lines.append(group)
        func manual(_ id: String, enabled: Bool = true) -> RuleSet {
            RuleSet(id: id, name: id, type: "manual", enabled: enabled, domains: ["\(id).fixture.invalid"])
        }
        profile.ruleSets += [
            manual("r-off", enabled: false), manual("r-off-shared", enabled: false), manual("r-on-shared"),
            RuleSet(id: "u-on", name: "u-on", type: "url", url: "https://rules.fixture.invalid/on.srs", fetchLineID: "fetch-on"),
            RuleSet(id: "u-off", name: "u-off", type: "url", enabled: false,
                    url: "https://rules.fixture.invalid/off.srs", fetchLineID: "fetch-off"),
            manual("r-member-off", enabled: false), manual("r-group-line"),
            RuleSet(id: "g-select", name: "g", type: "group", conditions: [
                manual("c-on"),
                RuleSet(id: "c-off", name: "c-off", type: "url", enabled: false,
                        url: "https://rules.fixture.invalid/c.srs", fetchLineID: "fetch-off"),
            ]),
            RuleSet(id: "g-select-off", name: "g2", type: "group", conditions: [manual("c2-on"), manual("c2-off", enabled: false)]),
            RuleSet(id: "g-disabled", name: "g3", type: "group", enabled: false, conditions: [manual("c3-on")]),
        ]
        profile.subscriptions = ["sub-off", "sub-shared", "sub-default"].map {
            Subscription(id: $0, name: $0, url: "https://sub.fixture.invalid/\($0)")
        }
        profile.ruleSets += [manual("s-off", enabled: false), manual("s-off-shared", enabled: false), manual("s-on-shared")]
        let scenario = Scenario(id: "s", name: "S", bindings: [
            RuleBinding(ruleSetID: "r-off", lineID: "off"),
            RuleBinding(ruleSetID: "r-off-shared", lineID: "shared"),
            RuleBinding(ruleSetID: "r-on-shared", lineID: "shared"),
            RuleBinding(ruleSetID: "u-on", lineID: "direct"),
            RuleBinding(ruleSetID: "u-off", lineID: "direct"),
            RuleBinding(ruleSetID: "r-member-off", lineID: "member"),
            RuleBinding(ruleSetID: "r-group-line", lineID: "line-group"),
            RuleBinding(ruleSetID: "g-select", lineID: "sel-on", conditionIDs: ["c-on", "c-off"]),
            RuleBinding(ruleSetID: "g-select-off", lineID: "sel-off", conditionIDs: ["c2-off"]),
            RuleBinding(ruleSetID: "g-disabled", lineID: "grp-off"),
            RuleBinding(ruleSetID: "no-such-rule", lineID: "missing-rule"),
            RuleBinding(ruleSetID: "s-off", subscriptionID: "sub-off"),
            RuleBinding(ruleSetID: "s-off-shared", subscriptionID: "sub-shared"),
            RuleBinding(ruleSetID: "s-on-shared", subscriptionID: "sub-shared"),
        ], defaultLineID: "default", defaultSubscriptionID: "sub-default")
        profile.scenarios = [scenario]
        profile.activeScenarioID = "s"

        // 普通规则与 referencedLineIDs 一致（它不含下载线路），再加上开着的远程规则的下载线路。
        let runtime = profile.referencedLineIDs(in: scenario)
        let lineIDs = profile.coldStartLineIDs(for: scenario)
        XCTAssertEqual(lineIDs, ["default", "shared", "direct", "fetch-on", "line-group", "member", "sel-on"])
        // Swift 的 referencedLineIDs 只看规则组开关、不看条件开关，所以多出 sel-off；订阅绑定的空线路 ID 不算。
        XCTAssertEqual(runtime.subtracting(lineIDs), ["sel-off", ""])
        XCTAssertEqual(profile.coldStartSubscriptionIDs(for: scenario), ["sub-default", "sub-shared"])

        let scoped = profile.coldStartPreparationProfile(for: "s")
        for id in ["off", "fetch-off", "sel-off", "grp-off", "missing-rule"] {
            XCTAssertEqual(scoped?.lines.first { $0.id == id }?.trojanPassword, "", id)
        }
        for id in ["default", "shared", "fetch-on", "member", "sel-on"] {
            XCTAssertEqual(scoped?.lines.first { $0.id == id }?.trojanPassword, "\(id)-pass", id)
        }
        XCTAssertEqual(scoped?.subscriptions.first { $0.id == "sub-off" }?.url, "")
        XCTAssertEqual(scoped?.subscriptions.first { $0.id == "sub-shared" }?.url, "https://sub.fixture.invalid/sub-shared")
        XCTAssertEqual(scoped?.scenarios, profile.scenarios, "bindings are kept as configured")
    }
}
