import SwiftUI

/// What the model service editor is open for.
enum ProviderEditing: Identifiable {
    case new
    case existing(Provider)

    var provider: Provider? {
        if case .existing(let provider) = self { provider } else { nil }
    }

    var id: Int { provider?.id ?? 0 }
}

/// The 模型服务 section: the services with their actions. The page that shows it loads
/// `providers`, reloads it, and shows the editor for `editing`. The sheet is the page's
/// because SwiftUI gives a modifier on a section to each of its rows, and rows that all
/// present the same sheet get in each other's way.
struct ProviderSection: View {
    @Environment(AppModel.self) private var model
    let providers: Query<[Provider]>
    @Binding var editing: ProviderEditing?

    @State private var checks: [Int: ConnectionCheck] = [:]
    @State private var problem: String?
    @State private var working = false
    @State private var deleting: Provider?

    var body: some View {
        Section {
            if let list = providers.value {
                if list.isEmpty {
                    Text("还没有模型服务。").foregroundStyle(Palette.mutedText)
                }
                ForEach(list) { provider in
                    row(provider)
                }
            } else if let error = providers.error {
                Text("无法读取模型服务：\(error)").foregroundStyle(Palette.destructive)
            } else {
                HStack {
                    Spacer()
                    ProgressView()
                    Spacer()
                }
            }
            if let problem {
                Text(problem).foregroundStyle(Palette.destructive)
            }
            Button {
                editing = .new
            } label: {
                Label("添加", systemImage: "plus")
            }
        } header: {
            Text("模型服务")
        } footer: {
            Text(footer)
        }
    }

    private var footer: String {
        #if os(macOS)
        "「对话」使用这里添加的模型服务。API key 只保存在本机的系统钥匙串里，请求直接从本机发往你填写的地址。"
        #else
        "「对话」使用这里添加的模型服务。API key 只保存在这台手机的钥匙串里，请求直接从手机发往你填写的地址。"
        #endif
    }

    private func row(_ provider: Provider) -> some View {
        VStack(alignment: .leading, spacing: 6) {
            Button {
                editing = .existing(provider)
            } label: {
                VStack(alignment: .leading, spacing: 2) {
                    HStack(spacing: 6) {
                        Text(provider.name).font(.headline)
                        if provider.isDefault {
                            Tag("默认", tone: .jade)
                        }
                    }
                    Text(subtitle(provider))
                        .font(.caption)
                        .foregroundStyle(Palette.mutedText)
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)
            if let check = checks[provider.id] {
                checkText(check)
            }
            #if os(macOS)
            HStack(spacing: 8) {
                actions(provider)
            }
            #endif
        }
        .contextMenu {
            actions(provider)
        }
        .confirmation("删除「\(provider.name)」？", isPresented: confirmingDelete(of: provider), message: "API key 也会从钥匙串里删除。", confirmTitle: "删除") {
            change {
                let _: Acknowledgement = try await model.core.delete("/api/providers/\(provider.id)")
            }
        }
        #if os(iOS)
        .swipeActions(edge: .trailing, allowsFullSwipe: false) {
            Button {
                deleting = provider
            } label: {
                Label("删除", systemImage: "trash")
            }
            .tint(Palette.destructive)
            if !provider.isDefault {
                Button {
                    change {
                        let _: Acknowledgement = try await model.core.post("/api/providers/\(provider.id)/default")
                    }
                } label: {
                    Label("设为默认", systemImage: "star")
                }
            }
        }
        #endif
    }

    @ViewBuilder
    private func actions(_ provider: Provider) -> some View {
        Button("测试") {
            Task { await test(provider) }
        }
        .disabled(checks[provider.id] == .running)
        if !provider.isDefault {
            Button("设为默认") {
                change {
                    let _: Acknowledgement = try await model.core.post("/api/providers/\(provider.id)/default")
                }
            }
        }
        Button("编辑") {
            editing = .existing(provider)
        }
        Button("删除", role: .destructive) {
            deleting = provider
        }
    }

    private func confirmingDelete(of provider: Provider) -> Binding<Bool> {
        Binding(get: { deleting?.id == provider.id }, set: { if !$0 { deleting = nil } })
    }

    @ViewBuilder
    private func checkText(_ check: ConnectionCheck) -> some View {
        switch check {
        case .running:
            Label {
                Text("正在发送测试消息…")
            } icon: {
                ProgressView().controlSize(.small)
            }
            .font(.caption)
            .foregroundStyle(Palette.mutedText)
        case .finished(let result):
            Text(ProviderText.testText(result))
                .font(.caption)
                .foregroundStyle(result.ok ? Palette.jade : Palette.destructive)
                .textSelection(.enabled)
        }
    }

    private func subtitle(_ provider: Provider) -> String {
        var parts = [ProviderText.kindName(provider.kind)]
        if !provider.model.isEmpty { parts.append(provider.model) }
        if !provider.baseUrl.isEmpty { parts.append(provider.baseUrl) }
        return parts.joined(separator: " · ")
    }

    private func test(_ provider: Provider) async {
        checks[provider.id] = .running
        let result: ConnectionTest
        do {
            result = try await model.core.post("/api/providers/\(provider.id)/test")
        } catch {
            result = ConnectionTest(ok: false, model: nil, reply: nil, latencyMs: nil, error: error.localizedDescription)
        }
        checks[provider.id] = .finished(result)
    }

    /// Runs one change to the services. The page reloads them after a change that worked.
    private func change(_ action: @escaping @MainActor () async throws -> Void) {
        guard !working else { return }
        working = true
        problem = nil
        Task {
            do {
                try await action()
                model.changed()
            } catch {
                problem = error.localizedDescription
            }
            working = false
        }
    }
}
