import Foundation
import Testing
@testable import studyPal

/// Scripted answers of the ZJU account, recording what the flow asked for.
actor FakeZJUAccountAPI: ZJUAccountAPI {
    private var status = AccountStatus(username: nil, lastSync: .init(timetable: nil, exams: nil, assignments: nil))
    private var signInError: (any Error)?
    private var syncError: (any Error)?
    private var syncResults: [SyncResult] = []
    private(set) var captchaAnswers: [String?] = []

    func queueSync(_ result: SyncResult) {
        syncResults.append(result)
    }

    func refuseSignIn(_ error: any Error) {
        signInError = error
    }

    func failSync(_ error: any Error) {
        syncError = error
    }

    func account() async throws -> AccountStatus {
        status
    }

    func signIn(_ credentials: ZJUCredentials) async throws -> AccountStatus {
        if let signInError { throw signInError }
        status = AccountStatus(username: credentials.username, lastSync: status.lastSync)
        return status
    }

    func removeAccount() async throws -> AccountStatus {
        status = AccountStatus(username: nil, lastSync: status.lastSync)
        return status
    }

    func sync(captcha: String?) async throws -> SyncResult {
        captchaAnswers.append(captcha)
        if let syncError { throw syncError }
        return syncResults.removeFirst()
    }
}

private func part(_ ok: Bool, message: String? = nil) -> SyncResult.PartResult {
    SyncResult.PartResult(ok: ok, count: ok ? 3 : nil, message: message)
}

private func syncResult(
    timetable: SyncResult.PartResult = part(true),
    exams: SyncResult.PartResult = part(true),
    assignments: SyncResult.PartResult = part(true),
    captcha: String? = nil
) -> SyncResult {
    SyncResult(
        timetable: timetable,
        exams: exams,
        assignments: assignments,
        captcha: captcha.map { SyncResult.Captcha(imageDataUrl: $0) })
}

private let picture = Data([0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A])
private let firstCaptcha = "data:image/png;base64,\(picture.base64EncodedString())"
private let secondCaptcha = "data:image/png;base64,\(Data([1, 2, 3]).base64EncodedString())"

struct ZJUAccountTests {
    @Test func signingInSavesTheAccountAndSyncs() async {
        let api = FakeZJUAccountAPI()
        await api.queueSync(syncResult())
        let flow = ZJUAccount(api: api)

        let saved = await flow.signIn(username: "3210000001", password: "secret")

        #expect(saved)
        #expect(flow.isSignedIn)
        #expect(flow.failure == nil)
        #expect(flow.problems.isEmpty)
        #expect(flow.captchaImageURL == nil)
        #expect(flow.work == nil)
        #expect(await api.captchaAnswers == [nil])
    }

    @Test func aRefusedSignInSavesNothing() async {
        let api = FakeZJUAccountAPI()
        await api.refuseSignIn(CoreError.http(status: 400, message: "学号或密码不正确"))
        let flow = ZJUAccount(api: api)

        let saved = await flow.signIn(username: "3210000001", password: "wrong")

        #expect(!saved)
        #expect(!flow.isSignedIn)
        #expect(flow.failure == "学号或密码不正确")
        #expect(await api.captchaAnswers.isEmpty)
    }

    @Test func aFailingPartIsReportedAndTheOthersStillCount() async {
        let api = FakeZJUAccountAPI()
        await api.queueSync(syncResult(exams: part(false, message: "教务网超时")))
        let flow = ZJUAccount(api: api)

        await flow.sync()

        #expect(flow.problems == ["考试：教务网超时"])
        #expect(flow.failure == nil)
        #expect(flow.captchaImageURL == nil)
    }

    @Test func aCaptchaAskedForIsShownAsItsPicture() async {
        let api = FakeZJUAccountAPI()
        await api.queueSync(syncResult(timetable: part(false, message: "需要验证码"), captcha: firstCaptcha))
        let flow = ZJUAccount(api: api)

        await flow.sync()

        #expect(flow.captchaImageURL == firstCaptcha)
        #expect(ZJUText.captchaImage(from: firstCaptcha) == picture)
    }

