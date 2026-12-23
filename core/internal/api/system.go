package api

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/BurstWhite/studyPal/core/internal/db"
	"github.com/BurstWhite/studyPal/core/internal/fault"
	"github.com/BurstWhite/studyPal/core/internal/zju"
)

func (s *server) systemRoutes(routes *gin.RouterGroup) {
	routes.GET("/health", handle(s.health))
	routes.GET("/overview", handle(s.overview))
	routes.POST("/open-external", handle(s.openExternal))
}

// health is the liveness probe the desktop shell uses at startup.
func (s *server) health(c *gin.Context) error {
	return reply(c, http.StatusOK, struct {
		OK      bool   `json:"ok"`
		App     string `json:"app"`
		BuiltAt string `json:"builtAt"`
		Version string `json:"version"`
	}{true, "studypal", s.config.BuiltAt, s.config.Version})
}

type overview struct {
	Events          int `json:"events"`
	OpenAssignments int `json:"openAssignments"`
	StudyBlocks     int `json:"studyBlocks"`
	StudyBlocksDone int `json:"studyBlocksDone"`
	Providers       int `json:"providers"`
}

func (s *server) overview(c *gin.Context) error {
	var result overview
	counts := []struct {
		into  *int
		query string
	}{
		{&result.Events, "SELECT count(*) FROM events"},
		{&result.OpenAssignments, "SELECT count(*) FROM assignments WHERE status = 'open'"},
		{&result.StudyBlocks, "SELECT count(*) FROM study_blocks"},
		{&result.StudyBlocksDone, "SELECT count(*) FROM study_blocks WHERE done = 1"},
		{&result.Providers, "SELECT count(*) FROM providers"},
	}
	for _, count := range counts {
		n, err := db.Count(s.conn, count.query)
		if err != nil {
			return err
		}
		*count.into = n
	}
	return reply(c, http.StatusOK, result)
}

// openExternal opens a page in the user's browser. The app window only shows
// studyPal itself, so links to the course platform go through here.
func (s *server) openExternal(c *gin.Context) error {
	body, _ := jsonBody(c)
	address, _ := body["url"].(string)
	if !zju.IsOpenableURL(address) {
		return fault.Bad("只能打开浙大站点的链接")
	}
	if err := s.host.OpenURL(address); err != nil {
		return fault.With(http.StatusInternalServerError, "无法打开浏览器")
	}
	return reply(c, http.StatusOK, okBody{true})
}
