import SwiftUI

/// The event sheet. It adds an event, edits one, or shows a synced event read-only.
/// Repeating events change or go as a whole series.
struct EventEditor: View {
    @Environment(AppModel.self) private var model
    @Environment(\.dismiss) private var dismiss

    /// The event being edited; nil when adding one.
    let existing: CalendarEntry?
    @State private var draft: EventDraft
    @State private var problem: String?
    @State private var busy = false
    @State private var confirmingDelete = false

    init(existing: CalendarEntry?, draft: EventDraft) {
        self.existing = existing
        _draft = State(initialValue: draft)
    }

    private var readOnly: Bool { existing.map { !$0.isManual } ?? false }
    private var repeats: Bool { existing?.series.rrule != nil }

    var body: some View {
        NavigationStack {
            Form {
                Section {
                    TextField("标题", text: $draft.title)
                    Toggle("全天", isOn: Binding(
                        get: { draft.allDay },
                        set: { draft.setAllDay($0) }))
                } footer: {
                    if let hint { Text(hint) }
                }

                Section {
                    DatePicker(draft.allDay ? "第一天" : "开始", selection: startBinding, displayedComponents: components)
                    DatePicker(draft.allDay ? "最后一天" : "结束", selection: $draft.end, displayedComponents: components)
                }

                Section {
                    Picker("重复", selection: $draft.recurrence) {
                        ForEach(EventRepeat.allCases) { option in
                            Text(option.label).tag(option)
                        }
                    }
                    if draft.recurrence != .never {
                        untilRows
                    }
                }

                Section {
                    TextField("地点", text: $draft.location)
                    TextField("备注", text: $draft.notes, axis: .vertical)
                        .lineLimit(2...6)
                }

                if let problem {
                    Section {
                        Text(problem).foregroundStyle(Palette.destructive)
                    }
                }

                if existing != nil && !readOnly {
                    Section {
                        Button("删除", role: .destructive) { confirmingDelete = true }
                    }
                }
            }
            .formStyle(.grouped)
            .disabled(readOnly || busy)
            .editorSheet(title)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button(readOnly ? "关闭" : "取消") { dismiss() }
                        .keyboardShortcut(.cancelAction)
                }
                if !readOnly {
                    ToolbarItem(placement: .confirmationAction) {
                        Button("保存", action: save)
                            .keyboardShortcut(.defaultAction)
                            .disabled(busy)
                    }
                }
            }
            .confirmation(
                "删除这条日程？",
                isPresented: $confirmingDelete,
                message: repeats ? "这是重复日程，会删除整个系列。" : nil,
                confirmTitle: "删除",
                perform: delete)
        }
    }

    private var title: String {
        if existing == nil { return "添加日程" }
        return readOnly ? "日程详情" : "编辑日程"
    }

    private var hint: String? {
        if readOnly { return "这条日程是同步来的，不能在这里修改。" }
        if repeats { return "这是重复日程，修改或删除会应用到整个系列。" }
        return nil
    }

    private var components: DatePickerComponents {
        draft.allDay ? .date : [.date, .hourAndMinute]
    }

    private var startBinding: Binding<Date> {
        Binding(get: { draft.start }, set: { draft.setStart($0) })
    }

    @ViewBuilder
    private var untilRows: some View {
        if let lastDay = draft.lastDay {
            DatePicker("重复到", selection: Binding(
                get: { lastDay },
                set: { draft.lastDay = $0 }), displayedComponents: .date)
        }
        Button(draft.lastDay == nil ? "设置结束日期" : "不设结束") {
            draft.lastDay = draft.lastDay == nil
                ? Dates.addDays(Dates.startOfDay(draft.start), 7 * 16)
                : nil
        }
    }

    private func save() {
        guard !busy else { return }
        let body: EventInput
        do {
            body = try draft.requestBody()
        } catch {
            problem = error.localizedDescription
            return
        }
        problem = nil
        busy = true
        Task {
            do {
                if let existing {
                    let _: Acknowledgement = try await model.core.put("/api/events/\(existing.id)", body: body)
                } else {
                    let _: Acknowledgement = try await model.core.post("/api/events", body: body)
                }
                model.changed()
                dismiss()
            } catch {
                problem = error.localizedDescription
                busy = false
            }
        }
    }

    private func delete() {
        guard let existing, !busy else { return }
        busy = true
        problem = nil
        Task {
            do {
                let _: Acknowledgement = try await model.core.delete("/api/events/\(existing.id)")
                model.changed()
                dismiss()
            } catch {
                problem = error.localizedDescription
                busy = false
            }
        }
    }
}
