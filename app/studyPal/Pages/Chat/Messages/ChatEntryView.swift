import SwiftUI

/// One row of a conversation: a message, a tool call, or a batch of pending calls.
struct ChatEntryView: View {
    @Environment(AppModel.self) private var model
    let chatId: Int
    let entry: ChatEntry

    var body: some View {
        switch entry {
        case .item(.user(let text), _):
            UserBubble(text: text)
        case .item(.assistant(let text), _):
            MarkdownView(source: text).equatable()
        case .item(.tool(let tool), _):
            ToolCallRow(tool: tool) { approve in
                model.chats.decide(chatId, callId: tool.id, approve: approve)
            }
        case .batch(let tools, _):
            ToolBatchCard(tools: tools) { approve in
                model.chats.decideAll(chatId, callIds: tools.map(\.id), approve: approve)
            }
        }
    }
}

/// The user's message, on the right in the soft jade colour.
struct UserBubble: View {
    let text: String

    var body: some View {
        HStack {
            Spacer(minLength: 60)
            Text(text)
                .foregroundStyle(Palette.foreground)
                .textSelection(.enabled)
                .padding(.horizontal, 14)
                .padding(.vertical, 9)
                .background(Palette.jadeSoft, in: RoundedRectangle(cornerRadius: 18))
        }
    }
}
