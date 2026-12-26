import SwiftUI

/// One conversation: its messages, the question when the model changes, and the
/// message box. A reply keeps streaming here, or on another page, from `model.chats`.
struct ConversationView: View {
    @Environment(AppModel.self) private var model
    let chatId: Int
    let providers: [Provider]
    let lists: [ModelList]?
    /// Starts a new chat on the given model, leaving this one as it is.
    let onStartChat: (ModelChoice) -> Void

    @State private var detail = Query<ChatDetail>()
    @State private var chat: ChatSummary?
    @State private var draft = ""
    @State private var pendingSwitch: PendingSwitch?
    @State private var switching = false
    @State private var sendCount = 0

    private let bottomID = "conversation-bottom"

    private var state: LiveChatState {
        model.chats.state(of: chatId)
    }

    var body: some View {
        ScrollViewReader { proxy in
            ScrollView {
                transcript
            }
            // Stays at the bottom as a reply grows, until the user scrolls up.
            .defaultScrollAnchor(.bottom)
            .onChange(of: sendCount) { _, _ in
                withAnimation { proxy.scrollTo(bottomID, anchor: .bottom) }
            }
        }
        .safeAreaInset(edge: .bottom, spacing: 0) {
            bottomBar
        }
        .background(Palette.background)
        #if os(iOS)
        .scrollDismissesKeyboard(.interactively)
        .navigationTitle(chat.map { $0.title.isEmpty ? "新对话" : $0.title } ?? "新对话")
        .navigationBarTitleDisplayMode(.inline)
        .confirmationDialog(
            pendingSwitch.map { "切换到 \($0.choice.model)" } ?? "",
            isPresented: switchDialogPresented,
            titleVisibility: .visible
        ) {
            if let pending = pendingSwitch {
                Button("重置上下文并切换") { reset(pending.choice) }
                if pending.canKeep {
                    Button("保留上下文切换") { pendingSwitch = nil; Task { await apply(pending.choice) } }
                }
                Button("取消", role: .cancel) { pendingSwitch = nil }
            }
        } message: {
            if let pending = pendingSwitch {
                Text(SwitchExplanation.text(canKeep: pending.canKeep))
            }
        }
        #endif
        .task(id: model.revision) { await loadDetail() }
        .onChange(of: state.returnedDraft) { _, returned in
            restoreDraft(returned)
        }
    }

    // MARK: Transcript

    private var transcript: some View {
        VStack(alignment: .leading, spacing: 14) {
            if let error = detail.error {
                InlineError(message: "无法读取对话：\(error)") {
                    Task { await loadDetail() }
                }
            }
            if chat == nil && detail.error == nil {
                LoadingView()
                    .frame(maxWidth: .infinity, minHeight: 240)
            }
            if chat != nil && state.items.isEmpty {
                Text("可以问「这周还有哪些作业没交」，或者让它「把数据结构实验拆成几个学习块排进这周」。")
                    .font(.callout)
                    .foregroundStyle(Palette.mutedText)
                    .multilineTextAlignment(.center)
                    .frame(maxWidth: .infinity)
                    .padding(.vertical, 40)
            }
            ForEach(ToolBatches.group(state.items)) { entry in
                ChatEntryView(chatId: chatId, entry: entry)
            }
            if ChatWaiting.isWaitingForReply(items: state.items, running: state.running, thinking: state.thinking) {
                ThinkingDots()
            }
            Color.clear
                .frame(height: 1)
                .id(bottomID)
        }
        .padding(.horizontal, BuildFlavor.isMac ? 24 : 16)
        .padding(.vertical, 20)
        .frame(maxWidth: 760)
        .frame(maxWidth: .infinity)
    }

    // MARK: Bottom bar

