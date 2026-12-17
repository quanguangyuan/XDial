import Foundation

/// Tracks a macOS SwiftUI drag-reorder session so a cancelled or out-of-bounds
/// drag (where `DropDelegate.performDrop` never fires) cannot leave
/// `draggedItem` stuck non-nil and keep the dragged row hidden at opacity 0.
struct SettingsReorderDragWatchdog: Equatable, Sendable {
    static let defaultUnpressedGrace: TimeInterval = 0.25

    private(set) var activeSessionID: UUID?
    private(set) var sawMousePressed = false

    @discardableResult
    mutating func beginDrag(
        sessionID: UUID = UUID(),
        mousePressed: Bool
    ) -> UUID {
        activeSessionID = sessionID
        sawMousePressed = mousePressed
        return sessionID
    }

    mutating func clear() {
        activeSessionID = nil
        sawMousePressed = false
    }

    /// Evaluates a tick scheduled on `RunLoop.Mode.default` (which does not run
    /// while AppKit's modal `NSEventTrackingRunLoopMode` drag loop is active).
    /// Returns `true` exactly once when the active drag has ended without
    /// `performDrop` clearing it.
    mutating func shouldFinalizeOnDefaultRunLoopTick(
        sessionID: UUID,
        mousePressed: Bool,
        elapsedSinceStart: TimeInterval,
        unpressedGrace: TimeInterval = defaultUnpressedGrace
    ) -> Bool {
        guard activeSessionID == sessionID else { return false }
        if mousePressed {
            sawMousePressed = true
            return false
        }
        if sawMousePressed || elapsedSinceStart >= unpressedGrace {
            clear()
            return true
        }
        return false
    }
}

/// Captures the pre-drag list order for a binding reorder gesture so that:
/// - a successful drop persists once only when the final order actually changed;
/// - a cancelled or out-of-bounds drag restores the original order without saving.
struct SettingsReorderProvisionalOrder<Element: Equatable>: Equatable {
    private(set) var snapshot: [Element]?

    mutating func recordBeforeMove(current: [Element]) {
        if snapshot == nil {
            snapshot = current
        }
    }

    mutating func commit(current: [Element]) -> Bool {
        defer { snapshot = nil }
        guard let snapshot else { return false }
        return current != snapshot
    }

    mutating func cancel() -> [Element]? {
        defer { snapshot = nil }
        return snapshot
    }
}
