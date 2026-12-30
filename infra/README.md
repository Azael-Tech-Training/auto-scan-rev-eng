# AutosScan Infrastructure (Pulumi TypeScript + Coolify)

Provisions AutosScan on a Coolify server behind Cloudflare Tunnel + Traefik.

## One-Time Setup

```bash
cd infra
npm install
pulumi package add terraform-provider coolify-terraform/coolify
pulumi login --local
pulumi stack select prod --create
npm run typecheck
```

## Deploy via SSH Loopback Tunnel

```bash
ssh -o ExitOnForwardFailure=yes -p "${VPS_PORT:-2222}" -N -L 18000:127.0.0.1:8000 "${VPS_USER}@${VPS_HOST}" &
SSH_PID=$!
trap 'kill $SSH_PID 2>/dev/null || true' EXIT

export COOLIFY_ENDPOINT="http://127.0.0.1:18000"
export COOLIFY_TOKEN="<coolify-api-token>"
PULUMI_CONFIG_PASSPHRASE="" pulumi up --stack prod --yes
```
