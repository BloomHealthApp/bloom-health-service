package publicrouter

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/BloomHealthApp/bloom-health-service/pkg/di"
	"github.com/BloomHealthApp/bloom-health-service/pkg/domain/dto/request"
	"github.com/BloomHealthApp/bloom-health-service/pkg/utils"
)

// HandleCreateChallenge is POST /v1/challenges.
func HandleCreateChallenge(c *gin.Context) {
	ctx := c.Request.Context()
	var req request.CreateChallengeReq
	if herr := utils.BindStrictJSON(c, &req); herr != nil {
		utils.RespondError(c, herr)
		return
	}
	if herr := req.Validate(); herr != nil {
		utils.RespondError(c, herr)
		return
	}
	resp, herr := di.AppLogic.GetChallengeService().Create(ctx, utils.GetActor(ctx), &req)
	if herr != nil {
		utils.RespondError(c, herr)
		return
	}
	c.JSON(http.StatusCreated, resp)
}

// HandleAcceptChallenge is POST /v1/challenges/:id/accept.
func HandleAcceptChallenge(c *gin.Context) {
	ctx := c.Request.Context()
	var req request.AcceptChallengeReq
	if herr := utils.BindStrictJSON(c, &req); herr != nil {
		utils.RespondError(c, herr)
		return
	}
	req.ID = c.Param("id")
	if herr := req.Validate(); herr != nil {
		utils.RespondError(c, herr)
		return
	}
	resp, herr := di.AppLogic.GetChallengeService().Accept(ctx, utils.GetActor(ctx), &req)
	if herr != nil {
		utils.RespondError(c, herr)
		return
	}
	c.JSON(http.StatusOK, resp)
}

// HandleDeclineChallenge is POST /v1/challenges/:id/decline.
func HandleDeclineChallenge(c *gin.Context) {
	ctx := c.Request.Context()
	if herr := di.AppLogic.GetChallengeService().Decline(ctx, utils.GetActor(ctx), c.Param("id")); herr != nil {
		utils.RespondError(c, herr)
		return
	}
	c.Status(http.StatusNoContent)
}

// HandleLeaveChallenge is DELETE /v1/challenges/:id.
func HandleLeaveChallenge(c *gin.Context) {
	ctx := c.Request.Context()
	if herr := di.AppLogic.GetChallengeService().Leave(ctx, utils.GetActor(ctx), c.Param("id")); herr != nil {
		utils.RespondError(c, herr)
		return
	}
	c.Status(http.StatusNoContent)
}

// HandleListChallenges is GET /v1/challenges.
func HandleListChallenges(c *gin.Context) {
	ctx := c.Request.Context()
	resp, herr := di.AppLogic.GetChallengeService().List(ctx, utils.GetActor(ctx))
	if herr != nil {
		utils.RespondError(c, herr)
		return
	}
	c.JSON(http.StatusOK, resp)
}

// HandleGetChallenge is GET /v1/challenges/:id.
func HandleGetChallenge(c *gin.Context) {
	ctx := c.Request.Context()
	resp, herr := di.AppLogic.GetChallengeService().Get(ctx, utils.GetActor(ctx), c.Param("id"))
	if herr != nil {
		utils.RespondError(c, herr)
		return
	}
	c.JSON(http.StatusOK, resp)
}
