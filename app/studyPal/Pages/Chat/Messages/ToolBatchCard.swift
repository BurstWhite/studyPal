import SwiftUI

/// Several pending writes of one kind, folded so they can be answered at once.
/// Expanding the card lists each of them.
struct ToolBatchCard: View {
    let tools: [LiveTool]
    let onDecide: (Bool) -> Void
    @State private var expanded = false

    var body: some View {
        let label = ToolSummary(name: tools[0].name, input: tools[0].input).label
        VStack(alignment: .leading, spacing: 10) {
            DisclosureGroup(isExpanded: $expanded) {
                VStack(alignment: .leading, spacing: 4) {
                    ForEach(tools.indices, id: \.self) { index in
                        let summary = ToolSummary(name: tools[index].name, input: tools[index].input)
                        Text(summary.lines.isEmpty ? label : summary.lines.joined(separator: " · "))
                            .font(.caption)
                            .foregroundStyle(Palette.mutedText)
                    }
                }
                .padding(.top, 4)
            } label: {
                HStack(spacing: 8) {
                    Image(systemName: "wrench.and.screwdriver")
                        .foregroundStyle(Palette.jade)
                        .accessibilityHidden(true)
                    Text("\(label)（\(tools.count) 项）")
                        .font(.callout.weight(.medium))
                    Spacer(minLength: 8)
                    Text("等待你确认")
                        .font(.caption)
                        .foregroundStyle(Palette.jade)
                }
            }
            HStack(spacing: 10) {
                Button("全部确认") { onDecide(true) }
                    .buttonStyle(.borderedProminent)
                Button("全部拒绝") { onDecide(false) }
                    .buttonStyle(.bordered)
            }
        }
        .padding(12)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background(Palette.jadeSoft, in: RoundedRectangle(cornerRadius: 12))
        .overlay {
            RoundedRectangle(cornerRadius: 12).strokeBorder(Palette.jade.opacity(0.5))
        }
    }
}
