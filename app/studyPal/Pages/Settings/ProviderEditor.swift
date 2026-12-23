import SwiftUI

/// The sheet that adds a model service, or changes one when `provider` is given.
/// The chat page opens it without a provider when there is no service yet.
struct ProviderEditor: View {
    @Environment(AppModel.self) private var model
    @Environment(\.dismiss) private var dismiss

    private let provider: Provider?
    @State private var kind: ProviderKind
    @State private var name: String
    @State private var baseURL: String
    @State private var modelName: String
    @State private var apiKey = ""
    @State private var offer: ProviderText.Offer?
    @State private var check: ConnectionCheck?
    @State private var saving = false
    @State private var problem: String?

    /// Keys what the model suggestions depend on; changing one asks the service again.
    private struct SuggestionKey: Hashable {
        let kind: ProviderKind
        let baseURL: String
        let apiKey: String
    }

    init(provider: Provider? = nil) {
        self.provider = provider
        _kind = State(initialValue: provider?.kind ?? .anthropic)
        _name = State(initialValue: provider?.name ?? "")
        _baseURL = State(initialValue: provider?.baseUrl ?? "")
        _modelName = State(initialValue: provider?.model ?? "")
    }

    var body: some View {
        NavigationStack {
            Form {
                Section {
                    Picker("类型", selection: $kind) {
                        ForEach(ProviderText.editableKinds, id: \.self) { option in
                            Text(ProviderText.pickerName(option)).tag(option)
                        }
                    }
                    SecureField("API key", text: $apiKey, prompt: provider == nil ? nil : Text("留空则保留已保存的 key"))
                        .plainInput()
                } footer: {
                    Text(keyFooter)
                }

                Section {
                    TextField(ProviderText.baseURLLabel(kind), text: $baseURL, prompt: Text(ProviderText.baseURLHint(kind)))
                        .plainInput()
                    TextField("显示名称（可不填）", text: $name)
                    modelField
                } footer: {
                    offerLine
                }

                Section {
                    Button {
                        Task { await runTest() }
                    } label: {
                        Label("测试连接", systemImage: "powerplug")
                    }
                    .disabled(!canTest)
                    if let check {
                        checkLine(check)
                    }
                } footer: {
                    if provider != nil, Self.trim(apiKey).isEmpty, !matchesSaved {
                        Text("改动要先保存，或重新填写 API key，才能测试。")
                    }
                }

                if let problem {
                    Section {
                        Text(problem).foregroundStyle(Palette.destructive)
                    }
                }
            }
            .formStyle(.grouped)
            #if os(macOS)
            .frame(minHeight: 500)
            #endif
            .editorSheet(provider == nil ? "添加模型服务" : "编辑模型服务")
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("取消") { dismiss() }
                        .disabled(saving)
                }
                ToolbarItem(placement: .confirmationAction) {
                    Button(provider == nil ? "添加" : "保存") {
                        Task { await save() }
                    }
                    .disabled(!canSave)
                }
            }
            .interactiveDismissDisabled(saving)
            .onChange(of: kind) { _, _ in check = nil }
            .onChange(of: baseURL) { _, _ in check = nil }
            .onChange(of: apiKey) { _, _ in check = nil }
            .task(id: SuggestionKey(kind: kind, baseURL: baseURL, apiKey: apiKey)) {
                await suggestModels()
            }
        }
    }

    private var keyFooter: String {
        let kept = provider == nil ? "" : "留空则保留已保存的 key。"
        #if os(macOS)
        return "API key 只保存在本机的系统钥匙串里，请求直接从本机发往你填写的地址。" + kept
        #else
        return "API key 只保存在这台手机的钥匙串里，请求直接从手机发往你填写的地址。" + kept
        #endif
    }

    private var suggestions: [String] {
        if case .models(let models)? = offer { return models }
        return []
    }

    private var modelField: some View {
        HStack {
            TextField("模型（可不填）", text: $modelName)
                .plainInput()
            if !suggestions.isEmpty {
                Menu {
                    ForEach(suggestions, id: \.self) { item in
                        Button(item) { modelName = item }
                    }
                } label: {
                    Image(systemName: "list.bullet")
                }
                .accessibilityLabel("选择模型")
            }
        }
    }

    @ViewBuilder
    private var offerLine: some View {
        if let offer {
            switch offer {
            case .models:
                Text(ProviderText.offerText(offer))
            case .failed:
                Text(ProviderText.offerText(offer)).foregroundStyle(Palette.destructive)
            }
        }
    }

    @ViewBuilder
    private func checkLine(_ check: ConnectionCheck) -> some View {
        switch check {
        case .running:
            Label {
                Text("正在发送测试消息…")
            } icon: {
                ProgressView().controlSize(.small)
            }
            .foregroundStyle(Palette.mutedText)
        case .finished(let result):
            Text(ProviderText.testText(result))
                .foregroundStyle(result.ok ? Palette.jade : Palette.destructive)
                .textSelection(.enabled)
        }
    }

    /// With a key in the form, the form is tested. Without one, only the saved service can
    /// be, so that must be what the form shows.
    private var canTest: Bool {
        guard !saving, check != .running else { return false }
        return !Self.trim(apiKey).isEmpty || matchesSaved
    }

    private var matchesSaved: Bool {
        guard let provider else { return false }
        return kind == provider.kind && Self.trim(baseURL) == provider.baseUrl && Self.trim(modelName) == provider.model
    }

    private var canSave: Bool {
        let hasKey = provider != nil || !Self.trim(apiKey).isEmpty
        let hasBaseURL = !ProviderText.requiresBaseURL(kind) || !Self.trim(baseURL).isEmpty
        return !saving && hasKey && hasBaseURL
    }

    /// What the form describes, as the API takes it. An empty key keeps the stored one on update.
    private var draft: ProviderInput {
        ProviderInput(
            name: Self.trim(name),
            kind: kind,
            baseUrl: Self.trim(baseURL),
            model: Self.trim(modelName),
            apiKey: Self.trim(apiKey))
    }

    /// Asks the service which models it offers, once the key (and address, when needed) is filled in.
    /// Waits for typing to pause first; a newer change cancels this request.
    private func suggestModels() async {
        let key = Self.trim(apiKey)
        let address = Self.trim(baseURL)
        offer = nil
        guard !key.isEmpty, !(ProviderText.requiresBaseURL(kind) && address.isEmpty) else { return }
        try? await Task.sleep(for: .milliseconds(600))
        guard !Task.isCancelled else { return }
        do {
            let models: [String] = try await model.core.post(
                "/api/providers/models",
                body: ProviderModelsRequest(kind: kind, apiKey: key, baseUrl: address))
            guard !Task.isCancelled else { return }
            offer = .models(models)
        } catch {
            guard !Task.isCancelled else { return }
            offer = .failed(error.localizedDescription)
        }
    }

    /// Sends one short message. With no new key typed, a saved service is tested with its saved settings.
    private func runTest() async {
        check = .running
        let result: ConnectionTest
        do {
            if let provider, Self.trim(apiKey).isEmpty {
                result = try await model.core.post("/api/providers/\(provider.id)/test")
            } else {
                result = try await model.core.post("/api/providers/test", body: draft)
            }
        } catch {
            result = ConnectionTest(ok: false, model: nil, reply: nil, latencyMs: nil, error: error.localizedDescription)
        }
        check = .finished(result)
    }

    /// Saves the service. The sheet closes only once the core has accepted it; on a failure
    /// the typed values stay, so the user can correct them.
    private func save() async {
        saving = true
        problem = nil
        defer { saving = false }
        do {
            if let provider {
                let _: Acknowledgement = try await model.core.put("/api/providers/\(provider.id)", body: draft)
            } else {
                let _: Acknowledgement = try await model.core.post("/api/providers", body: draft)
            }
        } catch {
            problem = error.localizedDescription
            return
        }
        apiKey = ""
        model.changed()
        dismiss()
    }

    private static func trim(_ text: String) -> String {
        text.trimmingCharacters(in: .whitespacesAndNewlines)
    }
}
