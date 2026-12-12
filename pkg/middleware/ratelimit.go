package middleware

import (
	"net"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/BloomHealthApp/bloom-health-service/pkg/di"
	apperrors "github.com/BloomHealthApp/bloom-health-service/pkg/errors"
	"github.com/BloomHealthApp/bloom-health-service/pkg/utils"
)

// ClientIP returns the caller's address for rate limiting. With ProxyHops = n > 0 it is the n-th
// X-Forwarded-For entry from the right: each trusted proxy appends the address it saw, so entries further
// left can be set by the client. Vercel overwrites the header (1 hop). Cloud Run's front end appends to it
// (1 hop when called directly, 2 behind the Vercel rewrite). Otherwise it is the TCP peer.
func ClientIP(c *gin.Context) string {
	return clientIP(c.GetHeader("X-Forwarded-For"), c.Request.RemoteAddr, di.AppLogic.GetConfig().ProxyHops)
}

func clientIP(xff, remoteAddr string, hops int) string {
	if hops > 0 && xff != "" {
		parts := strings.Split(xff, ",")
		i := len(parts) - hops
		if i < 0 {
			i = 0 // fewer proxies than configured: the left-most entry is the one the first proxy appended
		}
		if ip := net.ParseIP(strings.TrimSpace(parts[i])); ip != nil {
			return ip.String()
		}
	}
	h, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		return remoteAddr
	}
	return h
}

// LimitIP applies the global per-IP limit.
func LimitIP() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !di.AppLogic.GetRateLimiters().IP.Allow(ClientIP(c)) {
			utils.RespondError(c, apperrors.TooManyRequestsError("too many requests", "5"))
			return
		}
		c.Next()
	}
}

// LimitAuth applies the stricter per-IP limit to /auth/*. Per-email limits live in the handlers
// because they depend on the request body.
func LimitAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !di.AppLogic.GetRateLimiters().Auth.Allow(ClientIP(c)) {
			utils.RespondError(c, apperrors.TooManyRequestsError("too many attempts, try again later", "30"))
			return
		}
		c.Next()
	}
}

// LimitMessages limits sending messages to friends, per user (after auth).
func LimitMessages() gin.HandlerFunc {
	return func(c *gin.Context) {
		a := utils.GetActor(c.Request.Context())
		if a == nil || !di.AppLogic.GetRateLimiters().Messages.Allow(a.User.ID) {
			utils.RespondError(c, apperrors.TooManyRequestsError("too many messages, slow down", "5"))
			return
		}
		c.Next()
	}
}

// LimitCheers limits sending cheers, per user (after auth), on top of the daily cap per friend.
func LimitCheers() gin.HandlerFunc {
	return func(c *gin.Context) {
		a := utils.GetActor(c.Request.Context())
		if a == nil || !di.AppLogic.GetRateLimiters().Cheers.Allow(a.User.ID) {
			utils.RespondError(c, apperrors.TooManyRequestsError("too many cheers, slow down", "10"))
			return
		}
		c.Next()
	}
}

// LimitChallenges limits challenge invites per user (after auth), so withdrawing and re-sending can't flood a
// friend with pushes.
func LimitChallenges() gin.HandlerFunc {
	return func(c *gin.Context) {
		a := utils.GetActor(c.Request.Context())
		if a == nil || !di.AppLogic.GetRateLimiters().Challenges.Allow(a.User.ID) {
			utils.RespondError(c, apperrors.TooManyRequestsError("too many challenges, slow down", "30"))
			return
		}
		c.Next()
	}
}

// LimitFriends applies the per-user limit on profile-link lookups and friend requests. It runs after Authenticate.
func LimitFriends() gin.HandlerFunc {
	return func(c *gin.Context) {
		a := utils.GetActor(c.Request.Context())
		if a == nil || !di.AppLogic.GetRateLimiters().Friends.Allow(a.User.ID) {
			utils.RespondError(c, apperrors.TooManyRequestsError("too many requests, try again later", "30"))
			return
		}
		c.Next()
	}
}

// LimitProfilePage applies the per-IP limit on the public profile page.
func LimitProfilePage() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !di.AppLogic.GetRateLimiters().ProfilePage.Allow(ClientIP(c)) {
			utils.RespondError(c, apperrors.TooManyRequestsError("too many requests", "30"))
			return
		}
		c.Next()
	}
}
