package publicrouter

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/BloomHealthApp/bloom-health-service/pkg/di"
	"github.com/BloomHealthApp/bloom-health-service/pkg/domain/dto/request"
	"github.com/BloomHealthApp/bloom-health-service/pkg/utils"
)

// HandleSendCheer is POST /v1/friends/:id/cheers.
func HandleSendCheer(c *gin.Context) {
	ctx := c.Request.Context()
	var req request.SendCheerReq
	if herr := utils.BindStrictJSON(c, &req); herr != nil {
		utils.RespondError(c, herr)
		return
	}
	req.FriendID = c.Param("id")
	if herr := req.Validate(); herr != nil {
		utils.RespondError(c, herr)
		return
	}
	resp, herr := di.AppLogic.GetCheerService().Send(ctx, utils.GetActor(ctx), &req)
	if herr != nil {
		utils.RespondError(c, herr)
		return
	}
	c.JSON(http.StatusCreated, resp)
}

// HandleListCheers is GET /v1/cheers: cheers the caller received from friends.
func HandleListCheers(c *gin.Context) {
	ctx := c.Request.Context()
	resp, herr := di.AppLogic.GetCheerService().Received(ctx, utils.GetActor(ctx))
	if herr != nil {
		utils.RespondError(c, herr)
		return
	}
	c.JSON(http.StatusOK, resp)
}

// HandleMarkCheersRead is POST /v1/cheers/read.
func HandleMarkCheersRead(c *gin.Context) {
	ctx := c.Request.Context()
	if herr := di.AppLogic.GetCheerService().MarkRead(ctx, utils.GetActor(ctx)); herr != nil {
		utils.RespondError(c, herr)
		return
	}
	c.Status(http.StatusNoContent)
}
