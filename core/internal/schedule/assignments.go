package schedule

import (
	"encoding/json"
	"slices"
	"strings"

	"github.com/BurstWhite/studyPal/core/internal/clock"
	"github.com/BurstWhite/studyPal/core/internal/db"
	"github.com/BurstWhite/studyPal/core/internal/fault"
)

// Assignment is a piece of coursework.
type Assignment struct {
	ID     int64   `json:"id"`
	Source string  `json:"source"` // manual | courses
	Course *string `json:"course"`
	Title  string  `json:"title"`
	Status string  `json:"status"` // open | done | dismissed
	// URL is the assignment's page on the course platform.
	URL *string `json:"url"`
	// Kind is the platform's activity type, e.g. "homework".
	Kind        *string `json:"kind"`
	Description *string `json:"description"`
	// DueAt is an instant, or null.
	DueAt       *string  `json:"dueAt"`
	Attachments []string `json:"attachments"`
}

// ReadAttachments decodes the stored list of attachment names.
func ReadAttachments(stored *string) ([]string, error) {
	names := []string{}
	if stored == nil || *stored == "" {
		return names, nil
	}
	err := json.Unmarshal([]byte(*stored), &names)
	return names, err
}

// ListAssignments returns open items first (soonest deadline first, undated
// last), then the rest.
func ListAssignments(q db.Q) ([]Assignment, error) {
	return db.All(q, func(scan func(...any) error) (a Assignment, err error) {
		var attachments *string
		if err = scan(&a.ID, &a.Source, &a.Course, &a.Title, &a.DueAt, &a.Status,
			&a.URL, &a.Kind, &a.Description, &attachments); err != nil {
			return a, err
		}
		a.Attachments, err = ReadAttachments(attachments)
		return a, err
	}, `SELECT id, source, course, title, due_at, status, url, kind, description, attachments
		FROM assignments ORDER BY status != 'open', due_at IS NULL, due_at, id`)
}

// CreateAssignment validates and stores a manual assignment.
func CreateAssignment(q db.Q, raw map[string]any) (int64, error) {
	text := func(key string) string {
		value, _ := raw[key].(string)
		return strings.TrimSpace(value)
	}
	title := text("title")
	if title == "" {
		return 0, fault.Bad("标题不能为空")
	}
	var course, dueAt *string
	if name := text("course"); name != "" {
		course = &name
	}
	if value := raw["dueAt"]; value != nil && value != "" {
		at, err := clock.Parse(text("dueAt"))
		if err != nil {
			return 0, fault.Bad("截止时间无效")
		}
		due := clock.ISO(at)
		dueAt = &due
	}
	return db.Insert(q, "INSERT INTO assignments (source, course, title, due_at) VALUES ('manual', ?, ?, ?)",
		course, title, dueAt)
}

// SetAssignmentStatus marks an assignment open, done or dismissed.
func SetAssignmentStatus(q db.Q, id int64, status string) error {
	if !slices.Contains([]string{"open", "done", "dismissed"}, status) {
		return fault.Bad("需要有效的作业编号和状态")
	}
	changed, err := db.Exec(q, "UPDATE assignments SET status = ?, updated_at = datetime('now') WHERE id = ?", status, id)
	if err == nil && changed == 0 {
		return fault.NotFound("作业不存在")
	}
	return err
}

// DeleteAssignment removes an item the user added; synced ones would come back.
func DeleteAssignment(q db.Q, id int64) error {
	source, found, err := db.One(q, scanText, "SELECT source FROM assignments WHERE id = ?", id)
	switch {
	case err != nil:
		return err
	case !found:
		return fault.NotFound("作业不存在")
	case source != "manual":
		return fault.Conflict("同步来的作业不能删除，可以标记为忽略")
	}
	_, err = q.Exec("DELETE FROM assignments WHERE id = ?", id)
	return err
}
