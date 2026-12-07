# Deploying to Cloud Run

Production moves from Vercel (Hobby) to **Cloud Run** in the worker's GCP project (`bloom-health-513513`, number `1034200663958`):
- Request-based billing, scaled to zero, max 3 instances, 1 vCPU / 512 MiB. Measured traffic (≈ 300 requests a day) is about 1% of Cloud Run's free tier.
- `https://bloom-health-service.vercel.app` stays up as a **rewrite proxy** (`deploy/vercel-proxy/vercel.json`), so installed builds, shared `/u/` links, `assetlinks.json` and the Play Store `/privacy` URL keep working.

```
app ──▶ bloom-health-service.vercel.app (rewrite only) ──▶ Cloud Run (asia-south1, Mumbai) ──▶ MongoDB Atlas (asia-south1) ◀── worker VM (us-central1)
```

Every command below is run by you, with your own `gcloud` login. Nothing here is automated except the image rollout in `.github/workflows/deploy-cloud-run.yml`.

## 0. Before you start
- **Region:** Cloud Run goes in the same region as Atlas Cluster0, **asia-south1 (Mumbai)**, checked Dec 2026. That puts the API next to both its database and its users; today the Vercel function in Washington DC crosses to Mumbai on every query. If Atlas ever moves, change `REGION` here, `GCP_REGION`, and the host in `deploy/vercel-proxy/vercel.json` (Cloud Run URLs are `https://<service>-<project number>.<region>.run.app`).
- Install the gcloud CLI and log in: `gcloud auth login`.

```bash
PROJECT=bloom-health-513513
PROJECT_NUMBER=1034200663958
REGION=asia-south1
REPO=BloomHealthApp/bloom-health-service
RUN_SA=bloom-service-run@$PROJECT.iam.gserviceaccount.com
DEPLOY_SA=bloom-service-deploy@$PROJECT.iam.gserviceaccount.com
gcloud config set project $PROJECT
```

