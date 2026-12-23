#if os(macOS)
import AppKit
import Foundation
import Observation

/// The calls the updater makes. `CoreClient` makes them for real; tests use a fake.
nonisolated protocol UpdateAPI: Sendable {
    /// The newer release, or nil when the app is up to date.
    func latestRelease() async throws -> UpdateInfo?
    /// Downloads the newest release, checks it and puts it in place of this app.
    /// The running app keeps running until the caller relaunches it.
    func install() async throws
}

nonisolated extension CoreClient: UpdateAPI {
    func latestRelease() async throws -> UpdateInfo? {
        try await get("/api/update")
    }

    func install() async throws {
        let _: Acknowledgement = try await post("/api/update/install")
    }
}

/// Looks for a newer studyPal and installs it when the user agrees. Checks at launch
/// fail silently; a manual check reports that the app is up to date, or why it failed.
@MainActor
@Observable
final class Updater {
    /// What the updater is doing. Only one thing runs at a time.
    enum Phase: Equatable {
        case idle, checking, installing, relaunching
    }

    private(set) var phase = Phase.idle
    /// The release on offer, until the user declines it.
    private(set) var offer: UpdateInfo?
    /// What the user has to be told without an offer: that the app is up to date, why a manual
    /// check failed, or that the new version is installed but did not open.
    private(set) var report: String?
    /// Why the last install failed, for the user.
    private(set) var failure: String?

    private let api: any UpdateAPI
    private let currentVersion: String
    private let checksAtLaunch: Bool
    private let relaunch: @MainActor () async throws -> Void

    /// `checksAtLaunch` is false for debug builds and for test data folders. `relaunch` starts
    /// the new copy and quits this one.
    init(
        api: any UpdateAPI,
        currentVersion: String,
        checksAtLaunch: Bool,
        relaunch: @escaping @MainActor () async throws -> Void
    ) {
        self.api = api
        self.currentVersion = currentVersion
        self.checksAtLaunch = checksAtLaunch
        self.relaunch = relaunch
    }

    /// Checks once when the app starts. Nothing is shown unless a newer release exists.
    func checkAtLaunch() async {
        guard checksAtLaunch else { return }
        await check(manual: false)
    }

    /// The check the user asks for: it also reports that the app is up to date, or why the check failed.
    func checkNow() async {
        await check(manual: true)
    }

    /// Installs the offered release, then opens the new copy and quits. Does nothing while
    /// another install or check runs, so a second click cannot start a second install.
    func install() async {
        guard phase == .idle, offer != nil else { return }
        phase = .installing
        failure = nil
        do {
            try await api.install()
        } catch {
            failure = error.localizedDescription
            phase = .idle
            return
        }
        phase = .relaunching
        do {
            try await relaunch()
        } catch {
            // The offer is done with, so this is told in the alert.
            offer = nil
            report = UpdateText.relaunchFailed
            phase = .idle
        }
    }

    /// The user declined the offer for now. Ignored while an install runs.
    func dismissOffer() {
        guard phase != .installing, phase != .relaunching else { return }
        offer = nil
        failure = nil
    }

    func dismissReport() {
        report = nil
    }

    private func check(manual: Bool) async {
        guard phase == .idle else { return }
        phase = .checking
        defer { phase = .idle }
        do {
            if let release = try await api.latestRelease() {
                offer = release
            } else if manual {
                report = UpdateText.upToDate(currentVersion)
            }
        } catch {
            if manual {
                report = error.localizedDescription
            }
        }
    }

    /// Opens a new copy of the app bundle, then quits this one.
    static func relaunchApp() async throws {
        let configuration = NSWorkspace.OpenConfiguration()
        configuration.createsNewApplicationInstance = true
        _ = try await NSWorkspace.shared.openApplication(at: Bundle.main.bundleURL, configuration: configuration)
        NSApp.terminate(nil)
    }
}

/// The words the updater shows.
nonisolated enum UpdateText {
    static func upToDate(_ version: String) -> String {
        "已是最新版本（studyPal \(version)）"
    }

    /// The offer's question, with the release notes under it when there are any.
    static func prompt(_ update: UpdateInfo) -> String {
        let question = "studyPal \(update.version) 已发布（当前 \(update.current)）。现在更新吗？"
        guard let notes = update.notes, !notes.isEmpty else { return question }
        return "\(question)\n\n\(notes)"
    }

    static let relaunchFailed = "新版本已经安装好，但没能自动重新打开。请手动打开 studyPal。"
}
#endif
