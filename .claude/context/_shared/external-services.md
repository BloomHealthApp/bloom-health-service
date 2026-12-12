# External services and dependencies

The service's runtime external services are MongoDB, SMTP and, for Google sign-in, Google's public signing keys. That key fetch and Expo push (new messages between friends) are its only outbound HTTP calls. AI chat replies come from `bloom-health-task-worker`, which shares the MongoDB database and calls the model provider (Groq); this service holds no model API key.

## Runtime services
| Service | Used for | Code | Configuration |
|---|---|---|---|
| MongoDB (Atlas) | All persistent data | `pkg/drivers/mongodb.go`, `pkg/infrastructure/mongorepo/` | `STORE`, `MONGODB_URI` (secret), `MONGODB_DB` |
| Expo push service | Telling a friend about a new message (`https://exp.host/--/api/v2/push/send`, which forwards to FCM and APNs) | `pkg/drivers/expo-push.go` (plain `net/http`, 3 s timeout) | `EXPO_ACCESS_TOKEN` (optional, secret; only needed if the Expo project turns on enhanced push security). The FCM credentials live in EAS, not here. |
| Google OAuth signing keys | Checking Google ID tokens (`POST /auth/google`) | `pkg/drivers/google-verifier.go` (`google.golang.org/api/idtoken`) | `GOOGLE_CLIENT_ID` (web client id list, not secret) |
| SMTP server | OTP emails | `pkg/infrastructure/transport/smtp/` | `MAILER`, `SMTP_HOST`, `SMTP_PORT`, `SMTP_USER` and `SMTP_PASS` (secret), `MAIL_FROM` |

### MongoDB
- **Cluster:** Atlas Cluster0, free M0 (512 MB), on GCP **asia-south1 (Mumbai)**. Run the service in the same region.
- **Writes:** no multi-document transactions. Writes are single-document compare-and-swap on `version`, so any Atlas tier works.
- **Startup:** the service connects and pings, then runs `EnsureIndexes` in the background, so a cold start on Vercel doesn't make its first request wait for every index check. It logs `mongo connected` and `indexes ensured` with their `ms`, which shows cold-start cost in Vercel's logs. It needs `createIndex` rights, or see `ddl/mongodb/indexes.js`. On a brand-new database the unique indexes appear a moment after startup; provision with `indexes.js` first if that matters.
- **Access:** use a dedicated `readWrite` user on this database only, and restrict Atlas Network Access to the host's egress IPs.
- **Automatic expiry (TTL indexes):** `appliedOperations` after 60 days, plus `otpChallenges` and `refreshSessions` at `expiresAt`.
- **Collections:** `users`, `sharedSpaces`, `memberships`, `habits`, `dailyHabitLogs`, `workoutSessions`, `settings`, `periods`, `appliedOperations`, `otpChallenges`, `refreshSessions`, `counters`, `chatSessions`, `chatMessages` (the last two are shared with bloom-health-task-worker, see `docs/chat-contract.md`).
- **Names:** the database (`bubu_bloom`) keeps an older project name. Renaming it isn't cosmetic: it would point the service at a different database. The JWT issuer is `bloom-health`; changing it invalidates current access tokens, but not refresh tokens.
- **Testing:** see `_shared/testing-limits.md`.

### SMTP
- `MAILER=smtp` is required in PROD, and `MAILER=console` prints codes to the log for local use.
- No provider is fixed in the code. A provider API would be a new `smtp.IMailer` implementation.
- `prod-config.json` has a `no-reply@localhost` sender, so set `MAIL_FROM` in production.
- `net/smtp` is used, and it doesn't take the request's context, so there is no per-send timeout from the caller.

## Sibling services
| Service | Notes |
|---|---|
| `bloom-health-task-worker` | Separate repo. Claims pending `chatMessages`, calls Groq (`openai/gpt-oss-120b`, free tier) with `GROQ_API_KEY`, and settles them. Must use the same database and the same `chat.models` catalogue. Contract: `docs/chat-contract.md`. Runs on a Google Cloud e2-micro VM under systemd, deployed from its `v*` tags (its `deploy/gcp/README.md`). |

