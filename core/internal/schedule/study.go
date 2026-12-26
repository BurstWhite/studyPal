package schedule

import (
	"database/sql"
	"math"
	"sort"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"

	"github.com/BurstWhite/studyPal/core/internal/clock"
	"github.com/BurstWhite/studyPal/core/internal/db"
	"github.com/BurstWhite/studyPal/core/internal/fault"
)

// Block is a stretch of time planned for an assignment or for revision.
type Block struct {
	ID              int64   `json:"id"`
	AssignmentID    *int64  `json:"assignmentId"`
	AssignmentTitle *string `json:"assignmentTitle"`
	Course          *string `json:"course"`
	Title           string  `json:"title"`
	Start           string  `json:"start"`
	End             string  `json:"end"`
	Minutes         int     `json:"minutes"`
	Done            bool    `json:"done"`

	From      time.Time `json:"-"`
	To        time.Time `json:"-"`
	Reminders *string   `json:"-"`
}

func allBlocks(q db.Q) ([]Block, error) {
	return db.All(q, func(scan func(...any) error) (b Block, err error) {
		if err = scan(&b.ID, &b.AssignmentID, &b.AssignmentTitle, &b.Course, &b.Title,
			&b.Start, &b.End, &b.Minutes, &b.Done, &b.Reminders); err != nil {
			return b, err
		}
		if b.From, err = clock.Parse(b.Start); err != nil {
			return b, err
		}
		if b.To, err = clock.Parse(b.End); err != nil {
			return b, err
		}
		b.Start, b.End = clock.ISO(b.From), clock.ISO(b.To)
		return b, nil
	}, `SELECT b.id, b.assignment_id, a.title, a.course, b.title, b.starts_at, b.ends_at,
		b.estimated_minutes, b.done, b.reminders
		FROM study_blocks b LEFT JOIN assignments a ON a.id = b.assignment_id`)
}

// ListBlocks returns the blocks overlapping [from, to), by start time. Stored
// times carry offsets, so overlap is checked on parsed instants.
func ListBlocks(q db.Q, from, to time.Time) ([]Block, error) {
	all, err := allBlocks(q)
	if err != nil {
		return nil, err
	}
	blocks := []Block{}
	for _, block := range all {
		if block.From.Before(to) && block.To.After(from) {
			blocks = append(blocks, block)
		}
	}
	sort.SliceStable(blocks, func(a, b int) bool { return blocks[a].Start < blocks[b].Start })
	return blocks, nil
}

// BlockChange is a validated edit; nil and empty fields stay as they are.
type BlockChange struct {
	Done             *bool
	Title            string
	StartsAt, EndsAt string
	Minutes          int
}

// Minutes between two instants, rounded.
func Minutes(from, to time.Time) int { return int(math.Round(to.Sub(from).Minutes())) }

// ParseBlockChange validates a request body for editing a block.
func ParseBlockChange(raw map[string]any) (change BlockChange, err error) {
	if value, present := raw["done"]; present {
		done, ok := value.(bool)
		if !ok {
			return change, fault.Bad("done 必须是布尔值")
		}
		change.Done = &done
	}
	if value, present := raw["title"]; present {
		title, _ := value.(string)
		if change.Title = strings.TrimSpace(title); change.Title == "" {
			return change, fault.Bad("标题不能为空")
		}
	}
	startValue, hasStart := raw["startsAt"]
	endValue, hasEnd := raw["endsAt"]
	if hasStart || hasEnd {
		change.StartsAt, _ = startValue.(string)
		change.EndsAt, _ = endValue.(string)
		start, startErr := clock.Parse(change.StartsAt)
		end, endErr := clock.Parse(change.EndsAt)
		if startErr != nil || endErr != nil {
			return change, fault.Bad("需要同时提供有效的开始和结束时间")
		}
		if !end.After(start) {
			return change, fault.Bad("结束时间必须晚于开始时间")
		}
		change.Minutes = Minutes(start, end)
	}
	if change == (BlockChange{}) {
		return change, fault.Bad("没有要修改的内容")
	}
	return change, nil
}

// SetBlockDone marks a block; it returns false when the block does not exist.
func SetBlockDone(q db.Q, id int64, done bool, now time.Time) (bool, error) {
	var doneAt *string
	if done {
		at := clock.ISO(now)
		doneAt = &at
	}
	changed, err := db.Exec(q, "UPDATE study_blocks SET done = ?, done_at = ? WHERE id = ?", done, doneAt, id)
	return changed > 0, err
}

// UpdateBlock applies an edit.
func UpdateBlock(conn *sql.DB, id int64, change BlockChange, now time.Time) error {
	return db.Tx(conn, func(tx db.Q) error {
		if n, err := db.Count(tx, "SELECT count(*) FROM study_blocks WHERE id = ?", id); err != nil {
			return err
		} else if n == 0 {
			return fault.NotFound("学习块不存在")
		}
		if change.Done != nil {
			if _, err := SetBlockDone(tx, id, *change.Done, now); err != nil {
				return err
			}
		}
		if change.Title != "" {
			if _, err := tx.Exec("UPDATE study_blocks SET title = ? WHERE id = ?", change.Title, id); err != nil {
				return err
			}
		}
		if change.StartsAt != "" {
			if _, err := tx.Exec("UPDATE study_blocks SET starts_at = ?, ends_at = ?, estimated_minutes = ? WHERE id = ?",
				change.StartsAt, change.EndsAt, change.Minutes, id); err != nil {
				return err
			}
		}
		return nil
	})
}

