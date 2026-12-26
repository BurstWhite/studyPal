package api

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

func (s *server) updateRoutes(routes *gin.RouterGroup) {
	routes.GET("/update", handle(s.checkUpdate))
	routes.POST("/update/install", handle(s.installUpdate))
}

// checkUpdate replies null when the app is up to date.
func (s *server) checkUpdate(c *gin.Context) error {
	release, err := s.update.Check(c.Request.Context())
	if err != nil {
		return err
	}
	return reply(c, http.StatusOK, release)
}

// installUpdate replaces the app on disk; the app then relaunches itself.
func (s *server) installUpdate(c *gin.Context) error {
	if err := s.update.Install(c.Request.Context()); err != nil {
		return err
	}
	return reply(c, http.StatusOK, okBody{true})
}
