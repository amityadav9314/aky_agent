package router

import (
	"github.com/aky/aky_agent/internal/app"
	"github.com/aky/aky_agent/internal/http/middleware"
	"github.com/gin-gonic/gin"
)

func New(app *app.App) *gin.Engine {
	router := gin.Default()
	router.Use(middleware.RequestID())
	registerHealthRoutes(router)

	api := router.Group("/api/v1")
	{
		registerAgentRoutes(api, app.AgentHandler)
	}
	return router
}
