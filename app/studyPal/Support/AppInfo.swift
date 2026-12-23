import Foundation

/// Version and build time of the running app.
nonisolated enum AppInfo {
    static var version: String {
        Bundle.main.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String ?? ""
    }

    /// When the executable was last written, as an ISO 8601 instant. The core shows it in settings.
    static var builtAt: String {
        let modified = Bundle.main.executableURL
            .flatMap { try? $0.resourceValues(forKeys: [.contentModificationDateKey]).contentModificationDate }
        return Dates.isoInstant(modified ?? Date())
    }
}
