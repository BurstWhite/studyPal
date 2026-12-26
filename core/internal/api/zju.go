package api

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

func (s *server) zjuRoutes(routes *gin.RouterGroup) {
	routes.GET("/zju/account", handle(s.zjuAccount))
	routes.PUT("/zju/account", handle(s.saveZjuAccount))
	routes.DELETE("/zju/account", handle(s.removeZjuAccount))
	routes.POST("/zju/sync", handle(s.syncZju))
}

func (s *server) zjuAccount(c *gin.Context) error {
	account, err := s.zju.Account()
	if err != nil {
		return err
	}
	return reply(c, http.StatusOK, account)
}

// saveZjuAccount signs in with the account before anything is saved; the
// service refuses an empty username or password.
func (s *server) saveZjuAccount(c *gin.Context) error {
	body, _ := jsonBody(c)
	username, _ := body["username"].(string)
	password, _ := body["password"].(string)
	if err := s.zju.SaveAccount(strings.TrimSpace(username), password); err != nil {
		return err
	}
	return s.zjuAccount(c)
}

func (s *server) removeZjuAccount(c *gin.Context) error {
	if err := s.zju.RemoveAccount(); err != nil {
		return err
	}
	return s.zjuAccount(c)
}

// syncZju runs a sync with the saved account. A captcha answer, if the
// timetable asked for one, is passed on.
func (s *server) syncZju(c *gin.Context) error {
	body, _ := jsonBody(c)
	captcha, _ := body["captcha"].(string)
	result, err := s.zju.Sync(strings.TrimSpace(captcha))
	if err != nil {
		return err
	}
	s.calendar.Changed()
	return reply(c, http.StatusOK, result)
}
