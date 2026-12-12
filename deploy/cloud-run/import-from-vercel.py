#!/usr/bin/env python3
"""Copy bloom-health-service's Production settings from Vercel to the Cloud Run setup.

Secrets become new versions of the svc-* secrets in Secret Manager; everything else is written to
deploy/cloud-run/env.yaml (git-ignored) for `gcloud run deploy --env-vars-file`. Run it yourself from the
repository root, logged in to both `vercel` and `gcloud`. It prints names only, never values, and the
pulled file lives in a temporary folder that is deleted at the end.
"""
import json
import os
import shutil
import subprocess
import sys
import tempfile

PROJECT = os.environ.get("PROJECT", "bloom-health-513513")
VERCEL_PROJECT = "bloom-health-service"
OUT = os.path.join("deploy", "cloud-run", "env.yaml")

SECRETS = {
    "MONGODB_URI": "svc-mongodb-uri",
    "ACCESS_TOKEN_SECRET": "svc-access-token-secret",
    "SMTP_USER": "svc-smtp-user",
    "SMTP_PASS": "svc-smtp-pass",
    "INTERNAL_API_SECRET": "svc-internal-api-secret",
    "REVIEW_LOGIN_CODE": "svc-review-login-code",
}
# Non-secret settings: the Vercel value if there is one, else this default. PORT is set by Cloud Run.
PLAIN = {
    "ACTIVE_ENV": "PROD",
    "STORE": "mongo",
    "MONGODB_DB": "bubu-bloom-service",
    "AUTH_ISSUER": "bloom-health",
    "MAILER": "smtp",
    "SMTP_HOST": "",
    "SMTP_PORT": "587",
    "MAIL_FROM": "",
    "CORS_ORIGINS": "",
    "LOG_LEVEL": "info",
    "DEFAULT_TIMEZONE": "Asia/Kolkata",
    "GOOGLE_CLIENT_ID": "",
    "REVIEW_LOGIN_EMAIL": "",
    "PUBLIC_BASE_URL": "https://bloom-health-service.vercel.app",
    "PLAY_STORE_URL": "https://play.google.com/store/apps/details?id=com.bloomhealthapp.app",
    "ANDROID_CERT_SHA256S": "",
    "CHAT_DAILY_MESSAGE_CAP": "",
}
FIXED = {"TRUSTED_PROXY_HOPS": "2"}  # visitor, Vercel egress: see README "Client IP and rate limits"


def run(cmd, cwd=None, data=None):
    return subprocess.run(cmd, cwd=cwd, input=data, text=True, capture_output=True, check=True)


def parse_dotenv(path):
    values = {}
    with open(path) as f:
        for line in f:
            line = line.strip()
            if not line or line.startswith("#") or "=" not in line:
                continue
            key, raw = line.split("=", 1)
            if len(raw) >= 2 and raw[0] == raw[-1] == '"':
                try:
                    raw = json.loads(raw)
                except ValueError:
                    raw = raw[1:-1]
            values[key.strip()] = raw
    return values


def main():
    if not os.path.isdir("deploy/cloud-run"):
        sys.exit("run this from the bloom-health-service repository root")
    tmp = tempfile.mkdtemp(prefix="bloom-vercel-")
    try:
        vercel = ["npx", "--yes", "vercel@latest"]
        run(vercel + ["link", "--yes", "--project", VERCEL_PROJECT], cwd=tmp)
        run(vercel + ["env", "pull", "--environment=production", "--yes", ".env.production"], cwd=tmp)
        env = parse_dotenv(os.path.join(tmp, ".env.production"))
    finally:
        shutil.rmtree(tmp, ignore_errors=True)

    missing = []
    for key, secret in SECRETS.items():
        value = env.get(key, "")
        if not value:
            missing.append(key)
            print(f"  skip   {key}: not set on Vercel")
            continue
        run(["gcloud", "secrets", "versions", "add", secret, "--data-file=-", "--project", PROJECT], data=value)
        print(f"  secret {key} -> {secret}")

    lines = ["# Written by import-from-vercel.py from Vercel Production. Git-ignored; do not commit."]
    for key, default in PLAIN.items():
        value = env.get(key, default)
        if value == "" and key == "CHAT_DAILY_MESSAGE_CAP":
            continue
        lines.append(f"{key}: {json.dumps(value)}")
        print(f"  env    {key}: {'from Vercel' if key in env else 'default'}{'' if value else ' (empty)'}")
    for key, value in FIXED.items():
        lines.append(f"{key}: {json.dumps(value)}")
    with open(OUT, "w") as f:
        f.write("\n".join(lines) + "\n")
    os.chmod(OUT, 0o600)
    print(f"wrote {OUT}")
    if missing:
        print("not on Vercel (leave them out of --set-secrets): " + ", ".join(missing))


if __name__ == "__main__":
    try:
        main()
    except subprocess.CalledProcessError as e:
        # stderr from vercel/gcloud never contains the piped value
        sys.exit(f"failed: {' '.join(e.cmd[:5])}…\n{e.stderr.strip()}")