    private var bottomBar: some View {
        VStack(alignment: .leading, spacing: 10) {
            if let problem = state.problem {
                Text(problem)
                    .font(.callout)
                    .foregroundStyle(Palette.destructive)
                    .frame(maxWidth: .infinity, alignment: .leading)
            }
            if let chat {
                #if os(macOS)
                if let pending = pendingSwitch {
                    SwitchPrompt(
                        from: ChatModels.currentChoice(of: chat, providers: providers).map(\.model),
                        pending: pending,
                        onReset: { reset(pending.choice) },
                        onKeep: { pendingSwitch = nil; Task { await apply(pending.choice) } },
                        onCancel: { pendingSwitch = nil }
                    )
                }
                #endif
                if chat.providerId == nil {
                    unavailableRow
                } else {
                    ComposerBox(
                        draft: $draft,
                        running: state.running,
                        onSend: send,
                        onStop: { model.chats.stop(chatId) },
                        menu: modelMenu(for: chat)
                    )
                }
            }
        }
        .padding(.horizontal, BuildFlavor.isMac ? 24 : 16)
        .padding(.top, 8)
        .padding(.bottom, 12)
        .frame(maxWidth: 760)
        .frame(maxWidth: .infinity)
        .background(Palette.background)
    }

    /// A conversation whose provider was removed can be read, and continued on another model.
    private var unavailableRow: some View {
        HStack(spacing: 10) {
            Text(unavailableText)
                .font(.callout)
                .foregroundStyle(Palette.mutedText)
                .frame(maxWidth: .infinity, alignment: .leading)
            if !providers.isEmpty {
                modelMenu(for: chat)
            }
        }
    }

    private var unavailableText: String {
        #if os(macOS)
        "这段对话使用的模型服务已被删除，只能查看。请新建对话，或在右边换一个模型继续。"
        #else
        "这段对话使用的模型服务已被删除，只能查看。可以换一个模型继续。"
        #endif
    }

    private func modelMenu(for chat: ChatSummary?) -> ModelMenu {
        ModelMenu(
            providers: providers,
            lists: lists,
            value: pendingSwitch?.choice ?? chat.flatMap { ChatModels.currentChoice(of: $0, providers: providers) },
            disabled: chat == nil || state.running || switching,
            onChoose: choose
        )
    }

    private var switchDialogPresented: Binding<Bool> {
        Binding(
            get: { pendingSwitch != nil },
            set: { if !$0 { pendingSwitch = nil } }
        )
    }

    // MARK: Actions

    /// Loads the stored conversation the first time, and again whenever data changed,
    /// so the chat's provider and model stay current. What is on screen is kept meanwhile.
    private func loadDetail() async {
        await detail.load("/api/chats/\(chatId)", from: model.core)
        guard let loaded = detail.value else { return }
        model.chats.showStored(chatId, items: loaded.items)
        chat = loaded.chat
    }

    private func send() {
        let text = draft.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !text.isEmpty, !state.running else { return }
        draft = ""
        sendCount += 1
        model.chats.send(text, to: chatId)
    }

    private func restoreDraft(_ returned: String?) {
        guard let returned else { return }
        draft = returned
        model.chats.takeReturnedDraft(chatId)
    }

    private func choose(_ choice: ModelChoice) {
        guard let chat, !switching else { return }
        let target = providers.first { $0.id == choice.providerId }?.kind
        let plan = ModelSwitch.plan(
            choice: choice,
            current: ChatModels.currentChoice(of: chat, providers: providers),
            chatKind: chat.kind,
            targetKind: target,
            hasMessages: !state.items.isEmpty
        )
        switch plan {
        case .unchanged:
            break
        case .apply:
            Task { await apply(choice) }
        case .ask(let canKeep):
            pendingSwitch = PendingSwitch(choice: choice, canKeep: canKeep)
        }
    }

    /// Makes the chat talk to another provider or model from now on.
    private func apply(_ choice: ModelChoice) async {
        guard !switching else { return }
        switching = true
        defer { switching = false }
        model.chats.setProblem(chatId, nil)
        do {
            let updated: UpdatedChat = try await model.core.patch(
                "/api/chats/\(chatId)",
                body: ChatModelChange(providerId: choice.providerId, model: choice.model)
            )
            chat = updated.chat
            model.changed()
        } catch {
            model.chats.setProblem(chatId, error.localizedDescription)
        }
    }

    private func reset(_ choice: ModelChoice) {
        pendingSwitch = nil
        onStartChat(choice)
    }
}
