import XCTest

@MainActor
final class LineHealthAlertTests: XCTestCase {
    private let direct = Line(id: "direct", name: "Direct", type: "direct")
    private let vpn = Line(id: "vpn", name: "Office", type: "vpn")

    private func settle(_ store: LineLatencyStore) async throws {
        for _ in 0..<100 where !store.testing.isEmpty {
            try await Task.sleep(for: .milliseconds(5))
        }
        XCTAssertTrue(store.testing.isEmpty)
    }

    func testFailedProbeIsConfirmedOnceThenRetestedUntilRecovery() async throws {
        let store = LineLatencyStore()
        var probes: [String] = []
        var working = Set<String>()
        store.request = { _, id, _, reply in
            guard let id else { reply(.success([])); return }
            probes.append(id)
            if working.contains(id) {
                reply(.success([.init(lineID: id, milliseconds: 25, observedAt: 1, selectedLineID: nil)]))
            } else { reply(.failure(LineProbeError.failed)) }
        }
        store.bind(transactionID: "t", profileID: "p", lines: [direct, vpn])
        store.test([direct], profileID: "p")
        try await settle(store)
        XCTAssertNil(store.healthAlert)
        store.retryFailedLines()
        XCTAssertTrue(store.testing.isEmpty)
        store.retryFailedLines(now: .distantFuture)
        store.retryFailedLines(now: .distantFuture)
        try await settle(store)
        XCTAssertEqual(probes, ["direct", "direct"])
        XCTAssertEqual(store.healthAlert, .init(names: ["Direct"], allFailed: false))
        store.retryFailedLines(now: Date().addingTimeInterval(30))
        XCTAssertTrue(store.testing.isEmpty)
        for _ in 0..<2 {
            store.test([vpn], profileID: "p")
            try await settle(store)
        }
        XCTAssertEqual(store.healthAlert, .init(names: ["Direct", "Office"], allFailed: true))
        store.accept([.init(lineID: "vpn", milliseconds: 15, observedAt: 1, selectedLineID: nil)])
        XCTAssertEqual(store.healthAlert?.allFailed, true, "Old history must not clear a current failure")
        working.insert("direct")
        store.retryFailedLines(manual: true)
        XCTAssertEqual(store.healthAlert?.allFailed, true, "Keep the alert visible throughout a retry")
        try await settle(store)
        XCTAssertEqual(store.healthAlert, .init(names: ["Office"], allFailed: false))
        working.insert("vpn")
        store.retryFailedLines(now: .distantFuture)
        try await settle(store)
        XCTAssertNil(store.healthAlert)
        XCTAssertEqual(probes.suffix(3), ["direct", "vpn", "vpn"])
        store.retryFailedLines(now: .distantFuture)
        XCTAssertTrue(store.testing.isEmpty)
    }

    func testNoEscalationFromTransportErrorsOrOldTransactions() async throws {
        let store = LineLatencyStore()
        XCTAssertEqual(LineProbeError(code: "probe-busy"), .busy)
        var error = LineProbeError(code: "probe-failed")
        store.request = { _, id, _, reply in
            if id == nil { reply(.success([])) } else { reply(.failure(error)) }
        }
        store.bind(transactionID: "one", profileID: "p", lines: [vpn])
        store.test([vpn], profileID: "p")
        try await settle(store)
        for code in ["probe-cancelled", "provider-message-timeout", "stale-session"] {
            error = LineProbeError(code: code)
            store.test([vpn], profileID: "p")
            try await settle(store)
            XCTAssertNil(store.healthAlert)
        }
        error = .failed
        store.bind(transactionID: "two", profileID: "p", lines: [vpn], coversAllExits: false)
        store.test([vpn], profileID: "p")
        try await settle(store)
        XCTAssertNil(store.healthAlert)
        store.retryFailedLines(now: .distantFuture)
        try await settle(store)
        XCTAssertEqual(store.healthAlert, .init(names: ["Office"], allFailed: false))
        store.accept([.init(lineID: "vpn", milliseconds: 30, observedAt: .max, selectedLineID: nil)])
        XCTAssertNil(store.healthAlert)
        store.bind(transactionID: nil)
        store.retryFailedLines(now: .distantFuture)
        XCTAssertTrue(store.testing.isEmpty)
    }

