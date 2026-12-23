#if os(macOS)
import AppKit

/// Closing the window quits the app, as the desktop app always did: the core
/// runs inside it, so nothing is left behind.
final class AppDelegate: NSObject, NSApplicationDelegate {
    #if DEBUG
    func applicationDidFinishLaunching(_ notification: Notification) {
        Snapshot.scheduleIfAsked()
    }
    #endif

    func applicationShouldTerminateAfterLastWindowClosed(_ sender: NSApplication) -> Bool {
        true
    }
}
#endif
