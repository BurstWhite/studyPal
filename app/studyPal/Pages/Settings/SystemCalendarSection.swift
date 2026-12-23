import SwiftUI

/// The 系统日历 section: the switch, the outcome of the last push, pushing again,
/// and clearing the studyPal calendar out of the system.
struct SystemCalendarSection: View {
    @Environment(AppModel.self) private var model
    let status: Query<SystemCalendarStatus>

    @State private var busy = false
    @State private var problem: String?
    @State private var confirmingClear = false

    var body: some View {
        Section {
            if let calendar = status.value {
                Toggle(isOn: Binding(get: { calendar.enabled }, set: { setEnabled($0) })) {
                    Text(calendar.enabled ? "已开启，有改动时自动写入" : "未开启")
                }
                .disabled(busy)
                if calendar.enabled, let last = calendar.last {
                    Text(SettingsText.pushLine(last, scope: scope))
                        .foregroundStyle(last.ok ? Palette.mutedText : Palette.destructive)
                }
                #if os(macOS)
                if calendar.enabled {
                    Text("平时只写入有变化的内容。如果在「日历」里删掉了某些条目或整个日历，点「检查并写入」会把缺的补回去。")
                        .font(.callout)
                        .foregroundStyle(Palette.mutedText)
                } else {
                    Text("第一次开启时系统会询问是否允许访问日历。关闭后已写入的内容会留在系统日历里，可以用下面的「清除系统日历」删掉。")
                        .font(.callout)
                        .foregroundStyle(Palette.mutedText)
                }
                #endif
                if calendar.enabled {
                    Button("检查并写入") { push() }
                        .disabled(busy)
                }
                if calendar.hasCalendar {
                    Button("清除系统日历", role: .destructive) { confirmingClear = true }
                        .disabled(busy)
                        .confirmation("清除系统日历？", isPresented: $confirmingClear, message: clearMessage, confirmTitle: clearButton) {
                            clear()
                        }
                }
            } else if let error = status.error {
                Text("无法读取状态：\(error)").foregroundStyle(Palette.destructive)
            } else {
                HStack {
                    Spacer()
                    ProgressView()
                    Spacer()
                }
            }
            if busy {
                Label {
                    Text("请稍候…")
                } icon: {
                    ProgressView().controlSize(.small)
                }
                .foregroundStyle(Palette.mutedText)
            }
            if let problem {
                Text(problem).foregroundStyle(Palette.destructive)
            }
        } header: {
            Text("系统日历")
        } footer: {
            Text(description)
        }
    }

    private var scope: String {
        #if os(macOS)
        "系统日历里"
        #else
        "日历里"
        #endif
    }

    private var description: String {
        #if os(macOS)
        "把课表、日程、学习块和作业截止时间写进系统日历里一个名为「studyPal」的日历。作业在截止前 48 小时和 24 小时各有一次提醒，由系统发出，studyPal 不运行时也会响；用 iCloud 的话会同步到 iPhone。"
        #else
        "把课表、日程、学习块和作业截止时间写进手机日历里的「studyPal（iPhone）」，作业截止前 48 小时和 24 小时由系统提醒。如果 Mac 版已经在往 iCloud 写，这里就不用再开，否则会重复。"
        #endif
    }

    private var clearMessage: String {
        #if os(macOS)
        "会从系统日历里删除整个「studyPal」日历和其中的所有条目及提醒，并关闭写入。studyPal 里的课表、日程和作业不受影响，之后重新开启会全部重新写入。"
        #else
        "会删除手机日历里整个「studyPal（iPhone）」日历和其中的提醒，并关闭写入。studyPal 里的数据不受影响。"
        #endif
    }

    private var clearButton: String {
        #if os(macOS)
        "确认清除"
        #else
        "清除"
        #endif
    }

    private func setEnabled(_ enabled: Bool) {
        run {
            let _: SystemCalendarStatus = try await model.core.put("/api/system-calendar", body: SystemCalendarSwitch(enabled: enabled))
        }
    }

    private func push() {
        run {
            let _: SystemCalendarStatus = try await model.core.post("/api/system-calendar/push")
        }
    }

    private func clear() {
        run {
            let _: SystemCalendarStatus = try await model.core.post("/api/system-calendar/clear")
        }
    }

    /// Runs one change to the calendar, one at a time. The page reloads the status afterwards.
    private func run(_ action: @escaping @MainActor () async throws -> Void) {
        guard !busy else { return }
        busy = true
        problem = nil
        Task {
            do {
                try await action()
                model.changed()
            } catch {
                problem = error.localizedDescription
            }
            busy = false
        }
    }
}