    @Test func aWrongAnswerBringsAnotherCaptcha() async {
        let api = FakeZJUAccountAPI()
        await api.queueSync(syncResult(timetable: part(false, message: "需要验证码"), captcha: firstCaptcha))
        await api.queueSync(syncResult(timetable: part(false, message: "验证码错误"), captcha: secondCaptcha))
        let flow = ZJUAccount(api: api)
        await flow.sync()

        await flow.answerCaptcha(" 4821 ")

        #expect(flow.captchaImageURL == secondCaptcha)
        #expect(flow.problems == ["课表：验证码错误"])
        #expect(await api.captchaAnswers == [nil, "4821"])
    }

    @Test func aNetworkErrorIsReportedWithoutProblems() async {
        let api = FakeZJUAccountAPI()
        await api.failSync(URLError(.notConnectedToInternet))
        let flow = ZJUAccount(api: api)

        await flow.sync()

        #expect(flow.failure == URLError(.notConnectedToInternet).localizedDescription)
        #expect(flow.work == nil)
        #expect(flow.problems.isEmpty)
    }
}

struct ZJUTextTests {
    @Test func aSuccessfulSyncCountsItsItemsAndSaysWhenItRan() {
        let entry = SyncLogEntry(ok: true, message: nil, itemCount: 12, finishedAt: "2026-11-10 01:30:00")
        #expect(ZJUText.syncResult(entry, unit: "节课") == "12 节课")
        #expect(ZJUText.syncDetail(entry) == "11/10 09:30 同步")
    }

    @Test func aFailedSyncSaysSoAndGivesTheReasonUnderIt() {
        let entry = SyncLogEntry(ok: false, message: "教务网超时", itemCount: nil, finishedAt: "2026-11-10T01:30:00Z")
        #expect(ZJUText.syncResult(entry, unit: "节课") == "同步失败")
        #expect(ZJUText.syncDetail(entry) == "11/10 09:30 · 教务网超时")
        let unknown = SyncLogEntry(ok: false, message: nil, itemCount: nil, finishedAt: "2026-11-10T01:30:00Z")
        #expect(ZJUText.syncDetail(unknown) == "11/10 09:30 · 未知原因")
    }

    @Test func aPartNeverSyncedSaysSoWithoutATime() {
        #expect(ZJUText.syncResult(nil, unit: "节课") == "还没有同步过")
        #expect(ZJUText.syncDetail(nil) == nil)
    }

    @Test func problemsNameOnlyTheFailingParts() {
        let result = syncResult(
            timetable: part(true),
            exams: part(false),
            assignments: part(false, message: "学在浙大登录失败"))
        #expect(ZJUText.problems(in: result) == ["考试：未知原因", "作业：学在浙大登录失败"])
    }

    @Test func captchaPicturesAreReadFromBase64DataURLsOnly() {
        #expect(ZJUText.captchaImage(from: firstCaptcha) == picture)
        #expect(ZJUText.captchaImage(from: "https://example.com/captcha.png") == nil)
    }
}

struct SettingsTextTests {
    @Test func shortTimesAreInBeijingTime() {
        #expect(SettingsText.shortTime("2026-11-10T01:30:00Z") == "11/10 09:30")
        #expect(SettingsText.shortTime("2026-11-10 01:30:00") == "11/10 09:30")
    }

    @Test func aBuildWithoutATimeIsADevelopmentBuild() {
        #expect(SettingsText.buildInfo(version: "0.2.1", builtAt: "") == "开发模式")
        #expect(SettingsText.buildInfo(version: "0.2.1", builtAt: "2026-11-10T01:30:00Z") == "studyPal 0.2.1，构建于 2026/11/10 09:30:00")
    }

