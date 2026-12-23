import Foundation
import StudyPalCore

/// Starts studyPal's core in this process. It runs once, before the first request.
@MainActor
enum CoreRuntime {
    private static var started = false

    static func start() throws {
        guard !started else { return }
        let location = try DataLocation.prepare()
        let configuration = CoreConfiguration(
            databasePath: location.database.path,
            supportDir: location.support.path,
            version: AppInfo.version,
            builtAt: AppInfo.builtAt,
            desktop: BuildFlavor.isMac,
            appPath: BuildFlavor.isMac ? Bundle.main.bundlePath : "")
        let json = String(decoding: try JSONEncoder().encode(configuration), as: UTF8.self)
        if let failure = SPStart(json, hostFunction) {
            let message = String(cString: failure)
            free(failure)
            throw CoreError.unavailable(message)
        }
        started = true
    }
}

/// Answers the core's requests for system services. Must not capture, as a C function pointer.
nonisolated private let hostFunction: SPHostFunction = { name, json in
    HostFunctions.handle(name: name, json: json)
}
