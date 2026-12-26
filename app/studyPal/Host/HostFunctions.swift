import Foundation

/// Answers the core's calls for system services. The core calls from its own
/// threads and waits for the answer, so nothing here may depend on the main
/// thread being free except `openURL`, which hops to it.
nonisolated enum HostFunctions {
    /// The C entry point. Returns malloc'ed JSON, which the core frees.
    static func handle(name: UnsafePointer<CChar>?, json: UnsafePointer<CChar>?) -> UnsafeMutablePointer<CChar>? {
        // The core's threads have no autorelease pool of their own.
        autoreleasepool {
            let name = name.map { String(cString: $0) } ?? ""
            let body = json.map { Data(String(cString: $0).utf8) } ?? Data()
            return strdup(answer(name: name, body: body))
        }
    }

    /// The JSON reply for one call: the result, or `{"error": message}`.
    static func answer(name: String, body: Data) -> String {
        do {
            switch name {
            case "secret.get":
                let request = try decode(NameRequest.self, body)
                return try encode(OptionalValue(value: try fileSecrets?.get(request.name) ?? keychain?.get(request.name)))
            case "secret.set":
                let request = try decode(SecretWrite.self, body)
                try fileSecrets?.set(request.name, request.value)
                try keychain?.set(request.name, request.value)
                return "{}"
            case "secret.delete":
                let request = try decode(NameRequest.self, body)
                try fileSecrets?.set(request.name, nil)
                try keychain?.delete(request.name)
                return "{}"
            case "calendar":
                let request = try decode(CalendarWire.Request.self, body)
                if DataLocation.isOverridden {
                    // Test data does not belong in the user's calendar.
                    return try encode(CalendarWire.Response(ok: false, code: "denied", error: "测试数据不会写入系统日历"))
                }
                return try encode(CalendarService.shared.apply(request))
            case "openURL":
                let request = try decode(URLRequest.self, body)
                try SystemServices.openURL(request.url)
                return "{}"
            case "proxy":
                let request = try decode(URLRequest.self, body)
                return try encode(OptionalValue(value: ProxyResolver.proxy(for: request.url)))
            default:
                throw HostError("未知的系统服务：\(name)")
            }
        } catch {
            return failure(error)
        }
    }

    /// Where secrets are: in the keychain, or in a file when the app runs on a
    /// throwaway data folder. Exactly one of the two exists.
    private static var fileSecrets: FileSecrets? {
        DataLocation.isOverridden ? FileSecrets(file: DataLocation.current().support.appending(path: "secrets.json")) : nil
    }

    private static var keychain: SecretStore? { DataLocation.isOverridden ? nil : .current }

    private struct NameRequest: Decodable { let name: String }
    private struct SecretWrite: Decodable { let name: String; let value: String }
    private struct URLRequest: Decodable { let url: String }

    /// `{"value": ...}` with null written out, which the core reads as "nothing".
    private struct OptionalValue: Encodable {
        let value: String?

        enum CodingKeys: String, CodingKey { case value }

        func encode(to encoder: any Encoder) throws {
            var container = encoder.container(keyedBy: CodingKeys.self)
            try container.encode(value, forKey: .value)
        }
    }

    private static func decode<Value: Decodable>(_ type: Value.Type, _ body: Data) throws -> Value {
        do {
            return try JSONDecoder().decode(type, from: body)
        } catch {
            throw HostError("系统服务的请求无法识别：\(error.localizedDescription)")
        }
    }

    private static func encode(_ value: some Encodable) throws -> String {
        String(decoding: try JSONEncoder().encode(value), as: UTF8.self)
    }

    private static func failure(_ error: any Error) -> String {
        struct Failure: Encodable { let error: String }
        let message = (error as? HostError)?.message ?? error.localizedDescription
        return (try? encode(Failure(error: message))) ?? "{\"error\":\"系统服务出错了\"}"
    }
}

/// A failure of a system service, with a message for the user.
nonisolated struct HostError: LocalizedError, Sendable {
    let message: String

    init(_ message: String) {
        self.message = message
    }

    var errorDescription: String? { message }
}
