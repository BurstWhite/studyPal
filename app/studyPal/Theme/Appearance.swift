import SwiftUI

/// The appearance the user chose. Stored in UserDefaults under the same key the
/// desktop app used, and applied to every window with `preferredColorScheme`.
nonisolated enum Appearance: String, CaseIterable, Identifiable, Sendable {
    case system, light, dark

    static let storageKey = "studypal.theme"

    var id: String { rawValue }

    var title: String {
        switch self {
        case .system: "跟随系统"
        case .light: "白天"
        case .dark: "晚上"
        }
    }

    var symbol: String {
        switch self {
        case .system: "circle.lefthalf.filled"
        case .light: "sun.max"
        case .dark: "moon"
        }
    }

    /// Nil follows the system.
    var colorScheme: ColorScheme? {
        switch self {
        case .system: nil
        case .light: .light
        case .dark: .dark
        }
    }
}

/// Chooses the appearance; the choice is kept in UserDefaults.
struct AppearancePicker: View {
    @AppStorage(Appearance.storageKey) private var appearance = Appearance.system

    var body: some View {
        Picker("外观", selection: $appearance) {
            ForEach(Appearance.allCases) { option in
                Label(option.title, systemImage: option.symbol).tag(option)
            }
        }
        .pickerStyle(.segmented)
    }
}
