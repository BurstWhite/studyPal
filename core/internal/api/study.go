package api

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/BurstWhite/studyPal/core/internal/clock"
	"github.com/BurstWhite/studyPal/core/internal/fault"
	"github.com/BurstWhite/studyPal/core/internal/schedule"
)

func (s *server) studyRoutes(routes *gin.RouterGroup) {
	routes.GET("/study-blocks", handle(s.listStudyBlocks))
	routes.PATCH("/study-blocks/:id", handle(s.updateStudyBlock))
	routes.DELETE("/study-blocks/:id", handle(s.deleteStudyBlock))
	routes.GET("/progress", handle(s.progress))
}

func (s *server) listStudyBlocks(c *gin.Context) error {
	from, fromErr := clock.Parse(c.Query("from"))
	to, toErr := clock.Parse(c.Query("to"))
	if fromErr != nil || toErr != nil || !to.After(from) {
		return fault.Bad("需要有效的 from 和 to 时间参数")
	}
	blocks, err := schedule.ListBlocks(s.conn, from, to)
	if err != nil {
		return err
	}
	return reply(c, http.StatusOK, blocks)
}

func (s *server) updateStudyBlock(c *gin.Context) error {
	id, ok := parseID(c.Param("id"))
	if !ok {
		return fault.Bad("无效的学习块编号")
	}
	// A body that is not an object asks for no change, which is refused below.
	body, _ := jsonBody(c)
	change, err := schedule.ParseBlockChange(body)
	if err != nil {
		return err
	}
	if err := schedule.UpdateBlock(s.conn, id, change, time.Now()); err != nil {
		return err
	}
	s.calendar.Changed()
	return reply(c, http.StatusOK, okBody{true})
}

func (s *server) deleteStudyBlock(c *gin.Context) error {
	id, ok := parseID(c.Param("id"))
	if !ok {
		return fault.Bad("无效的学习块编号")
	}
	found, err := schedule.DeleteBlock(s.conn, id)
	if err != nil {
		return err
	}
	if !found {
		return fault.NotFound("学习块不存在")
	}
	s.calendar.Changed()
	return reply(c, http.StatusOK, okBody{true})
}

func (s *server) progress(c *gin.Context) error {
	progress, err := schedule.ReadProgress(s.conn, time.Now())
	if err != nil {
		return err
	}
	return reply(c, http.StatusOK, progress)
}
