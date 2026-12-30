# Stakeholder Performance, Accessibility & Re-Architecture Audit: `opinautos.com`

**Scope:** Full automotive diagnostic & ownership journey on [opinautos.com](https://www.opinautos.com/) across 4 representative pages:
1. **Home & Global Smart Search** — `https://www.opinautos.com/`
2. **Model Hub (`Nissan Versa`)** — `https://www.opinautos.com/nissan/versa`
3. **Diagnostic Problem Reports (`Fallas`)** — `https://www.opinautos.com/nissan/versa/defectos`
4. **Interactive Fusebox Diagrams (`Fusibles 2026`)** — `https://www.opinautos.com/nissan/versa/info/fusibles/2026`

**Goal:** Analyze every functional capability `opinautos.com` offers, quantify why its live pages suffer heavy mobile payloads (`1.6–3.0 MB`, up to `256` HTTP requests, `3.8 MB` decoded JS, and `4.9–5.9 s` Mobile Speed Index despite a fast `~110 ms` Heroku origin), and benchmark a rebuilt **Go + Datastar SSE** platform powered by **real-time HTTP upstream data** (zero static JSON dumps).

---

## 1. Functional Inventory of `opinautos.com` (10 Core Pillars)

| # | Feature / Module | Live URL Pattern | Underlying Data / Mechanism | Rebuilt Status |
| :--- | :--- | :--- | :--- | :--- |
| 1 | **Smart Search & Vehicle Autocomplete** | `/`, `POST /utils/smart-search`, `/utils/search-autocomplete/<ver>` | Versioned JSON catalog (**96 makes, 2,521 models, 7 powertrains**: `ICE/MHEV/HEV/PHEV/EV/FCEV/mixed`) + NLP redirect API | **Live HTTP + Datastar SSE** |
| 2 | **Brand & Model Directory** | `/elegirmarca`, `/{make}/elegirmodelo` | Full brand logos + model directory by powertrain | **Live HTTP + SSE filter** |
| 3 | **Model Hub Dashboard** | `/{make}/{model}` | Summary links, recent owner reports, popular comparisons | **Live HTTP + `<dialog>` preview** |
| 4 | **Fallas y Problemas (Diagnostic Q&A)** | `/{make}/{model}/defectos[/{tag}]`, `/defectos/{id}/{slug}` | Paginated owner reports, subsystem tags, community answers & verified solutions | **Live HTTP + SSE modal** |
| 5 | **Interactive Fusebox Diagrams** | `/{make}/{model}/info/fusibles`, `/fusibles/{year}[/{variant}]` | Embedded `window.fuseboxesData` JSON (boxes, aspect ratios, thumbnails, % hotspot coords) + HTML circuit tables | **Live HTTP + SVG hotspot map & SSE search** |
| 6 | **Dashboard Warning Lights** | `/{make}/{model}/info/luces-testigo` | Icon + meaning + 3-tier severity (`RiskLevel--1/2/3`) | **Live HTTP + SSE severity/text filter** |
| 7 | **DIY Repair Guides** | `/{make}/{model}/guias`, `/guias/{slug}` | Categorized step-by-step repair guides with inline images | **Live HTTP + clean heading hierarchy** |
| 8 | **Owner & Workshop Manuals** | `/{make}/{model}/info/manuales`, `/taller-reparacion`, `/{year}` | Cover cards, direct official PDF links (`manuals.startmycar.com`), page preview thumbnails | **Live HTTP + direct PDF** |
| 9 | **Owner Reviews & Ratings** | `/{make}/{model}/opiniones` | Star ratings, `Lo mejor` / `Lo peor`, owner reviews & helpfulness votes | **Live HTTP + lightweight SVG stars** |
| 10 | **Head-to-Head Model Comparator** | `/{make}/{model}/comparar/{make2}/{model2}` | Subsystem defect incidence bars grouped by category (up to `595` rows) | **Live HTTP + SSE compact/search view** |

---

## 2. Executive Benchmark Summary (Google Lighthouse — Desktop & Mobile 4G)

All **16 Lighthouse runs** (8 live + 8 rebuilt) were executed with Google Lighthouse CLI (`mainDocumentUrl === requestedUrl` verified across all 16 runs — zero WAF or redirect distortion). For fair comparison, production CDN estimates add **`+50–100 ms`** network TTFB to local Go server timings.

### Mobile 4G Comparison (Primary Bottleneck Surface)

| Page | Metric | Live `opinautos.com` | Rebuilt Go + Datastar (Local / Est. Prod) | Delta |
| :--- | :--- | ---: | ---: | :--- |
| **Home (`/`)** | Scores (P / A / BP / SEO) | 86 / 88 / 100 / 75 | **100 / 100 / 100 / 100** | **+14P / +12A / +25SEO** |
| | LCP / Speed Index | 3,698 ms / 2,926 ms | **752 ms** (~850 ms prod) / **752 ms** | **~4.3–4.9× faster LCP** |
| | Transfer / Reqs / Decoded JS | 730 KB / 52 reqs / 843 KB JS | **71 KB / 17 reqs / 32 KB JS** | **-90% bytes / -96% JS** |
| **Model Hub (`/nissan/versa`)** | Scores (P / A / BP / SEO) | 85 / 85 / 77 / 75 | **100 / 100 / 100 / 100** | **+15P / +15A / +23BP / +25SEO** |
| | LCP / Speed Index | 2,937 ms / **5,894 ms** | **751 ms** (~850 ms prod) / **751 ms** | **~7.8× faster SI** |
| | Transfer / Reqs / Domains | **2,996 KB / 239 reqs / 36 domains** | **29 KB / 6 reqs / 2 domains** | **-99.0% bytes / -97% reqs** |
| | Decoded JS | **3,751 KB** (54 scripts) | **32 KB** (1 script) | **-99.1% JS** |
| **Defects (`/defectos`)** | Scores (P / A / BP / SEO) | 87 / **81** / 77 / 75 | **100 / 100 / 100 / 100** | **+13P / +19A / +23BP / +25SEO** |
| | LCP / Speed Index / TBT | 2,752 ms / 4,970 ms / 111 ms | **752 ms / 752 ms / 0 ms** | **-100% TBT / ~6.6× faster SI** |
| | Transfer / Reqs / Decoded JS | 1,655 KB / 219 reqs / 2,803 KB JS | **36 KB / 6 reqs / 32 KB JS** | **-97.8% bytes / -98.9% JS** |
| **Fuseboxes (`/fusibles/2026`)** | Scores (P / A / BP / SEO) | 86 / 85 / **73** / 85 | **100 / 100 / 100 / 100** | **+14P / +15A / +27BP / +15SEO** |
| | LCP / Speed Index | 3,127 ms / 4,859 ms | **753 ms** (~850 ms prod) / **753 ms** | **~6.5× faster SI** |
| | Transfer / Reqs / Domains | **2,451 KB / 256 reqs / 38 domains** | **46 KB / 7 reqs / 3 domains** | **-98.1% bytes / -97% reqs** |
| | Decoded JS | **3,809 KB** (53 scripts) | **32 KB** (1 script) | **-99.2% JS** |

### Desktop Comparison

| Page | Live Scores (P/A/BP/SEO) | Rebuilt Scores (P/A/BP/SEO) | Live LCP / Transfer / JS | Rebuilt LCP (Local / Est. Prod) / Transfer / JS |
| :--- | :--- | :--- | :--- | :--- |
| **Home (`/`)** | 96 / 88 / 100 / 75 | **100 / 100 / 100 / 100** | 1,186 ms / 730 KB / 843 KB | **202 ms** (~280 ms prod) / **71 KB** / **32 KB** |
| **Model Hub** | 95 / 85 / 77 / 75 | **100 / 100 / 100 / 100** | 1,051 ms / 1,471 KB / 3,529 KB | **203 ms** (~280 ms prod) / **29 KB** / **32 KB** |
| **Defects** | 90 / 81 / 77 / 75 | **100 / 100 / 100 / 100** | 1,391 ms / 1,412 KB / 3,376 KB | **203 ms** (~280 ms prod) / **36 KB** / **32 KB** |
| **Fuseboxes 2026** | 89 / 85 / 77 / 85 | **100 / 100 / 100 / 100** | 1,421 ms / 1,672 KB / 3,731 KB | **205 ms** (~285 ms prod) / **46 KB** / **32 KB** |

---

## 3. Forensic Root-Cause Analysis: Why Live `opinautos.com` Degrades Despite a Fast `~110 ms` Origin

1. **AdSense & Video Ad Waterfall Consumes 80–91% of Mobile Bandwidth:**
   - Although Heroku responds with HTML in `105–130 ms` (`server-timing: app;dur=2`), every interior page injects **6–18 AdSense slots** (`pagead2.googlesyndication.com`, `tpc.googlesyndication.com`, `googleads.g.doubleclick.net`, `fundingchoicesmessages.google.com`) that trigger **auto-loading video ad XHR segments** (`googlevideo.com/videoplayback`, `600–690 KB` on mobile 4G), inflating `/nissan/versa` to **`2,996 KB` across `239` requests and `36` domains**, and `/fusibles/2026` to **`2,451 KB` across `256` requests and `38` domains**.
2. **Legacy Frankenstein JavaScript Stack (`3.75–3.81 MB` Decoded JS):**
   - Interior pages simultaneously load **jQuery 1.12.4** (2016 release), **Lodash**, **Preact-compat**, `ugly.js`, `ugly-tracking.js`, `ugly-page-actions.js`, `bundle-modal-flows.js`, GA4 (`608 KB` decoded), Aleph tracking (`tracking.rewise.ai`), and AdSense runtime (`1.75 MB` decoded).
3. **Unnecessary Asset & DOM Bloat:**
   - Homepage downloads `home-background.jpg` (`112 KB`) **twice** (with and without `?v=b8bc94` = `224 KB`).
   - `/defectos` renders **2,704 DOM nodes**; `/opiniones` injects **500 separate `<img>` star icons**; `/comparar` dumps **595 `.TagComparisonRow` elements** into the DOM at once.
4. **Systemic Accessibility & SEO Defects:**
   - **Zero `<main>` landmark (`landmark-one-main`)** across all 4 audited pages.
   - **Zero `<h1>`** on Homepage (`/`) and defect detail pages, and **15 separate `<h1>` tags** on `/guias`.
   - **Missing `alt` attributes (`image-alt`)**, unlabeled icon links (`link-name`), unlabeled `<select>` on fuseboxes (`select-name`), `javascript:` pseudo-links failing `crawlable-anchors`, missing `<meta name="description">`, duplicate `id="row-fuse5"` in fuse tables, nested `<a>` inside `<a>` on `/luces-testigo`, and **zero JSON-LD structured data** across all pages.

---

## 4. Two-Track Stakeholder Roadmap

### Track 1 — Immediate Quick Wins on Existing `opinautos.com` (1–2 Weeks)
1. **Fix duplicate hero image & lazy-load below-the-fold AdSense slots:** Remove the duplicate `home-background.jpg` URL (`-112 KB`), disable auto-video ads on mobile 4G, and defer below-the-fold ad slots via `IntersectionObserver` — immediately cuts Mobile Speed Index from `4.9–5.9 s` to `< 2.0 s`.
2. **Patch high-impact SEO & WCAG 2.1 AA bugs (raises SEO `75 → 100` & A11y `81–88 → 98+`):**
   - Add `<main>`, `<meta name="description">`, and exactly one `<h1>` per page (change `/guias` category headings to `<h2>`).
   - Replace `javascript:mostrarLogin()` / `javascript:void(0)` with semantic `<button type="button">` or real `href` routes.
   - Add `<label>` to the fusebox year `<select>`, fix duplicate `id="row-fuse*"` attributes, remove nested `<a>` tags on `/luces-testigo`, and add descriptive `alt` text (or `alt=""` for decorative icons).
3. **Replace 500 star `<img>` tags on `/opiniones` with an inline SVG sprite** and paginate/collapse `/comparar` (`595` rows → Top 10 + filter).

### Track 2 — Strategic Re-Architecture: Go + Datastar SSE + Shared JSON BFF
Our live prototype (`autos-scan-rev-eng`) demonstrates the upper-bound outcome:
1. **Perfect `100 / 100 / 100 / 100` Lighthouse Scores** across all 4 core routes on both Desktop and Mobile 4G (`0 ms` TBT, `0.000` CLS).
2. **98–99% Payload & JS Reduction:** Single `32 KB` decoded (`~10 KB` gzipped) vendored Datastar runtime replaces `3.8 MB` of jQuery + Lodash + Preact + AdSense + trackers.
3. **Interactive Real-Time UX Without SPA Bloat:** Clickable SVG fusebox hotspot diagrams, live circuit search, warning light severity filtering, native `<dialog>` defect previews, and 2,521-model autocomplete all run over compressed Datastar SSE backed by cached, `singleflight`-deduplicated real-time HTTP upstream calls.
4. **Shared `/api/v1/*` JSON BFF:** Exposes structured catalog, smart-search, defects, fuseboxes, warning lights, guides, manuals, reviews, and comparisons for reuse across web, iOS/Android mobile apps, or OBD-II scanner companion apps.
