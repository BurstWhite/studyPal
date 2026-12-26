import Foundation

/// A provider and one of its models, as chosen in the model picker.
nonisolated struct ModelChoice: Hashable, Sendable {
    let providerId: Int
    let model: String
}

/// The models one provider offers in the picker.
nonisolated struct ModelOption: Identifiable, Sendable {
    let provider: Provider
    let models: [String]
    /// Why the provider's list could not be fetched; `models` is then the last good one.
    let error: String?

    var id: Int { provider.id }
}

/// Which model a chat talks to, and the models the picker offers.
nonisolated enum ChatModels {
    /// Whether a chat's stored history can be replayed to another provider. Every
    /// kind but Anthropic speaks the OpenAI chat-completions format.
    static func sameWireFormat(_ from: ProviderKind?, _ to: ProviderKind) -> Bool {
        guard let from else { return false }
        return (from == .anthropic) == (to == .anthropic)
    }

    /// The model a chat talks to: its own choice, else its provider's default.
    static func currentModel(of chat: ChatSummary, providers: [Provider]) -> String? {
        chat.model ?? providers.first { $0.id == chat.providerId }?.model
    }

    /// The provider and model a chat talks to; nil once its provider has been removed.
    static func currentChoice(of chat: ChatSummary, providers: [Provider]) -> ModelChoice? {
        guard let providerId = chat.providerId, let model = currentModel(of: chat, providers: providers) else {
            return nil
        }
        return ModelChoice(providerId: providerId, model: model)
    }

    /// The model a new chat starts on: the default provider's.
    static func defaultChoice(providers: [Provider]) -> ModelChoice? {
        guard let provider = providers.first(where: \.isDefault) ?? providers.first else { return nil }
        return ModelChoice(providerId: provider.id, model: provider.model)
    }

    /// The model a new chat starts on from the Mac's "新对话": the model of the chat
    /// in view if its provider still exists, else the default.
    static func nextChoice(active: ChatSummary?, providers: [Provider]) -> ModelChoice? {
        if let active, let provider = providers.first(where: { $0.id == active.providerId }) {
            return ModelChoice(providerId: provider.id, model: active.model ?? provider.model)
        }
        return defaultChoice(providers: providers)
    }

    /// Every provider with the models to offer for it. The provider's configured
    /// model and the one in use are always offered, even if the service does not
    /// list them or the list could not be fetched.
    static func options(providers: [Provider], lists: [ModelList]?, value: ModelChoice?) -> [ModelOption] {
        providers.map { provider in
            let list = lists?.first { $0.providerId == provider.id }
            var models = list?.models ?? []
            let extras: [String?] = [
                provider.model,
                value?.providerId == provider.id ? value?.model : nil,
            ]
            for extra in extras {
                if let extra, !extra.isEmpty, !models.contains(extra) {
                    models.insert(extra, at: 0)
                }
            }
            return ModelOption(provider: provider, models: models, error: list?.error)
        }
    }
}

/// What choosing another model does to a chat.
nonisolated enum ModelSwitch: Equatable, Sendable {
    /// The chat already talks to this model.
    case unchanged
    /// Nothing has been said yet, so there is no context to lose.
    case apply
    /// The conversation so far must be considered: it can be kept, or only reset.
    case ask(canKeep: Bool)

    static func plan(
        choice: ModelChoice,
        current: ModelChoice?,
        chatKind: ProviderKind,
        targetKind: ProviderKind?,
        hasMessages: Bool
    ) -> ModelSwitch {
        if choice == current { return .unchanged }
        guard hasMessages else { return .apply }
        return .ask(canKeep: ChatModels.sameWireFormat(targetKind, chatKind))
    }
}
