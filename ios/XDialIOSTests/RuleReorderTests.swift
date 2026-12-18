import XCTest
@testable import XDial

@MainActor
final class RuleReorderTests: XCTestCase {
    func testUnboundAndOrdinaryBindingsPartitionCorrectly() {
        let r1 = RuleSet(id: "r1", name: "公司内网", type: "manual")
        let r2 = RuleSet(id: "r2", name: "国内网站", type: "manual")
        let r3 = RuleSet(id: "r3", name: "Tailscale", type: "manual")
        let r4 = RuleSet(id: "r4", name: "广告", type: "manual")

        let scenario = Scenario(
            id: "home",
            name: "在家",
            bindings: [
                RuleBinding(ruleSetID: RuleSet.connectivityDirectID, lineID: "direct"),
                RuleBinding(ruleSetID: "r3", lineID: "direct"),
                RuleBinding(ruleSetID: "r1", lineID: "vpn"),
                RuleBinding(ruleSetID: "deleted", lineID: "direct"),
            ],
            defaultLineID: "direct"
        )

        XCTAssertEqual(
            RuleReorderSupport.lockedBindings(for: scenario).map(\.ruleSetID),
            [RuleSet.connectivityDirectID]
        )
        XCTAssertEqual(
            RuleReorderSupport.ordinaryBindings(for: scenario).map(\.ruleSetID),
            ["r3", "r1", "deleted"]
        )
        let unbound = RuleReorderSupport.unboundRuleSets(in: [r1, r2, r3, r4], for: scenario)
        XCTAssertEqual(unbound.map(\.id), ["r2", "r4"])
    }

    func testMoveHelperReturnsFalseForNoOpMove() {
        var items = ["a", "b", "c"]
        XCTAssertFalse(RuleReorderSupport.move(&items, fromOffsets: IndexSet(integer: 0), toOffset: 0))
        XCTAssertFalse(RuleReorderSupport.move(&items, fromOffsets: IndexSet(integer: 0), toOffset: 1))
        XCTAssertEqual(items, ["a", "b", "c"])

        XCTAssertTrue(RuleReorderSupport.move(&items, fromOffsets: IndexSet(integer: 2), toOffset: 0))
        XCTAssertEqual(items, ["c", "a", "b"])
    }

    func testMoveRuleSetsReordersAndPersistsProfile() {
        let (app, persistence) = makeApp()

        app.profile.ruleSets = [
            RuleSet(id: "corp", name: "公司内网", type: "manual"),
            RuleSet(id: "cn", name: "国内网站", type: "manual"),
            RuleSet(id: "ts", name: "Tailscale", type: "manual"),
        ]
        app.profile.ensureConnectivityTestConfiguration()

        app.moveRuleSets(fromOffsets: IndexSet(integer: 2), toOffset: 0)

        let ordinaryIDs = app.profile.ruleSets.filter { !$0.isConnectivityTestRule }.map(\.id)
        XCTAssertEqual(ordinaryIDs, ["ts", "corp", "cn"])
        let reloaded = AppState(
            engine: GoEngine(),
            tunnelManager: nil,
            persistence: persistence
        )
        let reloadedOrdinaryIDs = reloaded.profile.ruleSets.filter { !$0.isConnectivityTestRule }.map(\.id)
        XCTAssertEqual(reloadedOrdinaryIDs, ["ts", "corp", "cn"])
    }

    func testMoveRuleSetsRejectsMovingConnectivityTestRule() {
        let (app, _) = makeApp()

        app.profile.ruleSets = [
            RuleSet(id: "corp", name: "公司内网", type: "manual"),
            RuleSet(id: "ts", name: "Tailscale", type: "manual"),
        ]
        app.profile.ensureConnectivityTestConfiguration()
        let before = app.profile.ruleSets.map(\.id)
        guard let lockedIndex = app.profile.ruleSets.firstIndex(where: \.isConnectivityTestRule) else {
            return XCTFail("Expected connectivity test rule")
        }

        app.moveRuleSets(fromOffsets: IndexSet(integer: lockedIndex), toOffset: 0)

        XCTAssertEqual(app.profile.ruleSets.map(\.id), before)
    }

