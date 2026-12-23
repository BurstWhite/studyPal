package api

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/BurstWhite/studyPal/core/internal/fault"
	"github.com/BurstWhite/studyPal/core/internal/schedule"
)

func (s *server) assignmentRoutes(routes *gin.RouterGroup) {
	routes.GET("/assignments", handle(s.listAssignments))
	routes.POST("/assignments", handle(s.createAssignment))
	routes.PATCH("/assignments/:id", handle(s.setAssignmentStatus))
	routes.DELETE("/assignments/:id", handle(s.deleteAssignment))
}

func (s *server) listAssignments(c *gin.Context) error {
	assignments, err := schedule.ListAssignments(s.conn)
	if err != nil {
		return err
	}
	return reply(c, http.StatusOK, assignments)
}

func (s *server) createAssignment(c *gin.Context) error {
	body, err := jsonBody(c)
	if err != nil {
		return err
	}
	if body == nil {
		return fault.Bad("请求内容不是有效的 JSON")
	}
	id, err := schedule.CreateAssignment(s.conn, body)
	if err != nil {
		return err
	}
	s.calendar.Changed()
	return reply(c, http.StatusCreated, struct {
		ID int64 `json:"id"`
	}{id})
}

func (s *server) setAssignmentStatus(c *gin.Context) error {
	id, ok := parseID(c.Param("id"))
	// Every problem with the body gets the same answer, so a body that is
	// not JSON needs no separate message.
	body, _ := jsonBody(c)
	status, _ := body["status"].(string)
	if !ok {
		return fault.Bad("需要有效的作业编号和状态")
	}
	if err := schedule.SetAssignmentStatus(s.conn, id, status); err != nil {
		return err
	}
	s.calendar.Changed()
	return reply(c, http.StatusOK, okBody{true})
}

func (s *server) deleteAssignment(c *gin.Context) error {
	id, ok := parseID(c.Param("id"))
	if !ok {
		return fault.Bad("无效的作业编号")
	}
	if err := schedule.DeleteAssignment(s.conn, id); err != nil {
		return err
	}
	s.calendar.Changed()
	return reply(c, http.StatusOK, okBody{true})
}
