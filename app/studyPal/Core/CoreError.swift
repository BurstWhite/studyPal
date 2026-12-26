import Foundation

/// Why a call to the core failed. `localizedDescription` is what the UI shows.
nonisolated enum CoreError: LocalizedError, Hashable, Sendable {
    /// The core is not running, or failed to start. The message is for the user.
    case unavailable(String)
    /// The API answered with an error status. The message comes from its `{error}` body.
    case http(status: Int, message: String)
    /// The response could not be read as the expected type.
    case malformed(String)

    var errorDescription: String? {
        switch self {
        case .unavailable(let message), .malformed(let message): message
        case .http(_, let message): message
        }
    }

    /// The HTTP status of an API error, if this is one.
    var status: Int? {
        if case .http(let status, _) = self { status } else { nil }
    }

    /// Builds the error for a failed response, reading its `{error}` body.
    static func response(status: Int, body: Data) -> CoreError {
        struct Body: Decodable { let error: String? }
        let message = (try? JSONDecoder().decode(Body.self, from: body))?.error
        return .http(status: status, message: message ?? "请求失败（HTTP \(status)）")
    }
}
