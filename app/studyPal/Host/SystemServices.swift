import Foundation
#if os(macOS)
import AppKit
#else
import UIKit
#endif

/// Services the core asks the app to perform on its behalf.
nonisolated enum SystemServices {
    /// Opens a page in the default browser. The request is made on the main thread.
    static func openURL(_ text: String) throws {
        guard let url = URL(string: text) else { throw HostError("无法打开浏览器") }
        #if os(macOS)
        let opened = DispatchQueue.main.sync {
            MainActor.assumeIsolated { NSWorkspace.shared.open(url) }
        }
        guard opened else { throw HostError("无法打开浏览器") }
        #else
        DispatchQueue.main.async {
            MainActor.assumeIsolated { UIApplication.shared.open(url, options: [:], completionHandler: nil) }
        }
        #endif
    }
}
