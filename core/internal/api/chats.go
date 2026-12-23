package api

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/BurstWhite/studyPal/core/internal/fault"
	"github.com/BurstWhite/studyPal/core/internal/jsonx"
	"github.com/BurstWhite/studyPal/core/internal/llm"
)

func (s *server) chatRoutes(routes *gin.RouterGroup) {
	routes.GET("/chats", handle(s.listChats))
	routes.POST("/chats", handle(s.createChat))
	routes.GET("/chats/:id", handle(s.getChat))
	routes.PATCH("/chats/:id", handle(s.setChatModel))
	routes.DELETE("/chats/:id", handle(s.deleteChat))
	routes.POST("/chats/:id/messages", handle(s.sendMessage))
	routes.POST("/chat-approvals/:callId", handle(s.answerApproval))
}

func (s *server) listChats(c *gin.Context) error {
	chats, err := s.llm.ListChats()
	if err != nil {
		return err
	}
	return reply(c, http.StatusOK, chats)
}

func (s *server) createChat(c *gin.Context) error {
	body, _ := jsonBody(c)
	provider, model := llm.ParseChatChoice(body)
	chat, err := s.llm.CreateChat(c.Request.Context(), provider, model)
	if err != nil {
		return err
	}
	return reply(c, http.StatusCreated, struct {
		ID int64 `json:"id"`
	}{chat.ID})
}

// chatID reads the chat's id from the path. One that is not a number is
// answered like a chat that does not exist.
func chatID(c *gin.Context) (int64, error) {
	id, ok := parseID(c.Param("id"))
	if !ok {
		return 0, fault.NotFound("对话不存在")
	}
	return id, nil
}

func (s *server) getChat(c *gin.Context) error {
	id, err := chatID(c)
	if err != nil {
		return err
	}
	chat, err := s.llm.GetChat(id)
	if err != nil {
		return err
	}
	return reply(c, http.StatusOK, chat)
}

// setChatModel switches the provider or model the chat talks to from now on.
func (s *server) setChatModel(c *gin.Context) error {
	id, err := chatID(c)
	if err != nil {
		return err
	}
	body, _ := jsonBody(c)
	provider, model := llm.ParseChatChoice(body)
	chat, err := s.llm.SetChatModel(id, provider, model)
	if err != nil {
		return err
	}
	return reply(c, http.StatusOK, struct {
		Chat llm.Chat `json:"chat"`
	}{chat})
}

func (s *server) deleteChat(c *gin.Context) error {
	id, err := chatID(c)
	if err != nil {
		return err
	}
	if err := s.llm.DeleteChat(id); err != nil {
		return err
	}
	return reply(c, http.StatusOK, okBody{true})
}

// sendMessage runs one turn of a chat. The reply arrives as a server-sent
// event stream; when the caller goes away, the turn stops.
func (s *server) sendMessage(c *gin.Context) error {
	id, err := chatID(c)
	if err != nil {
		return err
	}
	body, _ := jsonBody(c)
	text, _ := body["text"].(string)
	run, err := s.llm.StartTurn(id, text)
	if err != nil {
		return err
	}
	c.Header("Content-Type", "text/event-stream; charset=utf-8")
	c.Header("Cache-Control", "no-store")
	c.Status(http.StatusOK)
	// The headers go out at once: the model can take a while to say anything.
	c.Writer.Flush()
	run(c.Request.Context(), func(event llm.Event) {
		// A failed write means the caller is gone, which also ends the context.
		_, _ = c.Writer.WriteString("data: " + jsonx.String(event) + "\n\n")
		c.Writer.Flush()
	})
	return nil
}

// answerApproval is the user's answer to a write the assistant wants to make.
func (s *server) answerApproval(c *gin.Context) error {
	body, _ := jsonBody(c)
	approve, err := llm.ParseApproval(body)
	if err != nil {
		return err
	}
	if err := s.llm.Approve(c.Param("callId"), approve); err != nil {
		return err
	}
	return reply(c, http.StatusOK, okBody{true})
}
