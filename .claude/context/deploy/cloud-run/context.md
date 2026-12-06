# deploy/cloud-run/ and deploy/vercel-proxy/

## Purpose
Production on Cloud Run, plus the Vercel project turned into a rewrite proxy so `https://bloom-health-service.vercel.app` keeps working. The step-by-step guide is `deploy/cloud-run/README.md`.

## Rules
- The workflow (`.github/workflows/deploy-cloud-run.yml`) only swaps the image. Env vars, secrets and scaling are set by hand with `gcloud run deploy`/`services update`, so a deploy never resets them and no deployment value lives in the repo. `env.yaml` (the filled-in copy of `env.example.yaml`) is git-ignored.
- Secrets live only in Secret Manager (`svc-*`), readable only by the runtime account `bloom-service-run`, which has no project roles.
- The Vercel side must stay a **rewrite**, never a redirect (see `_shared/external-services.md`, Android App Links).
- `deploy/vercel-proxy/vercel.json` hard-codes the deterministic run.app URL (`<service>-<project number>.<region>.run.app`). Change it if the region or project changes.
- `TRUSTED_PROXY_HOPS` is 2 while traffic comes through the proxy, and 1 once clients call Cloud Run directly (`pkg/middleware/context.md`).

## Why
- Vercel Hobby is non-commercial only, and hitting its limits pauses the account rather than billing it. Measured traffic in Dec 2026 was ≈ 300 invocations a day, about 1% of Hobby and of Cloud Run's free tier, so both cost $0. The move is about the terms and the cap, not the price.
- Cloud Run rather than a VM: the free e2-micro is taken by the worker, and the worker VM is deliberately unreachable from the internet.
- Same region as Atlas (assumed us-central1): Mumbai would make every database query cross India↔US, and asia-south1 has no Cloud Run domain mapping.

## Gotchas
- None of this has run against real GCP yet. The workflow was checked only by reading it, not with `actionlint`.
- Before `CLOUD_RUN_DEPLOY=true`, every merge to `main` deploys only to Vercel. Between that and the cutover it deploys to both, against the same database.
- `EnsureIndexes` runs in a goroutine at startup; with CPU throttled between requests it can finish late. That's harmless once the indexes exist.
