import Foundation

/// What differs between the Mac and iPhone apps, and between debug and release builds.
nonisolated enum BuildFlavor {
    static var isMac: Bool {
        #if os(macOS)
        true
        #else
        false
        #endif
    }

    static var isDebug: Bool {
        #if DEBUG
        true
        #else
        false
        #endif
    }

    /// Keychain service for secrets. Debug builds keep their own, so a development
    /// build never reads or overwrites the installed app's secrets.
    static var secretService: String { isDebug ? "studyPal-dev" : "studyPal" }

    /// Title of the calendar studyPal writes into. Each device keeps its own, so
    /// the Mac's and the iPhone's entries can be told apart.
    static var calendarTitle: String {
        if isDebug { return "studyPal（开发）" }
        return isMac ? "studyPal" : "studyPal（iPhone）"
    }
}
