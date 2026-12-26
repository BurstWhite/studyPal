import SwiftUI

/// A button in a form that deletes or removes something. Its red is the palette's: the
/// system's red is too light to read at text size on a white row.
struct DestructiveButton: View {
    private let title: String
    private let systemImage: String?
    private let action: () -> Void

    init(_ title: String, systemImage: String? = nil, action: @escaping () -> Void) {
        self.title = title
        self.systemImage = systemImage
        self.action = action
    }

    var body: some View {
        Button(role: .destructive, action: action) {
            DestructiveLabel(title: title, systemImage: systemImage)
        }
    }
}

/// Inside the button, so that it knows when the button is disabled.
private struct DestructiveLabel: View {
    @Environment(\.isEnabled) private var isEnabled
    let title: String
    let systemImage: String?

    var body: some View {
        Group {
            if let systemImage {
                Label(title, systemImage: systemImage)
            } else {
                Text(title)
            }
        }
        .foregroundStyle(isEnabled ? Palette.destructive : Palette.mutedText)
    }
}
