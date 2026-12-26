import Foundation
import Security

/// Passwords and API keys in the keychain. The items are the same ones the old
/// apps wrote, so the ZJU account and model keys carry over after the upgrade.
///
/// - Mac: generic passwords in service `studyPal` (`studyPal-dev` in debug),
///   account = the name, value = UTF-8. This is what Bun.secrets wrote.
/// - iPhone: what expo-secure-store wrote: service `studyPal:no-auth`, with the
///   name as Data in both the account and generic attributes. Older entries
///   used the bare service name, which is still read.
nonisolated struct SecretStore: Sendable {
    /// The store for this build's keychain service.
    static var current: SecretStore { SecretStore(service: BuildFlavor.secretService) }

    /// The keychain service without any suffix.
    let service: String

    func get(_ name: String) throws -> String? {
        for query in readQueries(name) {
            var query = query
            query[kSecReturnData as String] = true
            query[kSecMatchLimitOne as String] = kSecMatchLimitOne
            var result: CFTypeRef?
            let status = SecItemCopyMatching(query as CFDictionary, &result)
            if status == errSecItemNotFound { continue }
            try check(status)
            guard let data = result as? Data else { continue }
            return String(decoding: data, as: UTF8.self)
        }
        return nil
    }

    func set(_ name: String, _ value: String) throws {
        let data = Data(value.utf8)
        var item = writeQuery(name).merging(accessibility) { $1 }
        item[kSecValueData as String] = data
        var status = SecItemAdd(item as CFDictionary, nil)
        if status == errSecDuplicateItem {
            let attributes = accessibility.merging([kSecValueData as String: data]) { $1 }
            status = SecItemUpdate(writeQuery(name) as CFDictionary, attributes as CFDictionary)
        }
        try check(status)
        // Older copies under the other aliases would shadow the new value.
        for query in staleQueries(name) {
            SecItemDelete(query as CFDictionary)
        }
    }

    func delete(_ name: String) throws {
        for query in [writeQuery(name)] + staleQueries(name) {
            let status = SecItemDelete(query as CFDictionary)
            if status != errSecItemNotFound { try check(status) }
        }
    }

    private func check(_ status: OSStatus) throws {
        guard status != errSecSuccess else { return }
        let message = SecCopyErrorMessageString(status, nil) as String? ?? "钥匙串错误 \(status)"
        throw HostError("无法访问钥匙串：\(message)")
    }

    // MARK: Item layout

    /// Where the item for `name` is written.
    private func writeQuery(_ name: String) -> [String: Any] {
        #if os(macOS)
        [kSecClass as String: kSecClassGenericPassword, kSecAttrService as String: service,
         kSecAttrAccount as String: name]
        #else
        identity(name, service: "\(service):no-auth")
        #endif
    }

    /// Where an item for `name` may be found, the preferred place first.
    private func readQueries(_ name: String) -> [[String: Any]] {
        #if os(macOS)
        [writeQuery(name)]
        #else
        [writeQuery(name), identity(name, service: service)]
        #endif
    }

    /// Other places an item for `name` may sit, which a write must clear out.
    private func staleQueries(_ name: String) -> [[String: Any]] {
        #if os(macOS)
        []
        #else
        [identity(name, service: service), identity(name, service: "\(service):auth")]
        #endif
    }

    /// The iPhone's secrets are readable by background work after the first unlock.
    private var accessibility: [String: Any] {
        #if os(macOS)
        [:]
        #else
        [kSecAttrAccessible as String: kSecAttrAccessibleAfterFirstUnlock]
        #endif
    }

    #if !os(macOS)
    private func identity(_ name: String, service: String) -> [String: Any] {
        let key = Data(name.utf8)
        return [kSecClass as String: kSecClassGenericPassword, kSecAttrService as String: service,
                kSecAttrAccount as String: key, kSecAttrGeneric as String: key]
    }
    #endif
}
