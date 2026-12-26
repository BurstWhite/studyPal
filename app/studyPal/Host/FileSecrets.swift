import Foundation

/// Secrets for a run on a throwaway data folder (`STUDYPAL_DATA_DIR`): a plain
/// JSON file in that folder, as the development server keeps them. Such a run
/// never touches the keychain, where the user's real passwords and keys are.
nonisolated struct FileSecrets: Sendable {
    let file: URL

    private static let lock = NSLock()

    func get(_ name: String) throws -> String? {
        try Self.lock.withLock { try read()[name] }
    }

    func set(_ name: String, _ value: String?) throws {
        try Self.lock.withLock {
            var secrets = try read()
            secrets[name] = value
            try JSONEncoder().encode(secrets).write(to: file, options: .atomic)
        }
    }

    private func read() throws -> [String: String] {
        guard FileManager.default.fileExists(atPath: file.path) else { return [:] }
        return try JSONDecoder().decode([String: String].self, from: Data(contentsOf: file))
    }
}
