import SwiftUI

/// The model a chat talks to, as a menu of every provider's models. A list that
/// could not be fetched is labelled as such and its error is shown in its section.
struct ModelMenu: View {
    let providers: [Provider]
    let lists: [ModelList]?
    /// The model in use, or the one picked but not yet applied.
    let value: ModelChoice?
    let disabled: Bool
    let onChoose: (ModelChoice) -> Void

    var body: some View {
        Menu {
            ForEach(ChatModels.options(providers: providers, lists: lists, value: value)) { option in
                Section(option.error == nil ? option.provider.name : "\(option.provider.name)（模型列表获取失败）") {
                    ForEach(option.models, id: \.self) { model in
                        let choice = ModelChoice(providerId: option.provider.id, model: model)
                        Button {
                            onChoose(choice)
                        } label: {
                            if choice == value {
                                Label(model, systemImage: "checkmark")
                            } else {
                                Text(model)
                            }
                        }
                    }
                    if let error = option.error {
                        Text(error)
                    }
                }
            }
        } label: {
            HStack(spacing: 4) {
                if lists == nil {
                    ProgressView()
                        .controlSize(.small)
                        .accessibilityLabel("正在获取模型列表")
                }
                Text(value?.model ?? "选择模型")
                Image(systemName: "chevron.up.chevron.down")
                    .font(.caption2)
            }
            .font(.callout)
            .foregroundStyle(Palette.mutedText)
        }
        .menuIndicator(.hidden)
        .fixedSize()
        .disabled(disabled)
        .accessibilityLabel("对话使用的模型")
    }
}
