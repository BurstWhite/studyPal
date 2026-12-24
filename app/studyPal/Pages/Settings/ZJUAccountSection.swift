import SwiftUI

/// The 浙大账号 section: signing in, the latest sync of each part, and the captcha
/// the timetable asks for. The page that shows it loads `account` and reloads it.
struct ZJUAccountSection: View {
    @Environment(AppModel.self) private var model
    let account: ZJUAccount

    @State private var username = ""
    @State private var password = ""
    @State private var answer = ""
    @State private var confirmingRemoval = false

    var body: some View {
        Section {
            if let error = account.statusError {
                Text("无法读取账号状态：\(error)").foregroundStyle(Palette.destructive)
            }
            if let status = account.status {
                if let name = status.username {
                    signedIn(name, status)
                } else {
                    signInForm
                }
            } else if account.statusError == nil {
                HStack {
                    Spacer()
                    ProgressView()
                    Spacer()
                }
            }
            if let url = account.captchaImageURL {
                captchaForm(url)
            }
            ForEach(account.problems, id: \.self) { problem in
                Text(problem).foregroundStyle(Palette.warn)
            }
            if let failure = account.failure {
                Text(failure).foregroundStyle(Palette.destructive)
            }
        } header: {
            Text("浙大账号")
        } footer: {
            Text(footer)
        }
    }

    private var footer: String {
        #if os(macOS)
        let intro = "用统一身份认证登录，同步教务网的课表和考试安排，以及学在浙大的作业。密码只保存在本机的系统钥匙串里。"
        let note = "应用运行时每两小时自动同步一次。移除账号不会删除已同步的课表和作业。"
        #else
        let intro = "用统一身份认证登录，同步教务网的课表、考试和学在浙大的作业。密码只保存在这台手机的钥匙串里。"
        let note = "打开 App 时，距上次同步超过两小时会自动同步。"
        #endif
        return account.isSignedIn ? "\(intro)\n\(note)" : intro
    }

    private var signInForm: some View {
        Group {
            TextField("学号", text: $username)
                .plainInput()
            SecureField("密码", text: $password)
            Button(signInTitle) {
                let name = username.trimmingCharacters(in: .whitespacesAndNewlines)
                act {
                    // The password is cleared only once the university has accepted it.
                    if await account.signIn(username: name, password: password) {
                        password = ""
                    }
                }
            }
            .disabled(account.work != nil || username.trimmingCharacters(in: .whitespaces).isEmpty || password.isEmpty)
        }
    }

    private var signInTitle: String {
        switch account.work {
        case .signingIn: "正在登录…"
        case .syncing: "正在同步…"
        default: "登录并同步"
        }
    }

    private func signedIn(_ name: String, _ status: AccountStatus) -> some View {
        Group {
            LabeledContent("学号") {
                Text(name)
                    .foregroundStyle(Palette.mutedText)
                    .textSelection(.enabled)
            }
            syncRow("课表", status.lastSync.timetable, unit: "节课")
            syncRow("考试", status.lastSync.exams, unit: "场考试")
            syncRow("作业", status.lastSync.assignments, unit: "项待办")
            Button(account.work == .syncing ? "正在同步…" : "立即同步") {
                act { await account.sync() }
            }
            .disabled(account.work != nil)
            DestructiveButton("移除账号") {
                confirmingRemoval = true
            }
            .disabled(account.work != nil)
            .confirmation("移除浙大账号？", isPresented: $confirmingRemoval, message: "已同步的课表和作业会保留。", confirmTitle: "移除") {
                act { await account.removeAccount() }
            }
        }
    }

    /// One part's latest sync: its name and result on one line, and when it ran under them.
    /// VoiceOver reads the whole row at once.
    private func syncRow(_ label: String, _ entry: SyncLogEntry?, unit: String) -> some View {
        let failed = entry?.ok == false
        return VStack(alignment: .leading, spacing: 4) {
            HStack(spacing: 8) {
                Text(label)
                Spacer(minLength: 8)
                if failed {
                    Tag(ZJUText.syncResult(entry, unit: unit), tone: .danger)
                } else {
                    Text(ZJUText.syncResult(entry, unit: unit))
                        .foregroundStyle(Palette.mutedText)
                }
            }
            if let detail = ZJUText.syncDetail(entry) {
                Text(detail)
                    .font(.caption)
                    .foregroundStyle(failed ? Palette.destructive : Palette.mutedText)
                    .frame(maxWidth: .infinity, alignment: .leading)
            }
        }
        .accessibilityElement(children: .combine)
    }

    private func captchaForm(_ dataURL: String) -> some View {
        Group {
            Text("教务网要求输入验证码才能查询课表")
            HStack(spacing: 12) {
                captchaPicture(dataURL)
                TextField("验证码", text: $answer)
                    .plainInput()
                    .frame(maxWidth: 160)
                Button("提交") {
                    let entered = answer
                    act { await account.answerCaptcha(entered) }
                }
                .disabled(account.work != nil || answer.trimmingCharacters(in: .whitespaces).isEmpty)
            }
            // An answer belongs to one picture.
            .task(id: dataURL) { answer = "" }
        }
    }

    @ViewBuilder
    private func captchaPicture(_ dataURL: String) -> some View {
        if let data = ZJUText.captchaImage(from: dataURL), let picture = Self.image(data) {
            picture
                .resizable()
                .scaledToFit()
                .frame(width: 120, height: 40)
                .accessibilityLabel("验证码")
        } else {
            Text("无法显示验证码").foregroundStyle(Palette.destructive)
        }
    }

    private static func image(_ data: Data) -> Image? {
        #if os(macOS)
        NSImage(data: data).map { Image(nsImage: $0) }
        #else
        UIImage(data: data).map { Image(uiImage: $0) }
        #endif
    }

    /// Runs one action of the account, then tells the rest of the app that the data changed.
    private func act(_ action: @escaping @MainActor () async -> Void) {
        Task {
            await action()
            model.changed()
        }
    }
}
