import Foundation

/// What the core is told about the app it runs in. Its JSON form is `SPStart`'s argument.
nonisolated struct CoreConfiguration: Encodable, Sendable {
    let databasePath: String
    /// Holds files besides the database, such as the Claude Code status line script.
    let supportDir: String
    let version: String
    /// ISO 8601 instant at which this build was made.
    let builtAt: String
    /// Adds the routes that only make sense on a Mac.
    let desktop: Bool
    /// The running app bundle, which updates replace. Empty on iPhone.
    let appPath: String
}
