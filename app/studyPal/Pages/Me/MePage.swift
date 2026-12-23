import SwiftUI

/// 我的 on the iPhone: the progress, the ZJU account, the model services, the system
/// calendar, the appearance and the version. Pulling down reloads all of it.
struct MePage: View {
    @Environment(AppModel.self) private var model
    @State private var account = ZJUAccount()
    @State private var providers = Query<[Provider]>()
    @State private var editing: ProviderEditing?
    @State private var calendar = Query<SystemCalendarStatus>()
    @State private var health = Query<Health>()

    var body: some View {
        Form {
            Section {
                NavigationLink {
                    ProgressPage()
                } label: {
                    Label("进度", systemImage: "chart.bar.xaxis")
                }
            }
            ZJUAccountSection(account: account)
            ProviderSection(providers: providers, editing: $editing)
            SystemCalendarSection(status: calendar)
            Section("外观") {
                AppearancePicker()
            }
            if let info = health.value {
                Section {
                    Text(SettingsText.buildInfo(version: info.version, builtAt: info.builtAt))
                        .foregroundStyle(Palette.mutedText)
                }
            }
        }
        .formStyle(.grouped)
        .pageBackground()
        .navigationTitle("我的")
        .sheet(item: $editing) { ProviderEditor(provider: $0.provider) }
        .task(id: model.revision) { await reload() }
        .refreshable { await reload() }
    }

    private func reload() async {
        async let loadAccount: Void = account.load()
        async let loadProviders: Void = providers.load("/api/providers", from: model.core)
        async let loadCalendar: Void = calendar.load("/api/system-calendar", from: model.core)
        async let loadHealth: Void = health.load("/api/health", from: model.core)
        _ = await (loadAccount, loadProviders, loadCalendar, loadHealth)
    }
}