## 1. APIs, image repository, budget
```bash
gcloud services enable run.googleapis.com artifactregistry.googleapis.com secretmanager.googleapis.com
gcloud artifacts repositories create bloom --repository-format=docker --location=$REGION
gcloud artifacts repositories set-cleanup-policies bloom --location=$REGION --policy=deploy/cloud-run/ar-cleanup.json
```
Billing → Budgets & alerts: add a **$5 monthly budget** for the project with email alerts (if there isn't one for the worker already).

## 2. Service accounts
```bash
gcloud iam service-accounts create bloom-service-run --display-name="bloom-health-service runtime"
gcloud iam service-accounts create bloom-service-deploy --display-name="bloom-health-service deploys (GitHub)"

gcloud projects add-iam-policy-binding $PROJECT --member=serviceAccount:$DEPLOY_SA --role=roles/run.developer
gcloud artifacts repositories add-iam-policy-binding bloom --location=$REGION --member=serviceAccount:$DEPLOY_SA --role=roles/artifactregistry.writer
gcloud iam service-accounts add-iam-policy-binding $RUN_SA --member=serviceAccount:$DEPLOY_SA --role=roles/iam.serviceAccountUser
```
The runtime account gets no project roles: only access to its own secrets (step 4).

## 3. GitHub → GCP without a key (Workload Identity Federation)
The `github` pool already exists for the worker. Add a provider limited to this repository's `main` branch:
```bash
gcloud iam workload-identity-pools providers create-oidc bloom-service \
  --location=global --workload-identity-pool=github \
  --issuer-uri=https://token.actions.githubusercontent.com \
  --attribute-mapping=google.subject=assertion.sub,attribute.repository=assertion.repository,attribute.ref=assertion.ref \
  --attribute-condition="assertion.repository=='$REPO' && assertion.ref=='refs/heads/main'"

gcloud iam service-accounts add-iam-policy-binding $DEPLOY_SA --role=roles/iam.workloadIdentityUser \
  --member="principalSet://iam.googleapis.com/projects/$PROJECT_NUMBER/locations/global/workloadIdentityPools/github/attribute.repository/$REPO"
```

## 4. Secrets
Get the current values from Vercel (Project → Settings → Environment Variables → Production), or with `vercel env pull --environment=production .env.vercel` in a folder outside the repo. Delete that file when you're done.

Create each secret and paste its value when asked (end with Enter, then Ctrl-D):
```bash
for s in svc-mongodb-uri svc-access-token-secret svc-smtp-user svc-smtp-pass svc-internal-api-secret; do
  gcloud secrets create $s --replication-policy=automatic
  echo "value for $s:"; gcloud secrets versions add $s --data-file=-
  gcloud secrets add-iam-policy-binding $s --member=serviceAccount:$RUN_SA --role=roles/secretmanager.secretAccessor
done
```
If Vercel has `REVIEW_LOGIN_CODE` or `EXPO_ACCESS_TOKEN`, create `svc-review-login-code` or `svc-expo-access-token` the same way and add them to `--set-secrets` below. Six secret versions are free; each one after that is $0.06 a month.

## 5. Settings and first deploy
```bash
cp deploy/cloud-run/env.example.yaml deploy/cloud-run/env.yaml   # git-ignored; fill it in from Vercel
```
Create the service with Google's placeholder image, so every setting is in place before the real image arrives:
```bash
gcloud run deploy bloom-health-service --region=$REGION \
  --image=us-docker.pkg.dev/cloudrun/container/hello \
  --service-account=$RUN_SA --allow-unauthenticated \
  --min-instances=0 --max-instances=3 --cpu=1 --memory=512Mi --cpu-boost --concurrency=80 --timeout=60 \
  --env-vars-file=deploy/cloud-run/env.yaml \
  --set-secrets=MONGODB_URI=svc-mongodb-uri:latest,ACCESS_TOKEN_SECRET=svc-access-token-secret:latest,SMTP_USER=svc-smtp-user:latest,SMTP_PASS=svc-smtp-pass:latest,INTERNAL_API_SECRET=svc-internal-api-secret:latest
```
Then turn on the workflow and roll out the real image:
```bash
gh variable set GCP_PROJECT_ID --body $PROJECT
gh variable set GCP_REGION --body $REGION
gh variable set GCP_WIF_PROVIDER --body projects/$PROJECT_NUMBER/locations/global/workloadIdentityPools/github/providers/bloom-service
gh variable set GCP_DEPLOY_SA --body $DEPLOY_SA
gh variable set CLOUD_RUN_DEPLOY --body true
gh workflow run deploy-cloud-run.yml --ref main
```
From then on, every merge to `main` deploys to both Vercel and Cloud Run until the cutover (step 7).

## 6. Smoke test on the run.app URL
`URL=https://bloom-health-service-$PROJECT_NUMBER.$REGION.run.app`
- `curl $URL/health`, `curl $URL/.well-known/assetlinks.json`, `curl -I $URL/privacy`
- `curl -X POST $URL/internal/accounts/purge-deleted -H "Authorization: Bearer <INTERNAL_API_SECRET>"` returns 200
- Logs (`gcloud run services logs read bloom-health-service --region $REGION`) show `mongo connected` and no `review login disabled`.
- App against `$URL` (a dev build with `EXPO_PUBLIC_API_BASE_URL=$URL`): email OTP sign-in, Google sign-in, sync, a DM with a push, a Bloomy reply (the worker round trip), a `/u/{code}` link in a browser.

## 7. Cutover (Vercel becomes a proxy)
In the Vercel project `bloom-health-service`:
1. Settings → Build and Deployment: **Root Directory** `deploy/vercel-proxy`, **Framework Preset** Other, no build command.
2. Redeploy the latest `main` commit (Deployments → ⋯ → Redeploy, without the build cache). If the build asks for an output directory, set **Output Directory** to `.`.
3. Check the same list as step 6 through `https://bloom-health-service.vercel.app`. On an Android device: `adb shell pm verify-app-links --re-verify com.bloomhealthapp.app`, then `adb shell pm get-app-links com.bloomhealthapp.app` should show `verified`.

The proxy has no functions, so Vercel only counts edge requests and transfer. Responses marked `no-store` aren't cached; `assetlinks.json` and `/privacy` can be cached for their `max-age`.

**Rollback:** set Root Directory back to empty (the repo root) and promote the last Go deployment (Deployments → ⋯ → Promote). Cloud Run can stay up meanwhile; both use the same database.

## 8. After the cutover
- `bloom-health-task-worker`: point `accountPurge.serviceBaseUrl` at the run.app URL (or leave it on the proxy).
- New app builds can call Cloud Run directly (`EXPO_PUBLIC_API_BASE_URL`). Keep the Vercel proxy while any tester runs an older build, and keep it longer for already shared `/u/` links. Better long term: a domain you own (`api.<domain>`), added as a second host in the app's intent filter. Cloud Run domain mapping isn't available in asia-south1, so put Firebase Hosting (rewrite to the service) or the Vercel proxy in front of it. Once no traffic comes through Vercel, set `TRUSTED_PROXY_HOPS` to 1.
- Atlas still allows `0.0.0.0/0`, as on Vercel. A fixed egress IP (Direct VPC egress + Cloud NAT + static IP) would let you drop it, at about $5+ a month.

## Client IP and rate limits
Cloud Run's front end appends the caller's address to `X-Forwarded-For`; Vercel overwrites the header with the visitor's IP and forwards it. So `TRUSTED_PROXY_HOPS` is 2 behind the proxy (`visitor, vercel-egress`) and 1 for direct calls. Someone calling the run.app URL directly while it's set to 2 can choose the IP their per-IP limits are counted under. The per-email and per-user limits still apply. That's accepted for the transition; set 1 once the proxy is gone.
