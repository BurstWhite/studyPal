import SwiftUI

/// What a conversation needs first: a model service. Offers the editor, and on the Mac the settings.
struct NoProviderView: View {
    let onAdd: () -> Void

    var body: some View {
        ContentUnavailableView {
            Label("还没有可用的模型服务", systemImage: "sparkles")
        } description: {
            Text("先到\(BuildFlavor.isMac ? "设置" : "「我的」")里添加一个（需要 API key），再回来开始对话。")
        } actions: {
            Button("添加模型服务", action: onAdd)
                .buttonStyle(.borderedProminent)
            #if os(macOS)
            SettingsLink {
                Text("打开设置")
            }
            #endif
        }
    }
}
