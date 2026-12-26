#if os(macOS)
import SwiftUI

/// The Mac's settings window (⌘,): five tabs, each one grouped form.
struct SettingsPage: View {
    var body: some View {
        TabView {
            AccountTab()
                .tabItem { Label("账号", systemImage: "person.crop.circle") }
            CalendarTab()
                .tabItem { Label("日历", systemImage: "calendar") }
            ModelsTab()
                .tabItem { Label("模型", systemImage: "sparkles") }
            ClaudeCodeTab()
                .tabItem { Label("Claude Code", systemImage: "terminal") }
            GeneralTab()
                .tabItem { Label("通用", systemImage: "gearshape") }
        }
        .frame(width: 560)
    }
}

private struct AccountTab: View {
    @Environment(AppModel.self) private var model
    @State private var account = ZJUAccount()

    var body: some View {
        Form {
            ZJUAccountSection(account: account)
        }
        .formStyle(.grouped)
        .task(id: model.revision) { await account.load() }
    }
}

private struct CalendarTab: View {
    @Environment(AppModel.self) private var model
    @State private var status = Query<SystemCalendarStatus>()

    var body: some View {
        Form {
            SystemCalendarSection(status: status)
        }
        .formStyle(.grouped)
        .task(id: model.revision) { await status.load("/api/system-calendar", from: model.core) }
    }
}

private struct ModelsTab: View {
    @Environment(AppModel.self) private var model
    @State private var providers = Query<[Provider]>()
    @State private var editing: ProviderEditing?

    var body: some View {
        Form {
            ProviderSection(providers: providers, editing: $editing)
        }
        .formStyle(.grouped)
        .sheet(item: $editing) { ProviderEditor(provider: $0.provider) }
        .task(id: model.revision) { await providers.load("/api/providers", from: model.core) }
    }
}

private struct ClaudeCodeTab: View {
    @Environment(AppModel.self) private var model
    @State private var usage = Query<UsageReport>()

    var body: some View {
        Form {
            ClaudeBridgeSection(usage: usage)
        }
        .formStyle(.grouped)
        .task(id: model.revision) { await usage.load("/api/usage", from: model.core) }
    }
}

private struct GeneralTab: View {
    @Environment(AppModel.self) private var model
    @Environment(Updater.self) private var updater
    @Environment(\.openWindow) private var openWindow
    @State private var health = Query<Health>()

    var body: some View {
        Form {
            Section {
                AppearancePicker()
            } footer: {
                Text("选「跟随系统」时，会随 macOS 的浅色和深色外观自动切换。")
            }

            Section {
                Button("检查更新") {
                    Task {
                        await updater.checkNow()
                        // The result is shown over the main window, which may be behind this one.
                        openWindow(id: "main")
                    }
                }
                .disabled(updater.phase != .idle)
                if updater.phase == .checking {
                    Label {
                        Text("正在检查…")
                    } icon: {
                        ProgressView().controlSize(.small)
                    }
                    .foregroundStyle(Palette.mutedText)
                }
            } header: {
                Text("更新")
            }

            if let info = health.value {
                Section {
                    Text(SettingsText.buildInfo(version: info.version, builtAt: info.builtAt))
                        .foregroundStyle(Palette.mutedText)
                        .textSelection(.enabled)
                }
            }
        }
        .formStyle(.grouped)
        .task(id: model.revision) { await health.load("/api/health", from: model.core) }
    }
}
#endif
