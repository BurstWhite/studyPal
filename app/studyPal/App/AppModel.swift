import Foundation
import Observation

/// The app's state shared by every page: the core client, what changed, where
/// the user is, and the background work.
@MainActor
@Observable
final class AppModel {
    /// The core's API. Safe to use from any task.
    let core = CoreClient()

    /// Why the core did not start, for the user; nil when it runs.
    private(set) var startupError: String?

    /// Counts every change a page made. Pages reload when it moves: `.task(id: model.revision)`.
    private(set) var revision = 0

    /// The page on screen.
    var section: AppSection

    /// A message waiting for the chat page to send it in a new conversation.
    private var pendingPrompt: String?

    /// The chats' state and running turns. Kept here, not on the chat page, so a
    /// reply keeps streaming while the user is on another page.
    let chats = LiveChats(service: CoreChatService())
    #if os(macOS)
    /// What the page in front offers the menu bar, and what was chosen there.
    let pageCommands = PageCommands()
    #endif

    private var isCheckingSync = false

    init() {
        section = AppModel.initialSection
        chats.scheduleChanged = { [weak self] in self?.changed() }
        guard !AppModel.isRunningTests else { return }
        do {
            try CoreRuntime.start()
        } catch {
            startupError = error.localizedDescription
        }
    }

    /// Records that data changed, so the pages that show it reload.
    func changed() {
        revision &+= 1
    }

    /// Switches to a page.
    func open(_ section: AppSection) {
        self.section = section
    }

    /// Opens the chat with `text` ready to send in a new conversation.
    func openChat(sending text: String) {
        pendingPrompt = text
        section = .chat
    }

    /// Whether a message is waiting for the chat page, which sends it when it sees this change.
    var hasPendingPrompt: Bool {
        pendingPrompt != nil
    }

    /// Returns the waiting message once; the chat page sends it.
    func takePendingPrompt() -> String? {
        defer { pendingPrompt = nil }
        return pendingPrompt
    }

    /// Syncs with the university once, if an account is saved. A missing account
    /// (HTTP 400) is not an error here, and nothing is shown for failures: the
    /// account page keeps the last outcome.
    func syncZJU() async {
        guard startupError == nil, !DataLocation.isOverridden else { return }
        do {
            let _: SyncResult = try await core.post("/api/zju/sync", body: SyncRequest())
            changed()
        } catch {
            return
        }
    }

    /// Fetches the model lists once, so the chat's model picker is ready.
    func warmModelLists() async {
        guard startupError == nil, !DataLocation.isOverridden else { return }
        let _: [ModelList]? = try? await core.get("/api/models")
    }

    /// The Mac's background work: sync at launch, then every two hours, while the app runs.
    func runMacBackgroundWork() async {
        guard startupError == nil, !DataLocation.isOverridden else { return }
        await warmModelLists()
        while !Task.isCancelled {
            await syncZJU()
            try? await Task.sleep(for: .seconds(2 * 60 * 60))
        }
    }

    /// The iPhone cannot keep a timer running in the background, so the sync
    /// happens when the app becomes active and the last one is over two hours old.
    func syncOnForegroundIfStale() async {
        guard startupError == nil, !DataLocation.isOverridden, !isCheckingSync else { return }
        // Becoming active at launch and launching itself both ask for this.
        isCheckingSync = true
        defer { isCheckingSync = false }
        let lastFinished = await lastSyncFinished()
        if let lastFinished, Date().timeIntervalSince(lastFinished) < 2 * 60 * 60 { return }
        await syncZJU()
    }

    private func lastSyncFinished() async -> Date? {
        guard let status: AccountStatus = try? await core.get("/api/zju/account") else { return nil }
        let times = [status.lastSync.timetable, status.lastSync.exams, status.lastSync.assignments]
            .compactMap { $0?.finishedAt }
            .compactMap(Dates.parseSQLiteUTC)
        return times.max()
    }

    /// The page the app starts on. `STUDYPAL_PAGE` picks it in debug builds, for screenshots.
    private static var initialSection: AppSection {
        #if DEBUG
        if let name = ProcessInfo.processInfo.environment["STUDYPAL_PAGE"], let section = AppSection(rawValue: name) {
            return BuildFlavor.isMac || section != .progress ? section : .me
        }
        #endif
        return .today
    }

    /// Unit tests run inside the app; they must not start the core on the user's data.
    private static var isRunningTests: Bool {
        ProcessInfo.processInfo.environment["XCTestConfigurationFilePath"] != nil
    }
}
