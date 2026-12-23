import SwiftUI

/// The study block sheet: mark it done or not, change its title and times, or delete it.
struct StudyBlockEditor: View {
    @Environment(AppModel.self) private var model
    @Environment(\.dismiss) private var dismiss

    let block: StudyBlock
    @State private var draft: StudyBlockDraft
    @State private var problem: String?
    @State private var busy = false
    @State private var confirmingDelete = false

    init(block: StudyBlock) {
        self.block = block
        _draft = State(initialValue: StudyBlockDraft(block: block))
    }

    var body: some View {
        NavigationStack {
            Form {
                if let context {
                    Section {
                        Text(context).foregroundStyle(Palette.mutedText)
                    }
                }

                Section {
                    Button(block.done ? "标为未完成" : "标为已完成") {
                        perform { try await setDone(!block.done) }
                    }
                }

                Section {
                    TextField("标题", text: $draft.title)
                    DatePicker("开始", selection: Binding(
                        get: { draft.start },
                        set: { draft.setStart($0) }), displayedComponents: [.date, .hourAndMinute])
                    DatePicker("结束", selection: $draft.end, displayedComponents: [.date, .hourAndMinute])
                }

                if let problem {
                    Section {
                        Text(problem).foregroundStyle(Palette.destructive)
                    }
                }

                Section {
                    Button("删除", role: .destructive) { confirmingDelete = true }
                }
            }
            .formStyle(.grouped)
            .disabled(busy)
            .editorSheet("学习块")
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("取消") { dismiss() }
                        .keyboardShortcut(.cancelAction)
                }
                ToolbarItem(placement: .confirmationAction) {
                    Button("保存") { perform { try await save() } }
                        .keyboardShortcut(.defaultAction)
                        .disabled(busy)
                }
            }
            .confirmation(
                "删除这个学习块？",
                isPresented: $confirmingDelete,
                confirmTitle: "删除",
                perform: confirmedDelete)
        }
    }

    /// The course and assignment the block belongs to, as the old editor wrote them.
    private var context: String? {
        guard let assignment = block.assignmentTitle, !assignment.isEmpty else { return nil }
        let parts = [block.course, assignment].compactMap { $0 }.filter { !$0.isEmpty }
        return "对应作业：" + parts.joined(separator: " · ")
    }

    private func save() async throws {
        let change = try draft.change()
        try await send(change)
    }

    private func setDone(_ done: Bool) async throws {
        try await send(StudyBlockChange(done: done))
    }

    private func send(_ change: StudyBlockChange) async throws {
        let _: Acknowledgement = try await model.core.patch("/api/study-blocks/\(block.id)", body: change)
        model.changed()
        dismiss()
    }

    private func remove() async throws {
        let _: Acknowledgement = try await model.core.delete("/api/study-blocks/\(block.id)")
        model.changed()
        dismiss()
    }

    private func confirmedDelete() {
        perform { try await remove() }
    }

    /// Runs one write: one at a time, with its message shown in the sheet if it fails.
    private func perform(_ action: @escaping @MainActor () async throws -> Void) {
        guard !busy else { return }
        busy = true
        problem = nil
        Task {
            do {
                try await action()
            } catch {
                problem = error.localizedDescription
                busy = false
            }
        }
    }
}