    func testMoveScenarioOrdinaryBindingsReordersKeepsLockedPinnedAndPersists() {
        let (app, persistence) = makeApp()

        app.profile.scenarios = [
            Scenario(
                id: "home",
                name: "在家",
                bindings: [
                    RuleBinding(ruleSetID: "corp", lineID: "vpn"),
                    RuleBinding(ruleSetID: "foreign", lineID: "vpn"),
                    RuleBinding(ruleSetID: "ts", lineID: "direct"),
                ],
                defaultLineID: "direct"
            ),
        ]
        app.profile.ensureConnectivityTestConfiguration()

        app.moveScenarioOrdinaryBindings(
            scenarioID: "home",
            fromOffsets: IndexSet(integer: 2),
            toOffset: 0
        )

        XCTAssertEqual(
            RuleReorderSupport.ordinaryBindings(for: app.profile.scenarios[0]).map(\.ruleSetID),
            ["ts", "corp", "foreign"]
        )
        XCTAssertEqual(
            app.profile.scenarios[0].bindings.first?.ruleSetID,
            RuleSet.connectivityDirectID
        )

        let reloaded = AppState(
            engine: GoEngine(),
            tunnelManager: nil,
            persistence: persistence
        )
        XCTAssertEqual(
            RuleReorderSupport.ordinaryBindings(for: reloaded.profile.scenarios[0]).map(\.ruleSetID),
            ["ts", "corp", "foreign"]
        )
    }

    func testMoveScenarioBindingsBlockedWhileMatchOrderPreservedUntilUnlocked() {
        let (app, _) = makeApp()

        app.profile.scenarios = [
            Scenario(
                id: "imported",
                name: "导入场景",
                bindings: [
                    RuleBinding(ruleSetID: "foreign", lineID: "vpn"),
                    RuleBinding(ruleSetID: "ts", lineID: "direct"),
                ],
                defaultLineID: "direct",
                matchOrder: ["m1", "m2"]
            ),
        ]
        app.profile.ensureConnectivityTestConfiguration()

        app.moveScenarioOrdinaryBindings(
            scenarioID: "imported",
            fromOffsets: IndexSet(integer: 1),
            toOffset: 0
        )
        XCTAssertEqual(
            RuleReorderSupport.ordinaryBindings(for: app.profile.scenarios[0]).map(\.ruleSetID),
            ["foreign", "ts"]
        )

        app.unlockScenarioBindingOrder(scenarioID: "imported")
        XCTAssertTrue(app.profile.scenarios[0].matchOrder.isEmpty)

        app.moveScenarioOrdinaryBindings(
            scenarioID: "imported",
            fromOffsets: IndexSet(integer: 1),
            toOffset: 0
        )
        XCTAssertEqual(
            RuleReorderSupport.ordinaryBindings(for: app.profile.scenarios[0]).map(\.ruleSetID),
            ["ts", "foreign"]
        )
    }

    func testReorderingBlockedWhileTunnelIsActive() {
        let persistence = AppPersistenceContext.testing(identifier: "rule-reorder-" + UUID().uuidString)
        XCTAssertTrue(persistence.clearForTesting())
        addTeardownBlock { XCTAssertTrue(persistence.clearForTesting()) }
        let engine = FakeTunnelEngine()
        let app = AppState(
            engine: engine,
            tunnelManager: nil,
            persistence: persistence
        )

        app.profile.ruleSets = [
            RuleSet(id: "r1", name: "R1", type: "manual"),
            RuleSet(id: "r2", name: "R2", type: "manual"),
        ]
        app.profile.scenarios = [
            Scenario(
                id: "home",
                name: "在家",
                bindings: [
                    RuleBinding(ruleSetID: "r1", lineID: "vpn"),
                    RuleBinding(ruleSetID: "r2", lineID: "direct"),
                ],
                defaultLineID: "direct"
            ),
        ]
        app.profile.ensureConnectivityTestConfiguration()
        engine.start(profileJSON: "{}")
        XCTAssertFalse(app.canMutateConfiguration)

        app.moveRuleSets(fromOffsets: IndexSet(integer: 1), toOffset: 0)
        app.moveScenarioOrdinaryBindings(
            scenarioID: "home",
            fromOffsets: IndexSet(integer: 1),
            toOffset: 0
        )

        XCTAssertEqual(
            app.profile.ruleSets.filter { !$0.isConnectivityTestRule }.map(\.id),
            ["r1", "r2"]
        )
        XCTAssertEqual(
            RuleReorderSupport.ordinaryBindings(for: app.profile.scenarios[0]).map(\.ruleSetID),
            ["r1", "r2"]
        )
    }

