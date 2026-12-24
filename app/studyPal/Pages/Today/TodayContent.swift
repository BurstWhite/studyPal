import SwiftUI

/// The body of the 今天 page at one moment. On a wide Mac window the timeline and
/// the deadlines sit beside a narrower column of progress, exams and the assistant;
/// otherwise everything is one column.
struct TodayContent: View {
    let now: Date
    /// The width of the page, margins included.
    let width: CGFloat
    let data: TodayData

    @Environment(AppModel.self) private var model

    /// The page width at which the two columns fit: a main column of about 440 pt, the 300 pt side column and the margins.
    private static let twoColumnWidth: CGFloat = 800

    var body: some View {
        let schedule = TodaySchedule(events: data.events.value ?? [], blocks: data.blocks.value ?? [], now: now)
        VStack(alignment: .leading, spacing: 16) {
            Text(TodaySchedule.dayLabel(now))
                .font(.callout)
                .foregroundStyle(Palette.mutedText)
            if let problem = data.problem {
                InlineError(message: problem)
            }
            if let error = data.loadError {
                InlineError(message: "无法读取数据：\(error)", retry: retry)
            }
            if data.isLoaded {
                loaded(schedule)
            } else if data.loadError == nil {
                LoadingView()
                    .frame(maxWidth: .infinity, minHeight: 240)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    @ViewBuilder
    private func loaded(_ schedule: TodaySchedule) -> some View {
        let exams = TodaySchedule.exams(data.upcoming.value ?? [], now: now)
        VStack(alignment: .leading, spacing: 16) {
            TodayBanner(
                schedule: schedule,
                tomorrow: TodaySchedule.tomorrowLine(data.upcoming.value ?? [], now: now),
                onOpenCalendar: openCalendar)
            if width >= Self.twoColumnWidth {
                HStack(alignment: .top, spacing: 16) {
                    mainColumn(schedule)
                        .frame(maxWidth: .infinity)
                    sideColumn(exams: exams)
                        .frame(width: 300)
                }
            } else {
                mainColumn(schedule)
                sideColumn(exams: exams)
            }
        }
    }

    @ViewBuilder
    private func mainColumn(_ schedule: TodaySchedule) -> some View {
        VStack(alignment: .leading, spacing: 16) {
            TodayTimelineCard(
                schedule: schedule,
                savingBlocks: data.savingBlocks,
                onToggle: { block, done in
                    Task { await data.setDone(block, done, model: model) }
                })
            TodayDueSoonCard(
                items: TodaySchedule.dueSoon(data.assignments.value ?? [], now: now),
                now: now,
                loaded: data.assignments.value != nil,
                onPlan: { item in model.openChat(sending: Prompts.plan(for: item)) })
        }
    }

    @ViewBuilder
    private func sideColumn(exams: [UpcomingExam]) -> some View {
        VStack(alignment: .leading, spacing: 16) {
            TodayWeekCard(week: data.progress.value?.week, onShowProgress: showProgress)
            if !exams.isEmpty {
                TodayExamsCard(exams: exams)
            }
            TodayAssistantCard(onAsk: {
                model.openChat(sending: Prompts.evening)
            })
        }
    }

    private func retry() {
        Task { await data.load(day: Dates.startOfDay(now), core: model.core) }
    }

    private func openCalendar() {
        model.open(.calendar)
    }

    /// The Mac has a progress page of its own; the iPhone shows progress under 我的.
    private func showProgress() {
        #if os(macOS)
        model.open(.progress)
        #else
        model.open(.me)
        #endif
    }
}