// DeleteBlock removes a block; it returns false when it does not exist.
func DeleteBlock(q db.Q, id int64) (bool, error) {
	changed, err := db.Exec(q, "DELETE FROM study_blocks WHERE id = ?", id)
	return changed > 0, err
}

// CourseProgress sums up one course.
type CourseProgress struct {
	Course          string `json:"course"`
	OpenAssignments int    `json:"openAssignments"`
	Blocks          int    `json:"blocks"`
	BlocksDone      int    `json:"blocksDone"`
}

// ProgressAssignment is a dated open assignment and the blocks planned for it.
type ProgressAssignment struct {
	ID         int64   `json:"id"`
	Course     *string `json:"course"`
	Title      string  `json:"title"`
	DueAt      string  `json:"dueAt"`
	Blocks     int     `json:"blocks"`
	BlocksDone int     `json:"blocksDone"`
}

// Week sums up the blocks that start in the current week, Monday to Sunday,
// Beijing time.
type Week struct {
	Start       string `json:"start"`
	Blocks      int    `json:"blocks"`
	BlocksDone  int    `json:"blocksDone"`
	Minutes     int    `json:"minutes"`
	MinutesDone int    `json:"minutesDone"`
}

// Progress is the overview shown to the user.
type Progress struct {
	Week    Week             `json:"week"`
	Courses []CourseProgress `json:"courses"`
	// Overdue are open assignments past their deadline, Upcoming those due
	// within the next seven days.
	Overdue  []ProgressAssignment `json:"overdue"`
	Upcoming []ProgressAssignment `json:"upcoming"`
}

// WeekStart is Monday 00:00 Beijing time of the week containing now.
func WeekStart(now time.Time) time.Time {
	midnight := clock.BeijingMidnight(now)
	return midnight.AddDate(0, 0, -(int(midnight.Weekday())+6)%7)
}

// ReadProgress computes the overview as of now.
func ReadProgress(q db.Q, now time.Time) (Progress, error) {
	start := WeekStart(now)
	progress := Progress{
		Week:    Week{Start: clock.ISO(start)},
		Courses: []CourseProgress{}, Overdue: []ProgressAssignment{}, Upcoming: []ProgressAssignment{},
	}
	blocks, err := allBlocks(q)
	if err != nil {
		return progress, err
	}
	type open struct {
		ProgressAssignment
		due *string
	}
	assignments, err := db.All(q, func(scan func(...any) error) (a open, err error) {
		err = scan(&a.ID, &a.Course, &a.Title, &a.due)
		return a, err
	}, "SELECT id, course, title, due_at FROM assignments WHERE status = 'open' ORDER BY due_at, id")
	if err != nil {
		return progress, err
	}

	index := map[string]int{}
	courseOf := func(name *string) *CourseProgress {
		course := "未归类"
		if name != nil {
			course = *name
		}
		at, known := index[course]
		if !known {
			at = len(progress.Courses)
			index[course] = at
			progress.Courses = append(progress.Courses, CourseProgress{Course: course})
		}
		return &progress.Courses[at]
	}
	for _, assignment := range assignments {
		courseOf(assignment.Course).OpenAssignments++
	}

	type tally struct{ blocks, done int }
	perAssignment := map[int64]tally{}
	end := start.AddDate(0, 0, 7)
	for _, block := range blocks {
		if !block.From.Before(start) && block.From.Before(end) {
			progress.Week.Blocks++
			progress.Week.Minutes += block.Minutes
			if block.Done {
				progress.Week.BlocksDone++
				progress.Week.MinutesDone += block.Minutes
			}
		}
		// Blocks not tied to an assignment have no course to count under.
		if block.AssignmentID == nil {
			continue
		}
		counts, course := perAssignment[*block.AssignmentID], courseOf(block.Course)
		counts.blocks++
		course.Blocks++
		if block.Done {
			counts.done++
			course.BlocksDone++
		}
		perAssignment[*block.AssignmentID] = counts
	}

	soon := now.Add(7 * clock.Day)
	for _, assignment := range assignments {
		if assignment.due == nil {
			continue
		}
		due, err := clock.Parse(*assignment.due)
		if err != nil {
			return progress, err
		}
		item := assignment.ProgressAssignment
		item.DueAt = clock.ISO(due)
		item.Blocks, item.BlocksDone = perAssignment[item.ID].blocks, perAssignment[item.ID].done
		if !due.After(now) {
			progress.Overdue = append(progress.Overdue, item)
		} else if !due.After(soon) {
			progress.Upcoming = append(progress.Upcoming, item)
		}
	}

	pinyin := collate.New(language.Chinese)
	sort.SliceStable(progress.Courses, func(a, b int) bool {
		x, y := progress.Courses[a], progress.Courses[b]
		if x.OpenAssignments != y.OpenAssignments {
			return x.OpenAssignments > y.OpenAssignments
		}
		return compareNames(pinyin, x.Course, y.Course) < 0
	})
	return progress, nil
}

// compareNames orders names as zh-CN does: Chinese by pinyin and ahead of other
// letters. The collator alone puts Latin letters first, so names that differ
// first in a Chinese character and a letter are decided here.
func compareNames(pinyin *collate.Collator, a, b string) int {
	x, y := []rune(a), []rune(b)
	for i := range min(len(x), len(y)) {
		if x[i] == y[i] {
			continue
		}
		if unicode.IsLetter(x[i]) && unicode.IsLetter(y[i]) {
			hanX, hanY := unicode.Is(unicode.Han, x[i]), unicode.Is(unicode.Han, y[i])
			if hanX && !hanY {
				return -1
			}
			if hanY && !hanX {
				return 1
			}
		}
		break
	}
	return pinyin.CompareString(a, b)
}
