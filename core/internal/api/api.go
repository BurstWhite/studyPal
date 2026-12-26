// Package api is studyPal's HTTP API: the routes the app calls, on Gin.
package api

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"regexp"
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/BurstWhite/studyPal/core/internal/db"
	"github.com/BurstWhite/studyPal/core/internal/fault"
	"github.com/BurstWhite/studyPal/core/internal/host"
	"github.com/BurstWhite/studyPal/core/internal/jsonx"
	"github.com/BurstWhite/studyPal/core/internal/llm"
	"github.com/BurstWhite/studyPal/core/internal/syscal"
	"github.com/BurstWhite/studyPal/core/internal/update"
	"github.com/BurstWhite/studyPal/core/internal/usage"
	"github.com/BurstWhite/studyPal/core/internal/zju"
)

// Config describes the app the API runs in.
type Config struct {
	DatabasePath string `json:"databasePath"`
	// SupportDir holds files besides the database, such as the script that
	// records Claude Code's usage.
	SupportDir string `json:"supportDir"`
	Version    string `json:"version"`
	BuiltAt    string `json:"builtAt"`
	// Desktop adds the routes that only make sense on a Mac.
	Desktop bool `json:"desktop"`
	// AppPath is the running .app bundle, which updates replace.
	AppPath string `json:"appPath"`
}

type server struct {
	config   Config
	host     host.Host
	conn     *sql.DB
	calendar *syscal.Service
	zju      *zju.Service
	llm      *llm.Service
	usage    *usage.Service
	update   *update.Service
}

// New opens the database and returns the API.
func New(config Config, h host.Host) (http.Handler, error) {
	conn, err := db.Open(config.DatabasePath)
	if err != nil {
		return nil, err
	}
	// One transport serves every call out of the app, so all of them honour
	// the system proxy.
	transport := host.Transport(h)
	calendar := syscal.New(conn, h.Calendar)
	s := &server{
		config:   config,
		host:     h,
		conn:     conn,
		calendar: calendar,
		zju:      zju.New(conn, h, transport),
		llm:      llm.New(conn, h, transport, calendar.Changed),
		usage: usage.New(config.SupportDir,
			toolHome("STUDYPAL_CLAUDE_HOME", ".claude"), toolHome("STUDYPAL_CODEX_HOME", ".codex")),
		update: update.New(config.Version, config.AppPath, transport),
	}

	gin.SetMode(gin.ReleaseMode)
	engine := gin.New()
	// Unknown paths are 404s, not redirects to a guessed path.
	engine.RedirectTrailingSlash = false
	engine.RedirectFixedPath = false
	engine.Use(gin.CustomRecovery(func(c *gin.Context, _ any) {
		fail(c, errors.New("内部错误"))
	}))
	engine.HandleMethodNotAllowed = true
	engine.NoRoute(func(c *gin.Context) { fail(c, fault.NotFound("not found")) })
	engine.NoMethod(methodNotAllowed)

	api := engine.Group("/api")
	s.systemRoutes(api)
	s.calendarRoutes(api)
	s.assignmentRoutes(api)
	s.studyRoutes(api)
	s.zjuRoutes(api)
	s.providerRoutes(api)
	s.chatRoutes(api)
	if config.Desktop {
		s.usageRoutes(api)
		s.updateRoutes(api)
	}
	return engine, nil
}

// okBody is the reply to a change that has nothing else to report.
type okBody struct {
	OK bool `json:"ok"`
}

const jsonType = "application/json;charset=utf-8"

// methodNotAllowed answers a method that the path does not take.
func methodNotAllowed(c *gin.Context) {
	fail(c, fault.With(http.StatusMethodNotAllowed, "method not allowed"))
}

// handle adapts a handler that returns its failure, so the error becomes the reply.
func handle(h func(*gin.Context) error) gin.HandlerFunc {
	return func(c *gin.Context) {
		if err := h(c); err != nil {
			fail(c, err)
		}
	}
}

// reply sends v as JSON.
func reply(c *gin.Context, status int, v any) error {
	body, err := jsonx.Marshal(v)
	if err != nil {
		return err
	}
	c.Data(status, jsonType, body)
	return nil
}

// fail reports an error: faults with their own status, anything else as 500.
func fail(c *gin.Context, err error) {
	status := http.StatusInternalServerError
	var known *fault.Error
	if errors.As(err, &known) {
		status = known.Status
	} else {
		log.Printf("%s %s: %v", c.Request.Method, c.Request.URL.Path, err)
	}
	c.Abort()
	c.Data(status, jsonType, []byte(jsonx.String(gin.H{"error": err.Error()})))
}

// jsonBody decodes a JSON request body. It fails when the body is not JSON.
// A body that is JSON but not an object gives nil. An array gives an object
// with no fields, which is what the old code saw when it read a property.
func jsonBody(c *gin.Context) (map[string]any, error) {
	data, err := io.ReadAll(c.Request.Body)
	var value any
	if err == nil {
		err = json.Unmarshal(data, &value)
	}
	if err != nil {
		return nil, fault.Bad("请求内容不是有效的 JSON")
	}
	switch v := value.(type) {
	case map[string]any:
		return v, nil
	case []any:
		return map[string]any{}, nil
	}
	return nil, nil
}

var digits = regexp.MustCompile(`^\d+$`)

// parseID reads an id from the path. Only digits count, as in the old API.
func parseID(text string) (int64, bool) {
	if !digits.MatchString(text) {
		return 0, false
	}
	// A number too large for an int64 comes back as the largest one, which
	// is no row's id, so the lookup finds nothing.
	id, _ := strconv.ParseInt(text, 10, 64)
	return id, true
}
