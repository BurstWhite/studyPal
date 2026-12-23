import SwiftUI

/// The app's shell: a sidebar on the Mac, tabs on the iPhone.
struct RootView: View {
    @Environment(AppModel.self) private var model
    #if os(macOS)
    @Environment(Updater.self) private var updater
    #endif

    var body: some View {
        if let error = model.startupError {
            ContentUnavailableView {
                Label("studyPal 无法启动", systemImage: "exclamationmark.triangle")
            } description: {
                Text(error)
            }
        } else {
            sections
                .task { await startBackgroundWork() }
                #if os(macOS)
                .task { await updater.checkAtLaunch() }
                .updatePrompt()
                #endif
        }
    }

    @ViewBuilder
    private var sections: some View {
        #if os(macOS)
        @Bindable var model = model
        NavigationSplitView {
            List(AppSection.macSections, selection: $model.section) { section in
                Label(section.title, systemImage: section.systemImage)
                    .sidebarHover(isSelected: section == model.section)
                    .tag(section)
            }
            .navigationSplitViewColumnWidth(min: 170, ideal: 190)
        } detail: {
            NavigationStack { page(for: model.section) }
        }
        #else
        @Bindable var model = model
        TabView(selection: $model.section) {
            ForEach(AppSection.phoneTabs) { section in
                NavigationStack { page(for: section) }
                    .tabItem { Label(section.title, systemImage: section.systemImage) }
                    .tag(section)
            }
        }
        .onChange(of: scenePhase) { _, phase in
            if phase == .active {
                Task { await model.syncOnForegroundIfStale() }
            }
        }
        #endif
    }

    @Environment(\.scenePhase) private var scenePhase

    private func startBackgroundWork() async {
        #if os(macOS)
        await model.runMacBackgroundWork()
        #else
        await model.warmModelLists()
        await model.syncOnForegroundIfStale()
        #endif
    }

    @ViewBuilder
    private func page(for section: AppSection) -> some View {
        switch section {
        case .today: TodayPage()
        case .calendar: CalendarPage()
        case .deadlines: DeadlinesPage()
        case .chat: ChatPage()
        case .progress: ProgressPage()
        case .me: MePage()
        }
    }
}
