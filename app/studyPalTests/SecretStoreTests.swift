import Foundation
import Security
import Testing
@testable import studyPal

/// Uses the debug keychain service with random item names, and deletes what it writes.
struct SecretStoreTests {
    @Test func storesReadsAndDeletesASecret() throws {
        let store = SecretStore(service: "studyPal-dev")
        let name = "test-\(UUID().uuidString)"
        defer { try? store.delete(name) }

        #expect(try store.get(name) == nil)
        try store.set(name, "密码 secret")
        #expect(try store.get(name) == "密码 secret")
        try store.set(name, "replaced")
        #expect(try store.get(name) == "replaced")
        try store.delete(name)
        #expect(try store.get(name) == nil)
    }

    #if os(iOS)
    /// The item is laid out the way expo-secure-store 58 writes it, from its `query` and `set`.
    @Test func readsAndReplacesWhatTheExpoAppStored() throws {
        let store = SecretStore(service: "studyPal-dev")
        let name = "test-\(UUID().uuidString)"
        let key = Data(name.utf8)
        let item: [String: Any] = [
            kSecClass as String: kSecClassGenericPassword,
            kSecAttrService as String: "studyPal-dev:no-auth",
            kSecAttrGeneric as String: key,
            kSecAttrAccount as String: key,
            kSecValueData as String: Data("旧密码".utf8),
            kSecAttrAccessible as String: kSecAttrAccessibleAfterFirstUnlock,
        ]
        #expect(SecItemAdd(item as CFDictionary, nil) == errSecSuccess)
        defer { try? store.delete(name) }

        #expect(try store.get(name) == "旧密码")
        try store.set(name, "新密码")
        #expect(try store.get(name) == "新密码")
    }
    #endif
}
