import SwiftUI

@main
struct StudyPalApp: App {
    @State private var model = AppModel()
    @AppStorage(Appearance.storageKey) private var appearance = Appearance.system
    #if os(macOS)
    @NSApplicationDelegateAdaptor(AppDelegate.self) private var delegate
    /// Debug builds run from source and test data folders are not the user's, so neither checks for updates at launch.
    @State private var updater = Updater(
        api: CoreClient(),
        currentVersion: AppInfo.version,
        checksAtLaunch: !BuildFlavor.isDebug && !DataLocation.isOverridden,
        relaunch: Updater.relaunchApp)
    #endif

    var body: some Scene {
        #if os(macOS)
        Window("studyPal", id: "main") {
            shared(RootView()).environment(updater)
        }
        .defaultSize(width: 1200, height: 800)
        .commands { AppCommands(model: model, updater: updater) }

        Settings {
            shared(SettingsPage()).environment(updater)
        }
        #else
        WindowGroup {
            shared(RootView())
        }
        #endif
    }

    /// What every window needs. Times are Beijing times wherever the device is,
    /// also in date pickers. The typesetting language keeps a device set to Traditional
    /// Chinese from drawing punctuation and some characters the Traditional way.
    private func shared(_ content: some View) -> some View {
        content
            .environment(model)
            .environment(\.calendar, Dates.calendar)
            .environment(\.timeZone, Dates.beijing)
            .environment(\.locale, Locale(identifier: "zh_CN"))
            .typesettingLanguage(Locale.Language(identifier: "zh-Hans"))
            .preferredColorScheme(appearance.colorScheme)
            .tint(Palette.jade)
    }
}
