import XCTest
@testable import XDial

final class TrafficRateTests: XCTestCase {
    private let start = Date(timeIntervalSince1970: 1_000)

    func testTrafficSnapshotCarriesOptionalLineHealth() throws {
        let old = Data(#"{"upload_bytes":1,"download_bytes":2}"#.utf8)
        let new = Data(#"{"upload_bytes":1,"download_bytes":2,"health":"recovering"}"#.utf8)
        XCTAssertNil(try JSONDecoder().decode(TrafficTotals.self, from: old).health)
        let sample = try JSONDecoder().decode(TrafficTotals.self, from: new)
        let health = try XCTUnwrap(sample.health.flatMap(LineHealth.init(rawValue:)))
        XCTAssertEqual(health.title(isChinese: true), "正在恢复线路…")
        XCTAssertEqual(health.title(isChinese: false), "Restoring connection…")
        XCTAssertNil(LineHealth(rawValue: "future"))
    }

    func testHealthReportOnlyIncludesCountersAndKnownCodes() throws {
        let counts: [String: Any] = ["queries": 8, "ok": 6, "timeouts": 2, "latency": [1, 2, 2, 1]]
        let engine: [String: Any] = ["line_health": [
            "state": "unavailable", "minute": counts, "servers": [counts],
            "reason": "dns-timeout", "result": "failed", "recovery_ms": 1250,
            "server": "internal.example",
        ]]
        let summary = try XCTUnwrap(EngineRuntimeDiagnosticFormatter.healthSummary(from: engine))
        XCTAssertTrue(summary.contains("health=unavailable"))
        XCTAssertTrue(summary.contains("ac_dns_60s=6/8(75%)"))
        XCTAssertTrue(summary.contains("dns#1=6/8(75%)"))
        XCTAssertTrue(summary.contains("1/2/2/1"))
        XCTAssertTrue(summary.contains("repair=dns-timeout failed 1250ms"))
        XCTAssertFalse(summary.contains("internal.example"))
        XCTAssertNil(EngineRuntimeDiagnosticFormatter.healthSummary(from: [
            "line_health": ["state": "internal.example", "reason": "internal.example"],
        ]))
    }

    func testFirstSampleShowsZeroThenDifferencesTotals() {
        var estimator = TrafficRateEstimator()
        XCTAssertEqual(
            estimator.update(TrafficTotals(uploadBytes: 100, downloadBytes: 1_000), sampledAt: start),
            TrafficRate(downloadBytesPerSecond: 0, uploadBytesPerSecond: 0)
        )
        XCTAssertEqual(
            estimator.update(
                TrafficTotals(uploadBytes: 300, downloadBytes: 5_000),
                sampledAt: start.addingTimeInterval(2)
            ),
            TrafficRate(downloadBytesPerSecond: 2_000, uploadBytesPerSecond: 100)
        )
    }

    func testCounterResetAfterTunnelRestartShowsZero() {
        var estimator = TrafficRateEstimator()
        _ = estimator.update(TrafficTotals(uploadBytes: 9_000, downloadBytes: 9_000), sampledAt: start)
        XCTAssertEqual(
            estimator.update(
                TrafficTotals(uploadBytes: 10, downloadBytes: 10),
                sampledAt: start.addingTimeInterval(1)
            ),
            TrafficRate(downloadBytesPerSecond: 0, uploadBytesPerSecond: 0)
        )
    }

    func testMissingSampleClearsRateAndHistory() {
        var estimator = TrafficRateEstimator()
        _ = estimator.update(TrafficTotals(uploadBytes: 1, downloadBytes: 1), sampledAt: start)
        XCTAssertEqual(estimator.update(nil, sampledAt: start.addingTimeInterval(1)), .unavailable)
        XCTAssertEqual(
            estimator.update(
                TrafficTotals(uploadBytes: 500, downloadBytes: 500),
                sampledAt: start.addingTimeInterval(2)
            ),
            TrafficRate(downloadBytesPerSecond: 0, uploadBytesPerSecond: 0)
        )
    }

    func testFormatMatchesMenuBarUnits() {
        XCTAssertEqual(TrafficRate.format(nil), "—")
        XCTAssertEqual(TrafficRate.format(0), "0.0 B/s")
        XCTAssertEqual(TrafficRate.format(1_350_000), "1.4 MB/s")
    }
}
