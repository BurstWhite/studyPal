import SwiftUI

/// One assignment in full: when it is due, its description and attachments, and
/// what can be done with it. The Mac shows it in the inspector, the iPhone pushes it.
struct AssignmentDetail: View {
    let item: Assignment
    let now: Date
    let writes: DeadlineActions
    /// Called after the assignment was deleted, so the page can leave it.
    let onDeleted: () -> Void

    @Environment(AppModel.self) private var model
    @State private var confirmingDelete = false

    var body: some View {
        Form {
            Section {
                Text(item.title)
                    .font(.title3.weight(.semibold))
                    .fixedSize(horizontal: false, vertical: true)
                LabeledContent("课程", value: item.course ?? "未归类")
                LabeledContent("截止", value: dueText)
                LabeledContent("状态", value: statusText)
                if let due = item.dueAt.flatMap(Dates.parse), item.status == .open {
                    LabeledContent("剩余") {
                        Tag(Deadlines.remaining(until: due, now: now).text, tone: Deadlines.tone(for: due, now: now))
                    }
                }
            }
            Section {
                Text(item.description ?? "老师没有写作业说明。")
                    .foregroundStyle(item.description == nil ? Palette.mutedText : Palette.foreground)
                    .textSelection(.enabled)
            } header: {
                Text("作业说明")
            }
            if !item.attachments.isEmpty {
                Section {
                    ForEach(item.attachments, id: \.self) { name in
                        Text(name)
                            .textSelection(.enabled)
                    }
                } header: {
                    Text("附件")
                }
            }
            Section {
                ForEach(commands.filter { $0 != .delete }) { command in
                    Button {
                        Task { await writes.perform(command, on: item, model: model) }
                    } label: {
                        Label(command.title, systemImage: command.systemImage)
                    }
                }
                if commands.contains(.delete) {
                    Button(role: .destructive) {
                        confirmingDelete = true
                    } label: {
                        Label(DeadlineCommand.delete.title, systemImage: DeadlineCommand.delete.systemImage)
                            .foregroundStyle(Palette.destructive)
                    }
                }
            }
            if let problem = writes.problem {
                Section {
                    Text(problem)
                        .foregroundStyle(Palette.destructive)
                }
            }
        }
        .formStyle(.grouped)
        #if os(iOS)
        .pageBackground()
        #endif
        .confirmation("删除这项作业？", isPresented: $confirmingDelete, message: "删除后不能恢复。", confirmTitle: "删除") {
            Task {
                if await writes.perform(.delete, on: item, model: model) { onDeleted() }
            }
        }
    }

    private var commands: [DeadlineCommand] {
        DeadlineCommand.available(for: item)
    }

    private var dueText: String {
        item.dueAt.flatMap(Dates.parse).map(Dates.shortDueLabel) ?? "没有截止时间"
    }

    private var statusText: String {
        switch item.status {
        case .open: "待完成"
        case .done: "已完成"
        case .dismissed: "已忽略"
        case .other(let value): value
        }
    }
}
