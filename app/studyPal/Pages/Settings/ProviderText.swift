import Foundation

/// Names, hints and results for model services. The kind names are the old apps' wording.
nonisolated enum ProviderText {
    /// The kinds the editor offers, in the order it lists them.
    static let editableKinds: [ProviderKind] = [.anthropic, .deepseek, .opencodeGo, .opencode, .openAICompatible]

    /// A kind's name in the editor's picker.
    static func pickerName(_ kind: ProviderKind) -> String {
        switch kind {
        case .anthropic: "Anthropic（Claude）"
        case .deepseek: "DeepSeek"
        case .opencodeGo: "OpenCode Go（订阅）"
        case .opencode: "OpenCode（按量付费）"
        case .openAICompatible: "其他 OpenAI 兼容接口"
        case .other(let value): value
        }
    }

    /// A kind's name in the list of services.
    static func kindName(_ kind: ProviderKind) -> String {
        switch kind {
        case .anthropic: "Anthropic"
        case .deepseek: "DeepSeek"
        case .opencodeGo: "OpenCode Go"
        case .opencode: "OpenCode（按量付费）"
        case .openAICompatible: "OpenAI 兼容"
        case .other(let value): value
        }
    }

    /// The label of the base URL field. Only OpenAI 兼容 has to fill it in.
    static func baseURLLabel(_ kind: ProviderKind) -> String {
        kind == .openAICompatible ? "Base URL" : "Base URL（可不填，默认官方地址）"
    }

    /// The example shown in the empty base URL field.
    static func baseURLHint(_ kind: ProviderKind) -> String {
        switch kind {
        case .anthropic: "https://api.anthropic.com"
        case .openAICompatible: "https://example.com/v1"
        case .deepseek: "https://api.deepseek.com"
        case .opencode: "https://opencode.ai/inference/openai/v1"
        case .opencodeGo: "https://opencode.ai/inference/go/openai/v1"
        case .other: ""
        }
    }

    /// Whether the kind needs a base URL to work.
    static func requiresBaseURL(_ kind: ProviderKind) -> Bool {
        kind == .openAICompatible
    }

    /// What a connection test said: the model and how long it took, or why it failed.
    static func testText(_ result: ConnectionTest) -> String {
        guard result.ok else { return result.error ?? "未知原因" }
        let seconds = String(format: "%.1f", Double(result.latencyMs ?? 0) / 1000)
        let reply = result.reply.flatMap { $0.isEmpty ? nil : "「\($0)」" } ?? ""
        return "连接正常：\(result.model ?? "") 在 \(seconds) 秒内回复\(reply)"
    }

    /// The models a service being edited offers, or why they could not be fetched.
    enum Offer: Equatable {
        case models([String])
        case failed(String)
    }

    static func offerText(_ offer: Offer) -> String {
        switch offer {
        case .models(let models): "已获取 \(models.count) 个可用模型。"
        case .failed(let message): "获取模型列表失败：\(message)"
        }
    }
}

/// A connection test in progress, or its result.
enum ConnectionCheck: Equatable {
    case running
    case finished(ConnectionTest)
}
