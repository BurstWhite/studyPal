import SwiftUI

/// 对话: the conversations, and the one in view. The Mac shows the list beside the
/// conversation; the iPhone pushes a conversation from the list.
struct ChatPage: View {
    @Environment(AppModel.self) private var model
    @State private var chats = Query<[ChatSummary]>()
    @State private var providers = Query<[Provider]>()
    @State private var lists = Query<[ModelList]>()
    @State private var selected: Int?
    @State private var problem: String?
    @State private var creating = false
    @State private var showingProviderEditor = false
    @State private var deletion: ChatSummary?
    @State private var confirmingDeletion = false

    /// What makes a queued message ready to send: it waits, and a model service exists.
    private struct PromptTrigger: Hashable {
        let waiting: Bool
        let ready: Bool
    }

    var body: some View {
        content
            .navigationTitle("对话")
            .toolbar { newChatButton }
            #if os(macOS)
            .pageMenu(PageMenu(newItem: "新对话", canAddItem: canStartChat)) { command in
                if command == .newItem { Task { await startChat(newChatChoice) } }
            }
            #endif
            .task(id: model.revision) { await reload() }
            .onChange(of: PromptTrigger(waiting: model.hasPendingPrompt, ready: defaultChoice != nil), initial: true) { _, _ in
                sendPendingPrompt()
            }
            .sheet(isPresented: $showingProviderEditor) {
                ProviderEditor()
            }
            .confirmation(
                deletion.map { "删除「\($0.title.isEmpty ? "新对话" : $0.title)」？" } ?? "删除对话",
                isPresented: $confirmingDeletion,
                confirmTitle: "删除"
            ) {
                if let chat = deletion {
                    Task { await delete(chat) }
                }
            }
    }

    // MARK: Layout

    @ViewBuilder private var content: some View {
        #if os(macOS)
        HStack(spacing: 0) {
            ChatList(
                chats: chats.value ?? [],
                running: model.chats.runningChatIDs,
                selected: $selected,
                onDelete: requestDeletion,
                header: EmptyView()
            )
            .frame(width: 230)
            Divider()
            VStack(spacing: 0) {
                if let problem {
                    Text(problem)
                        .font(.callout)
                        .foregroundStyle(Palette.destructive)
                        .padding(12)
                }
                detail
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity)
            .background(Palette.background)
        }
        .onChange(of: chats.value?.map(\.id), initial: true) { _, ids in
            // The page opens on the latest conversation, and goes to it when the one in view is deleted.
            if selected == nil, !creating, !model.hasPendingPrompt { selected = ids?.first }
        }
        .onDeleteCommand {
            if let chat = activeChat, !model.chats.isRunning(chat.id) { requestDeletion(chat) }
        }
        #else
        ChatList(
            chats: chats.value ?? [],
            running: model.chats.runningChatIDs,
            selected: $selected,
            onDelete: requestDeletion,
            header: listHeader
        )
        .navigationDestination(item: $selected) { id in
            conversation(for: id)
        }
        #endif
    }

    /// Whether 新对话 can start now: no chat is being created, a model is chosen, and no sheet is open.
    private var canStartChat: Bool {
        !creating && newChatChoice != nil && !showingProviderEditor && !confirmingDeletion
    }

    /// The conversation in view on the Mac.
    @ViewBuilder private var detail: some View {
        if providers.value?.isEmpty == true {
            NoProviderView { showingProviderEditor = true }
        } else if let id = selected {
            conversation(for: id)
        } else if let error = providers.error ?? chats.error {
            InlineError(message: "无法读取数据：\(error)") {
                Task { await reload() }
            }
            .padding()
        } else if providers.value != nil {
            EmptyState(title: "还没有打开的对话", message: "点工具栏的「新对话」开始。", systemImage: "bubble.left.and.bubble.right")
        } else {
            LoadingView()
        }
    }