    func testRemoveScenarioBindingPrunesPreservedMatchOrderAndPassesPlanExpansion() throws {
        let (app, _) = makeApp()
        configureImportedProfile(on: app)

        app.removeScenarioBinding(scenarioID: "imported", ruleSetID: "group")

        let scenario = try XCTUnwrap(app.profile.scenarios.first { $0.id == "imported" })
        XCTAssertEqual(
            RuleReorderSupport.ordinaryBindings(for: scenario).map(\.ruleSetID),
            ["r1", "r2"]
        )
        XCTAssertEqual(
            scenario.matchOrder.filter { !RuleSet.isConnectivityTestRuleID($0) },
            ["r1", "r2"]
        )
        try assertProfileExpandsForConnectionPlan(app.profile)
    }

    func testSetScenarioBindingTargetEmptyPrunesPreservedMatchOrderAndPassesPlanExpansion() throws {
        let (app, _) = makeApp()
        configureImportedProfile(on: app)

        app.setScenarioBindingTarget(
            scenarioID: "imported",
            ruleSetID: "group",
            targetID: ""
        )

        let scenario = try XCTUnwrap(app.profile.scenarios.first { $0.id == "imported" })
        XCTAssertEqual(
            RuleReorderSupport.ordinaryBindings(for: scenario).map(\.ruleSetID),
            ["r1", "r2"]
        )
        XCTAssertEqual(
            scenario.matchOrder.filter { !RuleSet.isConnectivityTestRuleID($0) },
            ["r1", "r2"]
        )
        try assertProfileExpandsForConnectionPlan(app.profile)
    }

    func testDeleteRuleSetPrunesBindingsAndMatchOrderAcrossScenarios() throws {
        let (app, _) = makeApp()
        configureImportedProfile(on: app)
        app.profile.scenarios.append(
            Scenario(
                id: "second",
                name: "第二个场景",
                bindings: [
                    RuleBinding(ruleSetID: "group", lineID: "proxy", conditionIDs: ["c1"]),
                    RuleBinding(ruleSetID: "r1", lineID: "direct"),
                ],
                defaultLineID: "direct",
                matchOrder: ["c1", "r1"]
            )
        )
        app.profile.ensureConnectivityTestConfiguration()

        app.deleteRuleSet(id: "group")

        XCTAssertFalse(app.profile.ruleSets.contains { $0.id == "group" })
        let imported = try XCTUnwrap(app.profile.scenarios.first { $0.id == "imported" })
        XCTAssertEqual(
            imported.matchOrder.filter { !RuleSet.isConnectivityTestRuleID($0) },
            ["r1", "r2"]
        )
        let second = try XCTUnwrap(app.profile.scenarios.first { $0.id == "second" })
        XCTAssertEqual(
            RuleReorderSupport.ordinaryBindings(for: second).map(\.ruleSetID),
            ["r1"]
        )
        XCTAssertEqual(
            second.matchOrder.filter { !RuleSet.isConnectivityTestRuleID($0) },
            ["r1"]
        )
        try assertProfileExpandsForConnectionPlan(app.profile)
    }

    func testRemovingLastOrdinaryBindingClearsConnectivityOnlyMatchOrder() throws {
        let (app, _) = makeApp()
        configureImportedProfile(on: app)

        app.removeScenarioBinding(scenarioID: "imported", ruleSetID: "group")
        app.removeScenarioBinding(scenarioID: "imported", ruleSetID: "r1")
        app.removeScenarioBinding(scenarioID: "imported", ruleSetID: "r2")

        let scenario = try XCTUnwrap(app.profile.scenarios.first { $0.id == "imported" })
        XCTAssertTrue(RuleReorderSupport.ordinaryBindings(for: scenario).isEmpty)
        XCTAssertTrue(scenario.matchOrder.isEmpty)
        try assertProfileExpandsForConnectionPlan(app.profile)

        app.setScenarioBindingTarget(scenarioID: "imported", ruleSetID: "r1", targetID: "port:direct")
        app.setScenarioBindingTarget(scenarioID: "imported", ruleSetID: "r2", targetID: "port:proxy")
        app.moveScenarioOrdinaryBindings(
            scenarioID: "imported",
            fromOffsets: IndexSet(integer: 1),
            toOffset: 0
        )
        XCTAssertEqual(
            RuleReorderSupport.ordinaryBindings(for: app.profile.scenarios[0]).map(\.ruleSetID),
            ["r2", "r1"]
        )
    }

