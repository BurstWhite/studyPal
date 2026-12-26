import SwiftUI

/// The sheet for adding an assignment by hand. It closes only once the core has
/// saved the item; until then it keeps what was typed and shows any failure.
struct NewAssignmentForm: View {
    @Environment(AppModel.self) private var model
    @Environment(\.dismiss) private var dismiss

    @State private var title = ""
    @State private var course = ""
    @State private var hasDeadline = !BuildFlavor.isMac
    @State private var deadline = NewAssignmentForm.defaultDeadline()
    @State private var problem: String?
    @State private var saving = false

    var body: some View {
        NavigationStack {
            Form {
                Section {
                    LabeledContent("标题") {
                        TextField("作业标题", text: $title)
                    }
                    LabeledContent("课程") {
                        TextField(BuildFlavor.isMac ? "课程（可不填）" : "可不填", text: $course)
                    }
                }
                Section {
                    Toggle("截止时间", isOn: $hasDeadline)
                    if hasDeadline {
                        DatePicker("截止时间", selection: $deadline, displayedComponents: [.date, .hourAndMinute])
                            .labelsHidden()
                    }
                }
                if let problem {
                    Section {
                        Text(problem)
                            .foregroundStyle(Palette.destructive)
                    }
                }
            }
            .formStyle(.grouped)
            .editorSheet("添加作业")
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("取消") { dismiss() }
                }
                ToolbarItem(placement: .confirmationAction) {
                    Button("添加") { Task { await save() } }
                        .disabled(saving)
                }
            }
        }
    }

    private func save() async {
        guard !saving else { return }
        problem = nil
        let name = title.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !name.isEmpty else {
            problem = "请填写标题"
            return
        }
        saving = true
        defer { saving = false }
        let courseName = course.trimmingCharacters(in: .whitespacesAndNewlines)
        do {
            let _: Acknowledgement = try await model.core.post("/api/assignments", body: NewAssignment(
                title: name,
                course: courseName.isEmpty ? nil : courseName,
                dueAt: hasDeadline ? Dates.isoInstant(deadline) : nil))
            model.changed()
            dismiss()
        } catch is CancellationError {
            return
        } catch {
            problem = error.localizedDescription
        }
    }

    /// Tomorrow at 23:59 Beijing time, a typical deadline.
    private static func defaultDeadline() -> Date {
        let tomorrow = Dates.addDays(Dates.startOfDay(.now), 1)
        return Dates.calendar.date(bySettingHour: 23, minute: 59, second: 0, of: tomorrow) ?? tomorrow
    }
}
