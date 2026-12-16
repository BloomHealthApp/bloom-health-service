package publicrouter

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/BloomHealthApp/bloom-health-service/pkg/di"
	"github.com/BloomHealthApp/bloom-health-service/pkg/domain/dto/request"
	"github.com/BloomHealthApp/bloom-health-service/pkg/utils"
)

// HandleAssistantCommand is POST /v1/assistant/commands: it queues a spoken or typed command for the worker.
func HandleAssistantCommand(c *gin.Context) {
	ctx := c.Request.Context()
	var req request.AssistantCommandReq
	if herr := utils.BindStrictJSON(c, &req); herr != nil {
		utils.RespondError(c, herr)
		return
	}
	if herr := req.Validate(); herr != nil {
		utils.RespondError(c, herr)
		return
	}
	resp, herr := di.AppLogic.GetAssistantService().Submit(ctx, utils.GetActor(ctx), &req)
	if herr != nil {
		utils.RespondError(c, herr)
		return
	}
	c.JSON(http.StatusAccepted, resp)
}

// HandleGetAssistantCommand is GET /v1/assistant/commands/:id: the changes the command asks for, once
// answered. Nothing is changed here; the app applies them after the owner confirms.
func HandleGetAssistantCommand(c *gin.Context) {
	ctx := c.Request.Context()
	resp, herr := di.AppLogic.GetAssistantService().Result(ctx, utils.GetActor(ctx), c.Param("id"))
	if herr != nil {
		utils.RespondError(c, herr)
		return
	}
	c.JSON(http.StatusOK, resp)
}