    /// Above the iPhone's list: the notice when there is no model service, or the
    /// suggestions when there is no conversation yet.
    @ViewBuilder private var listHeader: some View {
        if let problem {
            Text(problem)
                .font(.callout)
                .foregroundStyle(Palette.destructive)
        }
        if providers.value?.isEmpty == true {
            Section {
                NoProviderView { showingProviderEditor = true }
                    .listRowBackground(Color.clear)
            }
        } else if providers.value != nil, chats.value?.isEmpty == true {
            Section {
                Text("可以问「这周还有哪些作业没交」，或者让它「把数据结构实验拆成几个学习块排进这周」。")
                    .font(.callout)
                    .foregroundStyle(Palette.mutedText)
                    .multilineTextAlignment(.center)
                    .frame(maxWidth: .infinity)
            }
        }
    }

    @ViewBuilder private func conversation(for id: Int) -> some View {
        if let providers = providers.value {
            ConversationView(
                chatId: id,
                providers: providers,
                lists: lists.value,
                onStartChat: { choice in Task { await startChat(choice) } }
            )
            .id(id)
        } else {
            LoadingView()
        }
    }

    private var newChatButton: some ToolbarContent {
        ToolbarItem(placement: .primaryAction) {
            Button {
                Task { await startChat(newChatChoice) }
            } label: {
                Label("新对话", systemImage: "square.and.pencil")
            }
            .disabled(creating || newChatChoice == nil)
        }
    }

    // MARK: Derived state

    private var activeChat: ChatSummary? {
        guard let selected else { return nil }
        return chats.value?.first { $0.id == selected }
    }

    private var defaultChoice: ModelChoice? {
        ChatModels.defaultChoice(providers: providers.value ?? [])
    }

    /// The Mac starts a chat on the model of the chat in view; the iPhone on the default.
    private var newChatChoice: ModelChoice? {
        #if os(macOS)
        ChatModels.nextChoice(active: activeChat, providers: providers.value ?? [])
        #else
        defaultChoice
        #endif
    }

    // MARK: Actions

    /// Loads the list, the model services and the model lists together. What is on
    /// screen stays until the new answers arrive.
    private func reload() async {
        async let loadedChats: Void = chats.load("/api/chats", from: model.core)
        async let loadedProviders: Void = providers.load("/api/providers", from: model.core)
        async let loadedLists: Void = lists.load("/api/models", from: model.core)
        _ = await (loadedChats, loadedProviders, loadedLists)
    }

    /// Starts a new conversation on the choice and opens it.
    private func startChat(_ choice: ModelChoice?) async {
        guard let choice, !creating else { return }
        creating = true
        defer { creating = false }
        problem = nil
        do {
            let created: CreatedChat = try await model.core.post(
                "/api/chats",
                body: NewChat(providerId: choice.providerId, model: choice.model)
            )
            selected = created.id
            model.changed()
        } catch {
            problem = error.localizedDescription
        }
    }

    /// A message another page queued starts a new conversation and is sent at once,
    /// with the default model, whether or not this page was on screen. The work runs
    /// on its own task: taking the message changes the trigger, which must not cancel it.
    private func sendPendingPrompt() {
        guard model.hasPendingPrompt, let choice = defaultChoice, let text = model.takePendingPrompt() else { return }
        Task { await startChatAndSend(choice, text) }
    }

    private func startChatAndSend(_ choice: ModelChoice, _ text: String) async {
        creating = true
        defer { creating = false }
        do {
            let created: CreatedChat = try await model.core.post(
                "/api/chats",
                body: NewChat(providerId: choice.providerId, model: choice.model)
            )
            selected = created.id
            model.changed()
            model.chats.send(text, to: created.id)
        } catch {
            problem = error.localizedDescription
        }
    }

    private func requestDeletion(_ chat: ChatSummary) {
        deletion = chat
        confirmingDeletion = true
    }

    private func delete(_ chat: ChatSummary) async {
        problem = nil
        do {
            let _: Acknowledgement = try await model.core.delete("/api/chats/\(chat.id)")
            model.chats.forget(chat.id)
            if selected == chat.id { selected = nil }
            model.changed()
        } catch {
            problem = error.localizedDescription
        }
    }
}
