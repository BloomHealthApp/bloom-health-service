# pkg/middleware/

## Purpose
Global chain, in the order set by `pkg/application/httpserver/router.go`: generic request info, recovery, secure headers, CORS, request logger, per-IP rate limit, body limit. Auth, role and `/auth` rate limit middleware are applied per route. The `/v1` group also gets `RequestTimeout(constants.RequestTimeout)` (12s, so a 100-operation sync push fits): it puts a deadline on the request context so a stuck database call ends as a 503 instead of hanging until the host kills it. Keep it under the app's 15s client timeout. `/internal/*` (the purge job) is outside `/v1` and has no deadline.

## Rate limits
Set in `ratelimit.NewSet`.

| Limiter | Key | Rate | Burst |
|---|---|---|---|
| `IP` | client IP, every request | 30 per second | 90 |
| `Auth` | client IP, `/v1/auth/*` | 1 per 6 seconds | 10 |
| `Email` | email, phone or challenge, in auth handlers | 1 per 2 minutes | 3 |
| `Friends` | user id, `GET /v1/profiles/by-link/*` and `POST /v1/connections` | 1 per 2 seconds | 20 |
| `Messages` | user id, `POST /v1/dm/:id/messages` (`LimitMessages`) | 1 per second | 20 |
| `Cheers` | user id, `POST /v1/friends/:id/cheers` (`LimitCheers`) | 1 per 3 seconds | 10 |
| `Challenges` | user id, `POST /v1/challenges` (`LimitChallenges`; rejected requests count too) | 1 per 30 seconds | 10 |
| `ProfilePage` | client IP, `GET /u/*` | 1 per second | 20 |

## Why
Per-email rate limits live in the handlers, not here, because they depend on the request body.

## Related
`_shared/security-invariants.md`
