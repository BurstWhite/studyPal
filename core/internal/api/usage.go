package api

import (
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/BurstWhite/studyPal/core/internal/fault"
)

// toolHome is where a coding tool keeps its files: the folder named by an
// environment variable, for tests and development, or its usual place.
func toolHome(variable, folder string) string {
	if path := os.Getenv(variable); path != "" {
		return path
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, folder)
}

func (s *server) usageRoutes(routes *gin.RouterGroup) {
	routes.GET("/usage", handle(s.readUsage))
	routes.GET("/usage/claude-bridge/preview", handle(s.previewBridge))
	routes.POST("/usage/claude-bridge", handle(s.installBridge))
	routes.DELETE("/usage/claude-bridge", handle(s.uninstallBridge))
}

func (s *server) readUsage(c *gin.Context) error {
	report, err := s.usage.Read(time.Now())
	if err != nil {
		return err
	}
	return reply(c, http.StatusOK, report)
}

// previewBridge tells what enabling Claude Code's rate limits would change;
// it changes nothing.
func (s *server) previewBridge(c *gin.Context) error {
	preview, err := s.usage.PreviewBridge()
	if err != nil {
		return err
	}
	return reply(c, http.StatusOK, preview)
}

// installBridge edits Claude Code's settings file, so it must be an explicit,
// confirmed request: the body has to carry {"consent": true}.
func (s *server) installBridge(c *gin.Context) error {
	body, _ := jsonBody(c)
	if body["consent"] != true {
		return fault.Bad("需要明确同意才能修改 Claude Code 的设置")
	}
	backup, err := s.usage.InstallBridge(time.Now())
	if err != nil {
		return err
	}
	return reply(c, http.StatusOK, struct {
		Backup *string `json:"backup"`
	}{backup})
}

func (s *server) uninstallBridge(c *gin.Context) error {
	if err := s.usage.UninstallBridge(); err != nil {
		return err
	}
	return reply(c, http.StatusOK, okBody{true})
}
