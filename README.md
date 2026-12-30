# AutosScan — Opinautos Reverse-Engineered with Go + Datastar SSE

A high-performance, WCAG 2.1 AA-compliant re-architecture of [opinautos.com](https://www.opinautos.com/) built with **Go**, **Datastar SSE (`v1.0.0-RC.8` / `datastar-go v1.2.2`)**, and a **real-time HTTP upstream BFF** (zero static scraped JSON dumps on disk).

## Features & Real-Time Coverage

All 10 core automotive features of Opinautos are fetched, parsed, and served live over HTTP with in-memory TTL caching and `singleflight` request deduplication:

1. **Global Smart Search & Vehicle Catalog** (`/`, `/sse/autocomplete`, `POST /sse/smart-search`) — Dynamically discovers `/utils/search-autocomplete/<ver>` (96 makes, 2,521 models, 7 powertrains) and proxies natural-language diagnostic queries to `POST /utils/smart-search`.
2. **Brand & Model Directory** (`/elegirmarca`, `/{make}/elegirmodelo`) — Filterable by keyword and powertrain (`ICE`, `MHEV`, `HEV`, `PHEV`, `EV`, `FCEV`) over Datastar SSE.
3. **Model Diagnostic Hub** (`/{make}/{model}`) — Overview modules, recent defect reports with native `<dialog>` quick preview, and popular head-to-head comparisons.
4. **Fallas y Problemas (Diagnostic Q&A)** (`/{make}/{model}/defectos[/{tag}]`, `/{make}/{model}/defectos/{id}/{slug}`) — Tag filtering, pagination, full community threads, verified solutions, and on-demand `<dialog>` inspection over SSE.
5. **Interactive Fusebox & Relay Explorer** (`/{make}/{model}/info/fusibles`, `/{make}/{model}/info/fusibles/{year}[/{variant}]`, and individual fuse highlight routes like `/ford/ecosport/info/fusibles/2014/mexico/fusible-aire-acondicionado`) — Fully reverse-engineered zero-dependency vector fusebox engine (`web/static/js/fusebox-diagram.js`) parsing `window.fuseboxesData` + `filteredFuses` inline JSON: renders SVG chassis outlines (`svgPaths`), ISO color-coded blade/JCase/torpedo fuses, relays, and unused slots with bidirectional table ↔ diagram hover/click sync, SVG leader arrow + Info Globe, real-time search multi-highlighting on the diagram, 90° rotation, zoom, ID badges, vector/photo layer toggle, and fullscreen mode.
6. **Dashboard Warning Lights** (`/{make}/{model}/info/luces-testigo`) — Instant SSE filtering by severity (`Riesgo Alto`, `Riesgo Medio`, `Informativas`) and keyword.
7. **DIY Repair Guides** (`/{make}/{model}/guias`, `/{make}/{model}/guias/{slug}`) — Categorized step-by-step repair articles with semantic heading hierarchy.
8. **Owner & Workshop Manuals** (`/{make}/{model}/info/manuales`, `/taller-reparacion`, `/{year}`) — Direct official PDF downloads and page preview galleries.
9. **Owner Reviews & Ratings** (`/{make}/{model}/opiniones`) — Average ratings, lightweight inline SVG stars (replacing 500 image nodes), pros/cons, and owner feedback.
10. **Head-to-Head Model Comparator** (`/{make}/{model}/comparar/{make2}/{model2}`) — Side-by-side subsystem incidence comparison with instant SSE search and compact/full toggle (avoiding 595-row initial DOM dumps).

## Reusable JSON BFF API (`/api/v1/*`)

- `GET /api/v1/catalog?q=&make=&powertrain=`
- `POST /api/v1/smart-search` (`{"query":"nissan versa no arranca"}`)
- `GET /api/v1/models/{make}/{model}`
- `GET /api/v1/models/{make}/{model}/defectos?tag=&pag=`
- `GET /api/v1/models/{make}/{model}/fusibles`
- `GET /api/v1/models/{make}/{model}/fusibles/{year}?variant=`
- `GET /api/v1/models/{make}/{model}/luces-testigo`
- `GET /api/v1/models/{make}/{model}/guias`
- `GET /api/v1/models/{make}/{model}/manuales?kind=propietario|taller`
- `GET /api/v1/models/{make}/{model}/opiniones`
- `GET /api/v1/models/{make}/{model}/comparar/{make2}/{model2}`
- `GET /healthz`

## Quick Start

```bash
go test -v ./...
go run ./cmd/server
# Open http://localhost:8088
```

### Configuration

| Flag | Environment Variable | Default | Description |
| :--- | :--- | :--- | :--- |
| `-addr` | `ADDR` / `PORT` | `:8088` | HTTP listen address |
| `-upstream-url` | `UPSTREAM_URL` | `https://www.opinautos.com` | Upstream HTTP base URL |
| `-cache-ttl` | `CACHE_TTL` | `2m` | In-memory TTL cache duration (`0` disables caching) |
| `-upstream-timeout` | `UPSTREAM_TIMEOUT` | `15s` | HTTP timeout per upstream request |
| `-auth-header` | `UPSTREAM_AUTH_HEADER` | *(empty)* | Optional `Authorization` header |
| `-cookie-header` | `UPSTREAM_COOKIE` | *(empty)* | Optional authorized `Cookie` header |

## Benchmarks & Stakeholder Report

- [benchmarks/STAKEHOLDER_REPORT.md](benchmarks/STAKEHOLDER_REPORT.md) — Full Lighthouse Desktop + Mobile 4G audit comparing live `opinautos.com` vs. AutosScan Go + Datastar, plus Immediate Quick Wins & Strategic Re-Architecture tracks.
- [benchmarks/comparison-summary.json](benchmarks/comparison-summary.json) — Raw extracted Lighthouse metrics across all 16 runs.

## Deployment (Coolify + Pulumi + GitHub Actions)

- **Container:** Multi-stage [Dockerfile](Dockerfile) (`golang:1.26-alpine` → `alpine:3.21`, non-root UID `1000`, `9.7 MB`, `GET /health` healthcheck).
- **Infrastructure as Code:** [infra/index.ts](infra/index.ts) provisions the Coolify project, `ApplicationDockerImage` (`ghcr.io/azael-tech-training/auto-scan-rev-eng:latest`, `http://autos-scan.alacranium.com`, `128m` memory cap, zero-downtime healthcheck swaps), env vars, and deployment.
- **CI/CD:** [.github/workflows/deploy.yml](.github/workflows/deploy.yml) runs `go vet` + `go test`, builds & pushes `linux/amd64` images to GHCR on push to `main`, and triggers a zero-downtime Coolify redeploy.
