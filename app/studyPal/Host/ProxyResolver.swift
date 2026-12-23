import CoreFoundation
import Foundation

/// The system's proxy for a URL, for the core's HTTP client.
nonisolated enum ProxyResolver {
    /// How long a proxy auto-configuration script may take before it is ignored.
    private static let scriptTimeout: TimeInterval = 3

    /// `http://host:port` or `socks5://host:port`, or nil for a direct connection.
    static func proxy(for url: String) -> String? {
        guard let target = URL(string: url),
              let settings = CFNetworkCopySystemProxySettings()?.takeRetainedValue(),
              let proxies = CFNetworkCopyProxiesForURL(target as CFURL, settings).takeRetainedValue() as? [[String: Any]]
        else { return nil }
        for proxy in proxies {
            if let script = proxy[kCFProxyAutoConfigurationURLKey as String] as? URL {
                // The script's answers are proxies of the other kinds, so no
                // script answer is read again.
                if let answers = runScript(script, for: target) {
                    if let found = answers.lazy.compactMap(address).first { return found }
                }
                continue
            }
            if let found = address(proxy) { return found }
            if proxy[kCFProxyTypeKey as String] as? String == (kCFProxyTypeNone as String) { return nil }
        }
        return nil
    }

    private static func address(_ proxy: [String: Any]) -> String? {
        let type = proxy[kCFProxyTypeKey as String] as? String
        guard let host = proxy[kCFProxyHostNameKey as String] as? String,
              let port = proxy[kCFProxyPortNumberKey as String] as? Int
        else { return nil }
        if type == (kCFProxyTypeHTTP as String) || type == (kCFProxyTypeHTTPS as String) {
            return "http://\(host):\(port)"
        }
        if type == (kCFProxyTypeSOCKS as String) {
            return "socks5://\(host):\(port)"
        }
        return nil
    }

    /// Runs a proxy auto-configuration script on this thread, waiting for its
    /// answer for at most `scriptTimeout`.
    private static func runScript(_ script: URL, for target: URL) -> [[String: Any]]? {
        final class Answer { var proxies: [[String: Any]]?; var done = false }
        let answer = Answer()
        var context = CFStreamClientContext(
            version: 0, info: Unmanaged.passUnretained(answer).toOpaque(),
            retain: nil, release: nil, copyDescription: nil)
        let callback: CFProxyAutoConfigurationResultCallback = { info, proxies, _ in
            let answer = Unmanaged<Answer>.fromOpaque(info).takeUnretainedValue()
            answer.proxies = proxies as? [[String: Any]]
            answer.done = true
        }
        let source = CFNetworkExecuteProxyAutoConfigurationURL(script as CFURL, target as CFURL, callback, &context)
        let runLoop = CFRunLoopGetCurrent()
        CFRunLoopAddSource(runLoop, source, .defaultMode)
        let deadline = Date().addingTimeInterval(scriptTimeout)
        while !answer.done, Date() < deadline {
            CFRunLoopRunInMode(.defaultMode, 0.2, true)
        }
        CFRunLoopRemoveSource(runLoop, source, .defaultMode)
        CFRunLoopSourceInvalidate(source)
        return answer.proxies
    }
}
