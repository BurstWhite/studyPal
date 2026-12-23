#if os(macOS)
import SwiftUI

/// The clear dialog: removes the manual events, the synced ones, or all of them.
/// It shows how many each scope holds before anything is removed.
struct ClearEventsSheet: View {
    @Environment(AppModel.self) private var model
    @Environment(\.dismiss) private var dismiss

    @State private var counts: ClearCounts?
    @State private var loadError: String?
    @State private var scope = ClearScope.manual
    @State private var busy = false
    @State private var problem: String?

    var body: some View {
        NavigationStack {
            Form {
                Section {
                    Text("清除后无法恢复。作业和学习块不受影响；如果开启了系统日历，对应的条目也会从系统日历里移除。")
                }
                Section {
                    Picker("清除范围", selection: $scope) {
                        ForEach([ClearScope.manual, .synced, .all], id: \.self) { option in
                            Text(label(for: option)).tag(option)
                        }
                    }
                    .pickerStyle(.radioGroup)
                } footer: {
                    Text(detail(for: scope))
                }
                if let message = loadError ?? problem {
                    Section {
                        Text(message).foregroundStyle(Palette.destructive)
                    }
                }
            }
            .formStyle(.grouped)
            .disabled(busy)
            .editorSheet("清除日程")
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("取消") { dismiss() }
                        .keyboardShortcut(.cancelAction)
                }
                ToolbarItem(placement: .confirmationAction) {
                    Button(role: .destructive, action: clear) {
                        Text(clearTitle)
                    }
                    .disabled(busy || (count(for: scope) ?? 0) == 0)
                }
            }
            .task { await loadCounts() }
        }
    }

    private var clearTitle: String {
        guard let number = count(for: scope) else { return "清除" }
        return number == 0 ? "没有可清除的日程" : "清除 \(number) 条"
    }

    private func count(for scope: ClearScope) -> Int? {
        guard let counts else { return nil }
        switch scope {
        case .manual: return counts.manual
        case .synced: return counts.synced
        case .all: return counts.all
        }
    }

    private func label(for scope: ClearScope) -> String {
        let name: String
        switch scope {
        case .manual: name = "手动添加的日程"
        case .synced: name = "同步来的课表和考试"
        case .all: name = "全部日程"
        }
        guard let number = count(for: scope) else { return name }
        return "\(name)  \(number) 条"
    }

    private func detail(for scope: ClearScope) -> String {
        switch scope {
        case .manual: "你自己在 studyPal 里添加的日程。"
        case .synced: "从教务网同步的课和考试。下次同步时会重新出现。"
        case .all: "以上两类都清除。"
        }
    }

    private func loadCounts() async {
        do {
            let loaded: ClearCounts = try await model.core.get("/api/events/clear")
            counts = loaded
        } catch {
            loadError = "无法读取日程数量：\(error.localizedDescription)"
        }
    }

    private func clear() {
        guard !busy else { return }
        busy = true
        problem = nil
        Task {
            do {
                let _: ClearResult = try await model.core.post("/api/events/clear", body: ClearRequest(scope: scope))
                model.changed()
                dismiss()
            } catch {
                problem = error.localizedDescription
                busy = false
            }
        }
    }
}
#endif