    @Test func pushLinesSayWhatWasWritten() {
        let written = SystemCalendarStatus.Push(ok: true, total: 12, written: 2, removed: 0, message: nil, at: "2026-11-10T01:30:00Z")
        let failed = SystemCalendarStatus.Push(ok: false, total: nil, written: nil, removed: nil, message: "没有日历访问权限", at: "2026-11-10T01:30:00Z")
        #expect(SettingsText.pushLine(written, scope: "系统日历里") == "11/10 09:30 写入成功，系统日历里共 12 项")
        #expect(SettingsText.pushLine(failed, scope: "日历里") == "11/10 09:30 写入失败：没有日历访问权限")
    }
}

struct ProviderTextTests {
    @Test func onlyOpenAICompatibleNeedsABaseURL() {
        #expect(ProviderText.requiresBaseURL(.openAICompatible))
        #expect(!ProviderText.requiresBaseURL(.anthropic))
        #expect(ProviderText.baseURLLabel(.openAICompatible) == "Base URL")
        #expect(ProviderText.baseURLLabel(.deepseek) == "Base URL（可不填，默认官方地址）")
    }

    @Test func aSuccessfulTestNamesTheModelAndTheReply() {
        let result = ConnectionTest(ok: true, model: "deepseek-chat", reply: "你好", latencyMs: 1200, error: nil)
        #expect(ProviderText.testText(result) == "连接正常：deepseek-chat 在 1.2 秒内回复「你好」")
    }

    @Test func aFailedTestShowsItsErrorOrSaysItIsUnknown() {
        let withError = ConnectionTest(ok: false, model: nil, reply: nil, latencyMs: nil, error: "API key 无效")
        let withoutError = ConnectionTest(ok: false, model: nil, reply: nil, latencyMs: nil, error: nil)
        #expect(ProviderText.testText(withError) == "API key 无效")
        #expect(ProviderText.testText(withoutError) == "未知原因")
    }

    @Test func suggestionsReportHowManyModelsOrWhy() {
        #expect(ProviderText.offerText(.models(["a", "b"])) == "已获取 2 个可用模型。")
        #expect(ProviderText.offerText(.failed("网络不可用")) == "获取模型列表失败：网络不可用")
    }
}

#if os(macOS)
/// Scripted answers of the update service, recording the calls.
actor FakeUpdateAPI: UpdateAPI {
    private let release: UpdateInfo?
    private let checkError: (any Error)?
    private let installError: (any Error)?
    private let pausesInstall: Bool
    private var gate: CheckedContinuation<Void, Never>?
    private(set) var checks = 0
    private(set) var installs = 0

    init(release: UpdateInfo? = nil, checkError: (any Error)? = nil, installError: (any Error)? = nil, pausesInstall: Bool = false) {
        self.release = release
        self.checkError = checkError
        self.installError = installError
        self.pausesInstall = pausesInstall
    }

    func latestRelease() async throws -> UpdateInfo? {
        checks += 1
        if let checkError { throw checkError }
        return release
    }

    func install() async throws {
        installs += 1
        if pausesInstall {
            await withCheckedContinuation { gate = $0 }
        }
        if let installError { throw installError }
    }

    /// Lets a paused install finish.
    func finishInstall() {
        gate?.resume()
        gate = nil
    }
}

/// Counts the relaunches the updater asks for.
@MainActor
final class RelaunchRecorder {
    var count = 0
}

@MainActor
struct UpdaterTests {
    private let newer = UpdateInfo(version: "0.2.2", notes: "修复若干问题", current: "0.2.1")

    private func makeUpdater(
        _ api: FakeUpdateAPI,
        checksAtLaunch: Bool = true,
        relaunches: RelaunchRecorder = RelaunchRecorder()
    ) -> Updater {
        Updater(api: api, currentVersion: "0.2.1", checksAtLaunch: checksAtLaunch) {
            relaunches.count += 1
        }
    }

    @Test func aLaunchCheckOffersANewerRelease() async {
        let api = FakeUpdateAPI(release: newer)
        let updater = makeUpdater(api)

        await updater.checkAtLaunch()

        #expect(updater.offer == newer)
        #expect(updater.report == nil)
    }

    @Test func aLaunchCheckSaysNothingWhenUpToDate() async {
        let updater = makeUpdater(FakeUpdateAPI(release: nil))

        await updater.checkAtLaunch()

        #expect(updater.offer == nil)
        #expect(updater.report == nil)
    }

