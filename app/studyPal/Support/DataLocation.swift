import Foundation

/// Where studyPal keeps its database and support files. These are the folders the
/// old apps used, so existing data is found after the upgrade.
nonisolated struct DataLocation: Sendable {
    let database: URL
    /// Holds files besides the database.
    let support: URL

    /// True when `STUDYPAL_DATA_DIR` points at another folder, as in tests and
    /// screenshots. Background work (ZJU sync), the keychain and the system
    /// calendar are then left alone.
    static var isOverridden: Bool { overrideDirectory != nil }

    /// The locations for this run, without creating anything.
    static func current() -> DataLocation {
        if let directory = overrideDirectory {
            return DataLocation(database: directory.appending(path: "studypal.sqlite"), support: directory)
        }
        let fileManager = FileManager.default
        #if os(macOS)
        // Tauri's app data folder, named after the bundle identifier.
        let support = fileManager.urls(for: .applicationSupportDirectory, in: .userDomainMask)[0]
            .appending(path: Bundle.main.bundleIdentifier ?? "app.studypal.desktop", directoryHint: .isDirectory)
        return DataLocation(database: support.appending(path: "studypal.sqlite"), support: support)
        #else
        // Expo's default: the database lives in Documents/SQLite.
        let documents = fileManager.urls(for: .documentDirectory, in: .userDomainMask)[0]
        let support = fileManager.urls(for: .applicationSupportDirectory, in: .userDomainMask)[0]
        return DataLocation(database: documents.appending(path: "SQLite/studypal.sqlite"), support: support)
        #endif
    }

    /// Creates the folders the core writes into, and returns the locations.
    static func prepare() throws -> DataLocation {
        let location = current()
        let fileManager = FileManager.default
        try fileManager.createDirectory(at: location.database.deletingLastPathComponent(), withIntermediateDirectories: true)
        try fileManager.createDirectory(at: location.support, withIntermediateDirectories: true)
        return location
    }

    private static var overrideDirectory: URL? {
        guard let path = ProcessInfo.processInfo.environment["STUDYPAL_DATA_DIR"], !path.isEmpty else { return nil }
        return URL(fileURLWithPath: path, isDirectory: true)
    }
}
