# Auth API (`signup-request.go`, `signin-request.go`, `verify-otp.go`, `google-signin.go`, `refresh.go`, `logout.go`)

Service: [auth-service.md](../../../../domain/service/auth-service.md). Contract section: Auth. All routes also pass `LimitAuth` (per IP).

| Route | Success | Per-key limit in the handler |
|---|---|---|
| `POST /auth/signup/request` | 202 `{status, challengeId}` | `signup\|<email>` and `signup\|<phone>`: 429, `Retry-After: 60` |
| `POST /auth/signin/request` | 202 `{status, challengeId, maskedEmail}`; 404 `account_not_found` | `signin\|<identifier>`: 429, `Retry-After: 60` |
| `POST /auth/otp/verify` | 200 tokens + `user` | `verify\|<challengeId>`: 429, `Retry-After: 60`; 10 wrong codes per account per hour (all instances): 429 until the hour ends, also on sign-up and sign-in requests |
| `POST /auth/google` | 200 tokens + `user` (+ `isNewUser`) | none, only `LimitAuth` |
| `POST /auth/refresh` | 200 tokens + `user`; the old token still works for 60 s after rotation; 503 on a database error, never 401 | none, only `LimitAuth` |
| `POST /auth/logout` | 204 | none, only `LimitAuth` |

## Rules
- Sign-in says when no account uses the email or phone (404 `account_not_found`), so the app can offer Create account. Over its limit it's an honest 429, like sign-up.
- Sign-up and sign-in call `Validate()` and then `Normalize()` before the limiter, so limit keys use the canonical email or phone.

- `POST /auth/google` is a 404 while `GOOGLE_CLIENT_ID` is unset (checked in the handler, before binding).

## Gotchas
- Sign-up reveals a taken email or phone (409 `already_registered`) and sign-in reveals a missing one (404 `account_not_found`), with only a masked email for a match. Both are accepted trade-offs.
- Logout with an unknown token still returns 204.

## Related
`_shared/security-invariants.md`
