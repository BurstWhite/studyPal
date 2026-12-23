import Foundation

/// The kind of service a provider is. `.openAICompatible` needs a base URL.
nonisolated enum ProviderKind: WireEnum {
    case anthropic, openAICompatible, deepseek, opencode, opencodeGo
    case other(String)

    init(wire: String) {
        switch wire {
        case "anthropic": self = .anthropic
        case "openai-compatible": self = .openAICompatible
        case "deepseek": self = .deepseek
        case "opencode": self = .opencode
        case "opencode-go": self = .opencodeGo
        default: self = .other(wire)
        }
    }

    var wire: String {
        switch self {
        case .anthropic: "anthropic"
        case .openAICompatible: "openai-compatible"
        case .deepseek: "deepseek"
        case .opencode: "opencode"
        case .opencodeGo: "opencode-go"
        case .other(let value): value
        }
    }
}

/// A model service the user configured (`GET /api/providers`).
nonisolated struct Provider: Codable, Hashable, Sendable, Identifiable {
    let id: Int
    let name: String
    let kind: ProviderKind
    /// Empty means the kind's default endpoint.
    let baseUrl: String
    /// The model new chats start on; empty means one is picked from its list.
    let model: String
    let isDefault: Bool
}

/// Body of `POST /api/providers` and `PUT /api/providers/:id`, and of
/// `POST /api/providers/test`. On update an empty `apiKey` keeps the stored key.
nonisolated struct ProviderInput: Encodable, Sendable {
    let name: String
    let kind: ProviderKind
    let baseUrl: String
    let model: String
    let apiKey: String
}

/// Body of `POST /api/providers/models`: the models a service being added offers.
nonisolated struct ProviderModelsRequest: Encodable, Sendable {
    let kind: ProviderKind
    let apiKey: String
    let baseUrl: String
}

/// Models one provider offers, from `GET /api/models`.
nonisolated struct ModelList: Codable, Hashable, Sendable {
    let providerId: Int
    let models: [String]
    /// Why the list could not be fetched; `models` is then the last good one.
    let error: String?
}

/// Result of `POST /api/providers/test` and `POST /api/providers/:id/test`.
nonisolated struct ConnectionTest: Codable, Hashable, Sendable {
    let ok: Bool
    let model: String?
    let reply: String?
    let latencyMs: Int?
    let error: String?
}
