import SwiftUI

/// What an empty list says, with a symbol and, when useful, what to do about it.
struct EmptyState: View {
    let title: String
    var message: String?
    var systemImage = "tray"

    var body: some View {
        ContentUnavailableView {
            Label(title, systemImage: systemImage)
        } description: {
            if let message { Text(message) }
        }
    }
}

/// A failure shown where the content would be, with a retry when the caller can retry.
struct InlineError: View {
    let message: String
    var retry: (() -> Void)?

    var body: some View {
        HStack(spacing: 12) {
            Label(message, systemImage: "exclamationmark.triangle")
                .foregroundStyle(Palette.destructive)
                .frame(maxWidth: .infinity, alignment: .leading)
            if let retry {
                Button("重试", action: retry)
            }
        }
        .font(.callout)
    }
}

/// A spinner with a short caption, while something loads.
struct LoadingView: View {
    var text = "加载中"

    var body: some View {
        VStack(spacing: 10) {
            ProgressView()
            Text(text)
                .font(.callout)
                .foregroundStyle(Palette.mutedText)
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .padding()
    }
}

/// A page that is not built yet. Replaced as each page is written.
struct PlaceholderPage: View {
    let title: String
    let systemImage: String

    var body: some View {
        ContentUnavailableView(title, systemImage: systemImage, description: Text("这个页面还没有完成。"))
            .navigationTitle(title)
    }
}
