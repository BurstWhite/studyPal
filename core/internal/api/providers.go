package api

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/BurstWhite/studyPal/core/internal/fault"
	"github.com/BurstWhite/studyPal/core/internal/llm"
)

func (s *server) providerRoutes(routes *gin.RouterGroup) {
	routes.GET("/providers", handle(s.listProviders))
	routes.POST("/providers", handle(s.createProvider))
	routes.PUT("/providers/:id", handle(s.updateProvider))
	routes.DELETE("/providers/:id", handle(s.deleteProvider))
	routes.POST("/providers/:id/default", handle(s.setDefaultProvider))
	routes.POST("/providers/:id/test", handle(s.testProvider))

	// These two take settings that have not been saved yet.
	routes.POST("/providers/test", handle(s.testConnection))
	routes.POST("/providers/models", handle(s.fetchModels))

	routes.GET("/models", handle(s.modelLists))
}

func (s *server) listProviders(c *gin.Context) error {
	providers, err := s.llm.ListProviders()
	if err != nil {
		return err
	}
	return reply(c, http.StatusOK, providers)
}

func (s *server) createProvider(c *gin.Context) error {
	body, _ := jsonBody(c)
	input, err := llm.ParseProviderInput(body, true)
	if err != nil {
		return err
	}
	id, err := s.llm.CreateProvider(input)
	if err != nil {
		return err
	}
	s.llm.WarmModels()
	return reply(c, http.StatusCreated, struct {
		ID int64 `json:"id"`
	}{id})
}

func (s *server) updateProvider(c *gin.Context) error {
	id, ok := parseID(c.Param("id"))
	if !ok {
		return fault.Bad("无效的编号")
	}
	body, _ := jsonBody(c)
	input, err := llm.ParseProviderInput(body, false)
	if err != nil {
		return err
	}
	if err := s.llm.UpdateProvider(id, input); err != nil {
		return err
	}
	s.llm.WarmModels()
	return reply(c, http.StatusOK, okBody{true})
}

func (s *server) deleteProvider(c *gin.Context) error {
	id, ok := parseID(c.Param("id"))
	if !ok {
		return fault.Bad("无效的编号")
	}
	if err := s.llm.DeleteProvider(id); err != nil {
		return err
	}
	return reply(c, http.StatusOK, okBody{true})
}

func (s *server) setDefaultProvider(c *gin.Context) error {
	// An id that is not a number is 0 here, which no provider has.
	id, _ := parseID(c.Param("id"))
	if err := s.llm.SetDefaultProvider(id); err != nil {
		return err
	}
	return reply(c, http.StatusOK, okBody{true})
}

func (s *server) testProvider(c *gin.Context) error {
	id, _ := parseID(c.Param("id"))
	result, err := s.llm.TestProvider(c.Request.Context(), id)
	if err != nil {
		return err
	}
	return reply(c, http.StatusOK, result)
}

func (s *server) testConnection(c *gin.Context) error {
	body, _ := jsonBody(c)
	input, err := llm.ParseProviderInput(body, true)
	if err != nil {
		return err
	}
	return reply(c, http.StatusOK, s.llm.TestConnection(c.Request.Context(), input))
}

func (s *server) fetchModels(c *gin.Context) error {
	body, _ := jsonBody(c)
	kind, _ := body["kind"].(string)
	baseURL, _ := body["baseUrl"].(string)
	apiKey, _ := body["apiKey"].(string)
	models, err := s.llm.FetchModels(c.Request.Context(), kind, baseURL, apiKey)
	if err != nil {
		return err
	}
	return reply(c, http.StatusOK, models)
}

func (s *server) modelLists(c *gin.Context) error {
	lists, err := s.llm.ModelLists(c.Request.Context())
	if err != nil {
		return err
	}
	return reply(c, http.StatusOK, lists)
}