## Clients
| Client | Notes |
|---|---|
| `bloom-health-app` (Expo) | Reaches the API at `EXPO_PUBLIC_API_BASE_URL`. Never talks to MongoDB. Shares `docs/api-contract.md`, and keeps a copy of `testdata/scoring.json` at `src/lib/__fixtures__/scoring.json`. |

The app's fallback URL is `http://localhost:8080`, but this service defaults to port 3000, so set the variable for local runs.

## Build and delivery
| Tool | Notes |
|---|---|
| GitHub Actions (`.github/workflows/ci.yml`, `gitleaks.yml`) | vet, race tests, build and govulncheck, plus a full-history secret scan, on push to `main` and on pull requests. Actions are pinned to full SHAs |
| Dependabot (`.github/dependabot.yml`) | Weekly updates for Go modules, Actions and the Docker base images |
| Docker (`Dockerfile`) | Distroless image, `ACTIVE_ENV=PROD`, exposes 3000 (Cloud Run sets `PORT=8080`, which the config reads) |
| Cloud Run (`deploy/cloud-run/`, `.github/workflows/deploy-cloud-run.yml`) | Production target replacing Vercel: project `bloom-health-513513` (shared with the worker), service `bloom-health-service`, request-based billing, 0–3 instances. The workflow builds the image on every push to `main`, pushes it to Artifact Registry `bloom` and swaps only the image; env vars, secrets (`svc-*` in Secret Manager) and scaling are set once by hand. It runs only when the repository variable `CLOUD_RUN_DEPLOY` is `true`. GitHub signs in through the worker's `github` Workload Identity pool, provider `bloom-service` (this repo, `main` only) |
| Vercel | Hosted production until the cutover; afterwards the project only rewrites every path to Cloud Run (`deploy/vercel-proxy/vercel.json`, Root Directory `deploy/vercel-proxy`), so the old URL keeps working for installed builds and shared links |

## Main Go libraries
| Library | Used for |
|---|---|
| `gin-gonic/gin` | HTTP router |
| `go.mongodb.org/mongo-driver/v2` | MongoDB client |
| `google/wire` | Compile-time dependency injection |
| `spf13/viper` | Configuration |
| `go-ozzo/ozzo-validation/v4` | Request DTO validation |
| `golang-jwt/jwt/v5` | Access tokens |
| `golang.org/x/time` | Token-bucket rate limits |
| `golang/mock`, `stretchr/testify` | Tests |

## Known issues
- Rate limiters are in-process (`pkg/utils/ratelimit`). Each running instance has its own counts, and a restart clears them.
- **Account purge trigger:** bloom-health-task-worker calls `POST /internal/accounts/purge-deleted` daily at 10:00 IST with `Authorization: Bearer $INTERNAL_API_SECRET` (`docs/account-deletion-contract.md`). The erase itself runs here (`PurgeDue`). `authService.eraseIfOverdue` covers a late or missed call at sign-in.

## MongoDB client on Vercel and Cloud Run
`drivers.NewMongoDB` sets the client for a host that freezes idle instances (Vercel, and Cloud Run with request-based billing, which throttles CPU between requests): pooled connections close after 45s idle (`MongoMaxConnIdle`), the pool is capped at 10, and server selection and connect give up after 5s instead of the driver's 30s. Options in `MONGODB_URI` override these. Without them, the first request after an idle period could wait on dead connections until the platform timed it out, which showed up as a slow or failing chat list.

## Android App Links
Shared profile links are `PUBLIC_BASE_URL/u/{code}` (default `https://bloom-health-service.vercel.app`). Android opens them in the app only if `/.well-known/assetlinks.json` on that host lists `com.bloomhealthapp.app` with the release signing certificate's SHA-256 fingerprint: set `ANDROID_CERT_SHA256S` (comma-separated, `AA:BB:…`; Play App Signing's key from the Play Console, plus the upload or debug key for test builds). Until it's set, links open the `/u/{code}` web page. Changing the host means changing the app's `intentFilters` too. After the Cloud Run move the old host keeps verifying through the Vercel rewrite: Android needs a 200 with no redirect, and a rewrite gives that. A redirect would also break the API for installed builds, because OkHttp doesn't follow 307/308 for POST and drops `Authorization` when the host changes. `PLAY_STORE_URL` is where that page's "Get Bloom" button goes.
