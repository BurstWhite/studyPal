import Foundation
import Observation

/// The calls the ZJU account makes. `CoreClient` makes them for real; tests use a fake.
nonisolated protocol ZJUAccountAPI: Sendable {
    func account() async throws -> AccountStatus
    /// Checks the account with the university and saves it, or throws the reason it was refused.
    func signIn(_ credentials: ZJUCredentials) async throws -> AccountStatus
    func removeAccount() async throws -> AccountStatus
    func sync(captcha: String?) async throws -> SyncResult
}

nonisolated extension CoreClient: ZJUAccountAPI {
    func account() async throws -> AccountStatus {
        try await get("/api/zju/account")
    }

    func signIn(_ credentials: ZJUCredentials) async throws -> AccountStatus {
        try await put("/api/zju/account", body: credentials)
    }

    func removeAccount() async throws -> AccountStatus {
        try await delete("/api/zju/account")
    }

    func sync(captcha: String?) async throws -> SyncResult {
        try await post("/api/zju/sync", body: SyncRequest(captcha: captcha))
    }
}

/// The ZJU account as the settings show it: signing in, the latest sync of each
/// part, and the captcha the timetable sometimes asks for. One action runs at a time.
@MainActor
@Observable
final class ZJUAccount {
    /// What is running, so the buttons can say so.
    enum Work: Equatable {
        case signingIn, syncing, removing
    }

    private let api: any ZJUAccountAPI

    /// The saved account and its latest syncs; nil until the first read.
    private(set) var status: AccountStatus?
    /// Why the account could not be read, for the user; nil after a read that worked.
    private(set) var statusError: String?
    private(set) var work: Work?
    /// Why the last action failed, for the user.
    private(set) var failure: String?
    /// The parts the last sync did not finish, each as a label and its reason.
    private(set) var problems: [String] = []
    /// The captcha picture to answer, as a data URL; nil when none is asked for.
    private(set) var captchaImageURL: String?

    init(api: any ZJUAccountAPI = CoreClient()) {
        self.api = api
    }

    /// Whether an account is saved.
    var isSignedIn: Bool {
        status?.username != nil
    }

    /// Reads the saved account. An earlier reading stays on screen if this one fails.
    func load() async {
        do {
            status = try await api.account()
            statusError = nil
        } catch is CancellationError {
            // The view went away or asked again; the next reading replaces this one.
        } catch {
            statusError = error.localizedDescription
        }
    }

    /// Saves the account once the university accepts it, then syncs. Returns true
    /// when the account was saved, so the caller can clear the password; false when
    /// it was refused, and then nothing was saved.
    func signIn(username: String, password: String) async -> Bool {
        guard begin(.signingIn) else { return false }
        defer { work = nil }
        do {
            status = try await api.signIn(ZJUCredentials(username: username, password: password))
        } catch {
            failure = error.localizedDescription
            return false
        }
        work = .syncing
        await runSync(captcha: nil)
        return true
    }

    /// Syncs the saved account now.
    func sync() async {
        guard begin(.syncing) else { return }
        defer { work = nil }
        await runSync(captcha: nil)
    }

    /// Answers the captcha the last sync asked for, and syncs again. A new captcha may come back.
    func answerCaptcha(_ answer: String) async {
        let trimmed = answer.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty, begin(.syncing) else { return }
        defer { work = nil }
        await runSync(captcha: trimmed)
    }

    /// Removes the saved account. Synced timetables and assignments stay.
    func removeAccount() async {
        guard begin(.removing) else { return }
        defer { work = nil }
        do {
            status = try await api.removeAccount()
            captchaImageURL = nil
            problems = []
        } catch {
            failure = error.localizedDescription
        }
    }

    private func begin(_ next: Work) -> Bool {
        guard work == nil else { return false }
        work = next
        failure = nil
        return true
    }

    /// One sync request. A failing part is a problem, not a failure: the others still
    /// count. A failing request is a failure, and the captcha picture stays as it was.
    private func runSync(captcha: String?) async {
        problems = []
        do {
            let result = try await api.sync(captcha: captcha)
            problems = ZJUText.problems(in: result)
            captchaImageURL = result.captcha?.imageDataUrl
        } catch {
            failure = error.localizedDescription
            return
        }
        await load()
    }
}