    func testRemovingLockedConnectivityRuleOrWhileTunnelActiveIsBlocked() {
        let persistence = AppPersistenceContext.testing(identifier: "rule-remove-" + UUID().uuidString)
        XCTAssertTrue(persistence.clearForTesting())
        addTeardownBlock { XCTAssertTrue(persistence.clearForTesting()) }
        let engine = FakeTunnelEngine()
        let app = AppState(
            engine: engine,
            tunnelManager: nil,
            persistence: persistence
        )
        configureImportedProfile(on: app)

        app.removeScenarioBinding(scenarioID: "imported", ruleSetID: RuleSet.connectivityDirectID)
        app.deleteRuleSet(id: RuleSet.connectivityDirectID)
        XCTAssertTrue(app.profile.ruleSets.contains { $0.id == RuleSet.connectivityDirectID })
        XCTAssertTrue(app.profile.scenarios[0].bindings.contains { $0.ruleSetID == RuleSet.connectivityDirectID })

        engine.start(profileJSON: "{}")
        app.removeScenarioBinding(scenarioID: "imported", ruleSetID: "group")
        app.setScenarioBindingTarget(scenarioID: "imported", ruleSetID: "r1", targetID: "")
        app.deleteRuleSet(id: "r2")

        XCTAssertEqual(
            RuleReorderSupport.ordinaryBindings(for: app.profile.scenarios[0]).map(\.ruleSetID),
            ["group", "r1", "r2"]
        )
        XCTAssertTrue(app.profile.ruleSets.contains { $0.id == "r2" })
    }

    private func configureImportedProfile(on app: AppState) {
        var proxy = Line(id: "proxy", name: "Proxy", type: "trojan", enabled: true)
        proxy.trojanServer = "proxy.example.test"
        proxy.trojanPort = 443
        proxy.trojanPassword = "secret"
        app.profile.lines = [
            Line(id: "direct", name: "直连", type: "direct", enabled: true, verified: true),
            proxy,
        ]
        let c1 = RuleSet(id: "c1", name: "C1", type: "manual", domains: ["one.example.test"])
        let c2 = RuleSet(id: "c2", name: "C2", type: "manual", domains: ["two.example.test"])
        app.profile.ruleSets = [
            RuleSet(id: "group", name: "分组规则", type: "group", conditions: [c1, c2]),
            RuleSet(id: "r1", name: "规则1", type: "manual", domains: ["r1.example.test"]),
            RuleSet(id: "r2", name: "规则2", type: "manual", domains: ["r2.example.test"]),
        ]
        app.profile.scenarios = [
            Scenario(
                id: "imported",
                name: "导入场景",
                bindings: [
                    RuleBinding(ruleSetID: "group", lineID: "proxy"),
                    RuleBinding(ruleSetID: "r1", lineID: "direct"),
                    RuleBinding(ruleSetID: "r2", lineID: "proxy"),
                ],
                defaultLineID: "direct",
                matchOrder: ["c1", "r1", "c2", "r2"]
            ),
        ]
        app.profile.activeScenarioID = "imported"
        app.profile.ensureConnectivityTestConfiguration()
    }

    private func assertProfileExpandsForConnectionPlan(_ profile: Profile) throws {
        let json = String(decoding: try CloudConfiguration.encode(profile), as: UTF8.self)
        _ = try TunnelAcceptancePlan.make(profile: profile, profileJSON: json, anyConnect: nil)
    }

    private func makeApp() -> (AppState, AppPersistenceContext) {
        let persistence = AppPersistenceContext.testing(identifier: "rule-reorder-" + UUID().uuidString)
        XCTAssertTrue(persistence.clearForTesting())
        addTeardownBlock { XCTAssertTrue(persistence.clearForTesting()) }
        let app = AppState(
            engine: GoEngine(),
            tunnelManager: nil,
            persistence: persistence
        )
        return (app, persistence)
    }
}
