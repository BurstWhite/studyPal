import Foundation
import Observation

/// The writes the 作业 page makes: status changes, deleting the user's own items,
/// generating a plan and opening a page on the course platform. A write that
/// succeeds tells the app the data changed, so every page reloads.
@MainActor
@Observable
final class DeadlineActions {
    /// Assignments with a write in flight. Their rows keep their place until it ends.
    private(set) var busy: Set<Int> = []
    /// Why the last action failed, for the user.
    private(set) var problem: String?

    func isBusy(_ id: Int) -> Bool {
        busy.contains(id)
    }

    /// Runs a command on an item. Returns whether it finished. Deleting asks the user first; callers do that.
    @discardableResult
    func perform(_ command: DeadlineCommand, on item: Assignment, model: AppModel) async -> Bool {
        switch command {
        case .complete:
            return await setStatus(.done, of: item, model: model)
        case .reopen, .restore:
            return await setStatus(.open, of: item, model: model)
        case .ignore:
            return await setStatus(.dismissed, of: item, model: model)
        case .plan:
            model.openChat(sending: Prompts.plan(for: item))
            return true
        case .openPlatform:
            return await openOnPlatform(item, model: model)
        case .delete:
            return await run(item.id) {
                let _: Acknowledgement = try await model.core.delete("/api/assignments/\(item.id)")
                model.changed()
            }
        }
    }

    private func setStatus(_ status: AssignmentStatus, of item: Assignment, model: AppModel) async -> Bool {
        await run(item.id) {
            let _: Acknowledgement = try await model.core.patch(
                "/api/assignments/\(item.id)", body: AssignmentChange(status: status))
            model.changed()
        }
    }

    /// Opens the assignment's page in the browser. Nothing changes in the data, so the row is not marked busy.
    private func openOnPlatform(_ item: Assignment, model: AppModel) async -> Bool {
        guard let url = item.url else { return false }
        return await attempt {
            let _: Acknowledgement = try await model.core.post("/api/open-external", body: OpenExternalRequest(url: url))
        }
    }

    /// Runs one write for an item. A second write for the same item waits its turn by being refused.
    private func run(_ id: Int, _ work: () async throws -> Void) async -> Bool {
        guard !busy.contains(id) else { return false }
        busy.insert(id)
        defer { busy.remove(id) }
        return await attempt(work)
    }

    private func attempt(_ work: () async throws -> Void) async -> Bool {
        problem = nil
        do {
            try await work()
            return true
        } catch is CancellationError {
            return false
        } catch {
            problem = error.localizedDescription
            return false
        }
    }
}
