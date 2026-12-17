import XCTest

final class SettingsReorderDragWatchdogTests: XCTestCase {
    func testDoesNotFinalizeWhilePrimaryMouseButtonRemainsPressed() {
        var watchdog = SettingsReorderDragWatchdog()
        let session = watchdog.beginDrag(mousePressed: true)

        XCTAssertFalse(
            watchdog.shouldFinalizeOnDefaultRunLoopTick(
                sessionID: session,
                mousePressed: true,
                elapsedSinceStart: 1.0
            )
        )
        XCTAssertEqual(watchdog.activeSessionID, session)
    }

    func testFinalizesOnceWhenPressedDragEndsWithoutPerformDrop() {
        var watchdog = SettingsReorderDragWatchdog()
        let session = watchdog.beginDrag(mousePressed: true)

        XCTAssertTrue(
            watchdog.shouldFinalizeOnDefaultRunLoopTick(
                sessionID: session,
                mousePressed: false,
                elapsedSinceStart: 0.01
            )
        )
        XCTAssertNil(watchdog.activeSessionID)

        // Repeated ticks after finalization must not double-commit.
        XCTAssertFalse(
            watchdog.shouldFinalizeOnDefaultRunLoopTick(
                sessionID: session,
                mousePressed: false,
                elapsedSinceStart: 0.5
            )
        )
    }

    func testClearFromPerformDropSuppressesFallbackFinalization() {
        var watchdog = SettingsReorderDragWatchdog()
        let session = watchdog.beginDrag(mousePressed: true)

        watchdog.clear()

        XCTAssertFalse(
            watchdog.shouldFinalizeOnDefaultRunLoopTick(
                sessionID: session,
                mousePressed: false,
                elapsedSinceStart: 1.0
            )
        )
    }

    func testStaleSessionCallbackCannotCancelNewerDrag() {
        var watchdog = SettingsReorderDragWatchdog()
        let first = watchdog.beginDrag(mousePressed: true)
        let second = watchdog.beginDrag(mousePressed: true)

        XCTAssertFalse(
            watchdog.shouldFinalizeOnDefaultRunLoopTick(
                sessionID: first,
                mousePressed: false,
                elapsedSinceStart: 1.0
            )
        )
        XCTAssertEqual(watchdog.activeSessionID, second)
    }

    func testUnpressedDragWaitsForGraceWindowBeforeFinalizing() {
        var watchdog = SettingsReorderDragWatchdog()
        let session = watchdog.beginDrag(mousePressed: false)

        XCTAssertFalse(
            watchdog.shouldFinalizeOnDefaultRunLoopTick(
                sessionID: session,
                mousePressed: false,
                elapsedSinceStart: 0.05
            )
        )
        XCTAssertTrue(
            watchdog.shouldFinalizeOnDefaultRunLoopTick(
                sessionID: session,
                mousePressed: false,
                elapsedSinceStart: SettingsReorderDragWatchdog.defaultUnpressedGrace
            )
        )
        XCTAssertNil(watchdog.activeSessionID)
    }

    func testUnpressedStartThatObservesPressFinalizesImmediatelyOnRelease() {
        var watchdog = SettingsReorderDragWatchdog()
        let session = watchdog.beginDrag(mousePressed: false)

        XCTAssertFalse(
            watchdog.shouldFinalizeOnDefaultRunLoopTick(
                sessionID: session,
                mousePressed: true,
                elapsedSinceStart: 0.02
            )
        )
        XCTAssertTrue(
            watchdog.shouldFinalizeOnDefaultRunLoopTick(
                sessionID: session,
                mousePressed: false,
                elapsedSinceStart: 0.05
            )
        )
    }

    func testProvisionalOrderRestoresSnapshotOnCancelWithoutPersisting() {
        var order = SettingsReorderProvisionalOrder<String>()
        var bindings = ["corp", "foreign", "tailscale"]

        order.recordBeforeMove(current: bindings)
        bindings = ["tailscale", "corp", "foreign"]
        // Subsequent moves within the same drag must preserve the initial snapshot.
        order.recordBeforeMove(current: bindings)
        bindings = ["corp", "tailscale", "foreign"]

        let restored = order.cancel()
        XCTAssertEqual(restored, ["corp", "foreign", "tailscale"])
        XCTAssertNil(order.snapshot)
        // A follow-up commit after cancel must not save.
        XCTAssertFalse(order.commit(current: bindings))
    }

    func testProvisionalOrderCommitsOnlyWhenFinalOrderDiffersFromStart() {
        var order = SettingsReorderProvisionalOrder<String>()
        let initial = ["corp", "foreign", "tailscale"]

        order.recordBeforeMove(current: initial)
        // Dragging away and back to the original slot should not trigger a save.
        XCTAssertFalse(order.commit(current: initial))
        XCTAssertNil(order.snapshot)

        order.recordBeforeMove(current: initial)
        XCTAssertTrue(order.commit(current: ["tailscale", "corp", "foreign"]))
        XCTAssertNil(order.snapshot)
        XCTAssertFalse(order.commit(current: ["tailscale", "corp", "foreign"]))
    }
}
