import SwiftUI

/// A titled white panel: the unit pages are built from.
struct SectionCard<Accessory: View, Content: View>: View {
    private let title: String?
    private let systemImage: String?
    private let accessory: Accessory
    private let content: Content

    init(
        _ title: String? = nil,
        systemImage: String? = nil,
        @ViewBuilder accessory: () -> Accessory,
        @ViewBuilder content: () -> Content
    ) {
        self.title = title
        self.systemImage = systemImage
        self.accessory = accessory()
        self.content = content()
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            if title != nil {
                HStack(spacing: 8) {
                    if let title {
                        Label {
                            Text(title).font(.headline)
                        } icon: {
                            if let systemImage { Image(systemName: systemImage) }
                        }
                    }
                    Spacer(minLength: 8)
                    accessory
                }
            }
            content
        }
        .padding(16)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Palette.card, in: RoundedRectangle(cornerRadius: 14))
        .overlay(RoundedRectangle(cornerRadius: 14).strokeBorder(Palette.border))
    }
}

extension SectionCard where Accessory == EmptyView {
    init(_ title: String? = nil, systemImage: String? = nil, @ViewBuilder content: () -> Content) {
        self.init(title, systemImage: systemImage, accessory: { EmptyView() }, content: content)
    }
}