    @Test func aLaunchCheckFailsSilently() async {
        let updater = makeUpdater(FakeUpdateAPI(checkError: URLError(.notConnectedToInternet)))

        await updater.checkAtLaunch()

        #expect(updater.offer == nil)
        #expect(updater.report == nil)
        #expect(updater.failure == nil)
    }

    @Test func aLaunchCheckDoesNotRunWhenItIsNotAllowed() async {
        let api = FakeUpdateAPI(release: newer)
        let updater = makeUpdater(api, checksAtLaunch: false)

        await updater.checkAtLaunch()

        #expect(await api.checks == 0)
        #expect(updater.offer == nil)
    }

    @Test func aManualCheckSaysWhenTheAppIsUpToDate() async {
        let updater = makeUpdater(FakeUpdateAPI(release: nil))

        await updater.checkNow()

        #expect(updater.report == UpdateText.upToDate("0.2.1"))
        #expect(updater.offer == nil)
    }

    @Test func aManualCheckSaysWhyItFailed() async {
        let error = URLError(.notConnectedToInternet)
        let updater = makeUpdater(FakeUpdateAPI(checkError: error))

        await updater.checkNow()

        #expect(updater.report == error.localizedDescription)
    }

    @Test func anInstallRelaunchesAfterSuccess() async {
        let api = FakeUpdateAPI(release: newer)
        let relaunches = RelaunchRecorder()
        let updater = makeUpdater(api, relaunches: relaunches)
        await updater.checkNow()

        await updater.install()

        #expect(await api.installs == 1)
        #expect(relaunches.count == 1)
        #expect(updater.phase == .relaunching)
        #expect(updater.failure == nil)
    }

    @Test func aFailedInstallKeepsTheOfferAndDoesNotRelaunch() async {
        let error = CoreError.http(status: 502, message: "下载更新包失败")
        let api = FakeUpdateAPI(release: newer, installError: error)
        let relaunches = RelaunchRecorder()
        let updater = makeUpdater(api, relaunches: relaunches)
        await updater.checkNow()

        await updater.install()

        #expect(updater.failure == "下载更新包失败")
        #expect(updater.offer == newer)
        #expect(updater.phase == .idle)
        #expect(relaunches.count == 0)
    }

    @Test func aFailedRelaunchForgetsTheOfferAndSaysWhatToDo() async {
        let api = FakeUpdateAPI(release: newer)
        let updater = Updater(api: api, currentVersion: "0.2.1", checksAtLaunch: true) {
            throw CoreError.unavailable("no workspace")
        }
        await updater.checkNow()

        await updater.install()

        #expect(updater.report == UpdateText.relaunchFailed)
        #expect(updater.offer == nil)
        #expect(updater.phase == .idle)
    }

    @Test func installWithoutAnOfferDoesNothing() async {
        let api = FakeUpdateAPI(release: nil)
        let updater = makeUpdater(api)

        await updater.install()

        #expect(await api.installs == 0)
    }

    @Test func aSecondInstallDoesNotStartWhileTheFirstRuns() async {
        let api = FakeUpdateAPI(release: newer, pausesInstall: true)
        let relaunches = RelaunchRecorder()
        let updater = makeUpdater(api, relaunches: relaunches)
        await updater.checkNow()

        let first = Task { await updater.install() }
        while await api.installs == 0 {
            await Task.yield()
        }
        await updater.install()
        #expect(await api.installs == 1)

        await api.finishInstall()
        await first.value
        #expect(relaunches.count == 1)
    }

    @Test func thePromptSaysTheVersionsAndTheNotes() {
        #expect(UpdateText.prompt(newer) == "studyPal 0.2.2 已发布（当前 0.2.1）。现在更新吗？\n\n修复若干问题")
        let withoutNotes = UpdateInfo(version: "0.2.2", notes: nil, current: "0.2.1")
        #expect(UpdateText.prompt(withoutNotes) == "studyPal 0.2.2 已发布（当前 0.2.1）。现在更新吗？")
    }
}
#endif
