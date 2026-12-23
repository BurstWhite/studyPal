import SwiftUI

/// Exams starting within the lookahead, soonest first. Exams within three days are urgent.
struct TodayExamsCard: View {
    let exams: [UpcomingExam]

    var body: some View {
        SectionCard("\(TodaySchedule.examLookaheadDays) 天内的考试", systemImage: "graduationcap") {
            VStack(alignment: .leading, spacing: 12) {
                ForEach(exams) { exam in
                    AdaptiveRow {
                        VStack(alignment: .leading, spacing: 3) {
                            Text(exam.title)
                                .font(.body.weight(.medium))
                                .compactLineLimit(2)
                            Text(exam.detail)
                                .font(.caption.monospacedDigit())
                                .foregroundStyle(Palette.mutedText)
                                .compactLineLimit(1)
                        }
                        .frame(maxWidth: .infinity, alignment: .leading)
                        Tag(exam.dayText, tone: exam.isUrgent ? .danger : .warn)
                    }
                }
            }
        }
    }
}