    func testFirstUnavailableRequestCanRecoverWithoutCountingAsFailure() async throws {
        let store = LineLatencyStore()
        var calls = 0
        store.request = { _, id, _, reply in
            guard id != nil else { reply(.success([])); return }
            calls += 1
            reply(.failure(calls == 1 ? LineProbeError.unavailable : .failed))
        }
        store.bind(transactionID: "t", profileID: "p", lines: [direct])
        store.test([direct], profileID: "p")
        try await settle(store)
        XCTAssertTrue(store.failures.isEmpty)
        store.retryFailedLines(now: .distantFuture)
        try await settle(store)
        XCTAssertNil(store.healthAlert)
        store.retryFailedLines(now: .distantFuture)
        try await settle(store)
        XCTAssertEqual(store.healthAlert, .init(names: ["Direct"], allFailed: true))
    }

    func testCommittedGroupRetestsUseOnlyTheRunningExit() async throws {
        let store = LineLatencyStore()
        var group = Line(id: "g", name: "Group", type: "selector")
        group.groupMembers = ["direct", "vpn"]
        group.groupDefault = "vpn"
        var profile = Profile()
        profile.lines = [direct, vpn, group]
        store.updateCatalogs([ProfileRecord(id: "p", name: "P", profile: profile)])
        var probes: [String] = []
        store.request = { _, id, _, reply in
            guard let id else { reply(.success([])); return }
            probes.append(id)
            reply(.failure(LineProbeError.failed))
        }
        store.standaloneRequest = { _, _ in XCTFail("Unexpected standalone probe"); throw CancellationError() }
        store.bind(transactionID: "one", profileID: "p", lines: [group])
        store.ensureScenarioMeasurements(Scenario(id: "s", name: "Active", defaultLineID: "g"), profileID: "p")
        try await settle(store)
        store.retryFailedLines(now: .distantFuture)
        try await settle(store)
        XCTAssertEqual(probes, ["g", "g"])
        XCTAssertNotNil(store.failure(group, profileID: "p"))
        XCTAssertFalse(store.isAvailable(vpn, profileID: "p"))
        XCTAssertEqual(store.healthAlert, .init(names: ["Group"], allFailed: true))
        store.bind(transactionID: nil)
        XCTAssertNil(store.healthAlert)
    }

    func testStoppingATestRevokesItsAutomaticRetest() async throws {
        let store = LineLatencyStore()
        var probes = 0
        var held: [(Result<[ProviderLineLatency], Error>) -> Void] = []
        var hold = false
        store.request = { _, id, _, reply in
            guard id != nil else { reply(.success([])); return }
            probes += 1
            if hold { held.append(reply) } else { reply(.failure(LineProbeError.failed)) }
        }
        store.bind(transactionID: "t", profileID: "p", lines: [direct])
        store.test([direct], profileID: "p")
        try await settle(store)
        XCTAssertEqual(probes, 1)

        // An unconfirmed failure has only a scheduled retest to lose.
        hold = true
        let first = store.test([direct], profileID: "p")
        for _ in 0..<100 where held.isEmpty { try await Task.sleep(for: .milliseconds(5)) }
        store.cancel(first)
        held.forEach { $0(.failure(LineProbeError.failed)) }
        held = []
        try await Task.sleep(for: .milliseconds(50))
        store.retryFailedLines(now: .distantFuture)
        XCTAssertTrue(store.testing.isEmpty)
        XCTAssertEqual(probes, 2)
        XCTAssertNil(store.healthAlert)

        // A confirmed failure stays visible, but only a manual retry probes again.
        hold = false
        store.test([direct], profileID: "p")
        try await settle(store)
        store.retryFailedLines(now: .distantFuture)
        try await settle(store)
        XCTAssertEqual(store.healthAlert, .init(names: ["Direct"], allFailed: true))
        hold = true
        let second = store.test([direct], profileID: "p")
        for _ in 0..<100 where held.isEmpty { try await Task.sleep(for: .milliseconds(5)) }
        store.cancel(second)
        held.forEach { $0(.failure(LineProbeError.failed)) }
        held = []
        try await Task.sleep(for: .milliseconds(50))
        let before = probes
        store.retryFailedLines(now: .distantFuture)
        XCTAssertTrue(store.testing.isEmpty)
        XCTAssertEqual(probes, before)
        XCTAssertNotNil(store.healthAlert)
        hold = false
        store.retryFailedLines(manual: true)
        try await settle(store)
        XCTAssertEqual(probes, before + 1)
    }
}
