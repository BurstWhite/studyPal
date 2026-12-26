import Foundation

/// What the ZJU account section says about syncs, and how it reads the captcha picture.
nonisolated enum ZJUText {
    /// The result of the latest sync of a part, at the right of its row: how many items it
    /// stored, or that it failed or has never run.
    static func syncResult(_ entry: SyncLogEntry?, unit: String) -> String {
        guard let entry else { return "还没有同步过" }
        guard entry.ok else { return "同步失败" }
        return "\(entry.itemCount ?? 0) \(unit)"
    }

    /// The line under the result: when the part last ran, and for a failure why. Nil when it never ran.
    static func syncDetail(_ entry: SyncLogEntry?) -> String? {
        guard let entry else { return nil }
        let when = SettingsText.shortTime(entry.finishedAt)
        guard entry.ok else { return "\(when) · \(entry.message ?? "未知原因")" }
        return "\(when) 同步"
    }

    /// The parts of a sync that did not finish, each as its name and reason.
    static func problems(in result: SyncResult) -> [String] {
        let parts = [
            ("课表", result.timetable),
            ("考试", result.exams),
            ("作业", result.assignments),
        ]
        return parts.compactMap { name, part in
            part.ok ? nil : "\(name)：\(part.message ?? "未知原因")"
        }
    }

    /// The picture bytes of a base64 `data:` URL, or nil when the URL is not one.
    static func captchaImage(from dataURL: String) -> Data? {
        guard dataURL.hasPrefix("data:"), let range = dataURL.range(of: ";base64,") else { return nil }
        return Data(base64Encoded: String(dataURL[range.upperBound...]))
    }
}
