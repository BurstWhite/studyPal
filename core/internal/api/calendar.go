package api

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/BurstWhite/studyPal/core/internal/clock"
	"github.com/BurstWhite/studyPal/core/internal/fault"
	"github.com/BurstWhite/studyPal/core/internal/schedule"
)

// maxRangeDays limits how long a span of days the calendar lists at once.
const maxRangeDays = 400

func (s *server) calendarRoutes(routes *gin.RouterGroup) {
	routes.GET("/events", handle(s.listEvents))
	routes.POST("/events", handle(s.createEvent))
	// "clear" is a path of its own, but it would also match ":id", so the
	// methods it does not take are refused here instead of reaching those routes.
	routes.GET("/events/clear", handle(s.countEvents))
	routes.POST("/events/clear", handle(s.clearEvents))
	routes.PUT("/events/clear", methodNotAllowed)
	routes.DELETE("/events/clear", methodNotAllowed)
	routes.PUT("/events/:id", handle(s.updateEvent))
	routes.DELETE("/events/:id", handle(s.deleteEvent))

	routes.GET("/system-calendar", handle(s.systemCalendarStatus))
	routes.PUT("/system-calendar", handle(s.setSystemCalendar))
	routes.POST("/system-calendar/clear", handle(s.clearSystemCalendar))
	routes.POST("/system-calendar/push", handle(s.pushSystemCalendar))
}

func (s *server) listEvents(c *gin.Context) error {
	from, fromErr := clock.Parse(c.Query("from"))
	to, toErr := clock.Parse(c.Query("to"))
	if fromErr != nil || toErr != nil {
		return fault.Bad("需要 from 和 to 两个时间参数")
	}
	days := to.Sub(from).Hours() / 24
	if days <= 0 || days > maxRangeDays {
		return fault.Bad("时间范围必须在 0 到 %d 天之间", maxRangeDays)
	}
	entries, err := schedule.ListEntries(s.conn, from, to)
	if err != nil {
		return err
	}
	return reply(c, http.StatusOK, entries)
}

func (s *server) createEvent(c *gin.Context) error {
	input, err := eventInput(c)
	if err != nil {
		return err
	}
	id, err := schedule.CreateEvent(s.conn, input)
	if err != nil {
		return err
	}
	s.calendar.Changed()
	return reply(c, http.StatusCreated, struct {
		ID int64 `json:"id"`
	}{id})
}

// eventInput reads and validates the body of an event write.
func eventInput(c *gin.Context) (schedule.EventInput, error) {
	body, err := jsonBody(c)
	if err != nil {
		return schedule.EventInput{}, err
	}
	return schedule.ParseEventInput(body)
}

func (s *server) updateEvent(c *gin.Context) error {
	id, ok := parseID(c.Param("id"))
	if !ok {
		return fault.Bad("无效的日程编号")
	}
	input, err := eventInput(c)
	if err != nil {
		return err
	}
	if err := schedule.UpdateEvent(s.conn, id, input); err != nil {
		return err
	}
	s.calendar.Changed()
	return reply(c, http.StatusOK, okBody{true})
}

func (s *server) deleteEvent(c *gin.Context) error {
	id, ok := parseID(c.Param("id"))
	if !ok {
		return fault.Bad("无效的日程编号")
	}
	if err := schedule.DeleteEvent(s.conn, id); err != nil {
		return err
	}
	s.calendar.Changed()
	return reply(c, http.StatusOK, okBody{true})
}

func (s *server) countEvents(c *gin.Context) error {
	counts, err := schedule.CountEvents(s.conn)
	if err != nil {
		return err
	}
	return reply(c, http.StatusOK, counts)
}

func (s *server) clearEvents(c *gin.Context) error {
	// A body that is not an object has no scope, so the scope check rejects it.
	body, _ := jsonBody(c)
	scope, _ := body["scope"].(string)
	deleted, err := schedule.ClearEvents(s.conn, scope)
	if err != nil {
		return err
	}
	if deleted > 0 {
		s.calendar.Changed()
	}
	return reply(c, http.StatusOK, struct {
		Deleted int64 `json:"deleted"`
	}{deleted})
}

func (s *server) systemCalendarStatus(c *gin.Context) error {
	status, err := s.calendar.Status()
	if err != nil {
		return err
	}
	return reply(c, http.StatusOK, status)
}

func (s *server) setSystemCalendar(c *gin.Context) error {
	body, _ := jsonBody(c)
	enabled, ok := body["enabled"].(bool)
	if !ok {
		return fault.Bad("需要 enabled 字段")
	}
	if err := s.calendar.SetEnabled(enabled); err != nil {
		return err
	}
	// Switching on pushes at once, which is when macOS asks for calendar access.
	if enabled {
		if err := s.calendar.Push(c.Request.Context(), true); err != nil {
			return err
		}
	}
	return s.systemCalendarStatus(c)
}

func (s *server) clearSystemCalendar(c *gin.Context) error {
	result, err := s.calendar.Clear(c.Request.Context())
	if err != nil {
		return err
	}
	if !result.OK {
		return fault.With(http.StatusInternalServerError, "%s", result.Message)
	}
	return s.systemCalendarStatus(c)
}

func (s *server) pushSystemCalendar(c *gin.Context) error {
	if err := s.calendar.Push(c.Request.Context(), true); err != nil {
		return err
	}
	return s.systemCalendarStatus(c)
}
