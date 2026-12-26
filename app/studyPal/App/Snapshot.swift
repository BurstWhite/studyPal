#if DEBUG && os(macOS)
import AppKit

/// Saves a picture of the app's frontmost window and quits, for checking the
/// Mac interface from a script: the app may draw its own window where a script
/// would need permission to record the screen.
///
/// `STUDYPAL_SNAPSHOT` is the PNG to write, `STUDYPAL_SNAPSHOT_DELAY` the seconds
/// to wait first, and `STUDYPAL_WINDOW` a window size such as `900x700`.
/// `STUDYPAL_PAGE=settings` opens the settings window.
enum Snapshot {
    static func scheduleIfAsked() {
        let environment = ProcessInfo.processInfo.environment
        guard let path = environment["STUDYPAL_SNAPSHOT"] else { return }
        let delay = environment["STUDYPAL_SNAPSHOT_DELAY"].flatMap(Double.init) ?? 3
        Task {
            try? await Task.sleep(for: .seconds(delay / 2))
            if environment["STUDYPAL_PAGE"] == "settings" { openSettings() }
            resize(to: environment["STUDYPAL_WINDOW"])
            try? await Task.sleep(for: .seconds(delay / 2))
            save(to: path)
            NSApp.terminate(nil)
        }
    }

    private static var window: NSWindow? {
        let visible = NSApp.orderedWindows.filter { $0.isVisible && $0.contentView != nil }
        return visible.first { $0.isSheet } ?? visible.first
    }

    /// Chooses 设置… from the app menu, which is how a user opens the window.
    private static func openSettings() {
        guard let menu = NSApp.mainMenu?.item(at: 0)?.submenu,
              let index = menu.items.firstIndex(where: { $0.keyEquivalent == "," })
        else { return }
        menu.performActionForItem(at: index)
    }

    private static func resize(to size: String?) {
        let parts = (size ?? "").split(separator: "x").compactMap { Double($0) }
        guard parts.count == 2 else { return }
        window?.setContentSize(NSSize(width: parts[0], height: parts[1]))
    }

    private static func save(to path: String) {
        guard let window, let image = composited(window) ?? drawn(window) else { return }
        try? image.representation(using: .png, properties: [:])?.write(to: URL(fileURLWithPath: path))
    }

    /// The window as it is on screen, materials included. The function is no
    /// longer in the SDK, but an app may still use it on its own windows.
    private static func composited(_ window: NSWindow) -> NSBitmapImageRep? {
        typealias Capture = @convention(c) (CGRect, UInt32, UInt32, UInt32) -> Unmanaged<CGImage>?
        guard let symbol = dlsym(UnsafeMutableRawPointer(bitPattern: -2), "CGWindowListCreateImage") else { return nil }
        let includingWindow: UInt32 = 1 << 3, ignoringFrame: UInt32 = 1 << 0
        let capture = unsafeBitCast(symbol, to: Capture.self)
        return capture(.null, includingWindow, UInt32(window.windowNumber), ignoringFrame)
            .map { NSBitmapImageRep(cgImage: $0.takeRetainedValue()) }
    }

    /// The window as its views draw themselves, without materials.
    private static func drawn(_ window: NSWindow) -> NSBitmapImageRep? {
        guard let view = window.contentView?.superview ?? window.contentView,
              let image = view.bitmapImageRepForCachingDisplay(in: view.bounds)
        else { return nil }
        view.cacheDisplay(in: view.bounds, to: image)
        return image
    }
}
#endif
