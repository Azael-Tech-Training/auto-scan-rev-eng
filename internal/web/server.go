package web

import (
	"bytes"
	"compress/gzip"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"net/http"
	"os"
	"strings"
	"time"

	"autos-scan-rev-eng/internal/upstream"
)

//go:embed templates/*.html
var templateFS embed.FS

// Server serves the SSR + Datastar SSE web UI and /api/v1 JSON BFF.
type Server struct {
	client    *upstream.Client
	templates *template.Template
	staticFS  fs.FS
	mux       *http.ServeMux
}

// NewServer constructs a configured HTTP handler for AutosScan.
func NewServer(client *upstream.Client, staticFS fs.FS) (*Server, error) {
	funcs := template.FuncMap{
		"add": func(a, b int) int { return a + b },
		"sub": func(a, b int) int { return a - b },
		"seq": func(n int) []int {
			if n < 0 {
				n = 0
			}
			out := make([]int, n)
			for i := range out {
				out[i] = i + 1
			}
			return out
		},
		"umamiWebsiteID": func() string {
			return strings.TrimSpace(os.Getenv("UMAMI_WEBSITE_ID"))
		},
		"umamiDomains": func() string {
			return strings.TrimSpace(os.Getenv("UMAMI_DOMAINS"))
		},
		"umamiScriptURL": func() string {
			if u := strings.TrimSpace(os.Getenv("UMAMI_SCRIPT_URL")); u != "" {
				return u
			}
			return "https://pulse.alacranium.com/script.js"
		},
	}

	tmpl, err := template.New("layout").Funcs(funcs).ParseFS(templateFS, "templates/*.html")
	if err != nil {
		return nil, fmt.Errorf("parse templates: %w", err)
	}

	s := &Server{
		client:    client,
		templates: tmpl,
		staticFS:  staticFS,
		mux:       http.NewServeMux(),
	}
	s.registerRoutes()
	return s, nil
}

// Handler returns the root http.Handler with gzip compression (skipping SSE) and security headers.
func (s *Server) Handler() http.Handler {
	staticHandler := http.StripPrefix("/static/", http.FileServerFS(s.staticFS))
	root := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/static/") && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
			staticHandler.ServeHTTP(w, r)
			return
		}
		s.mux.ServeHTTP(w, r)
	})
	return s.securityMiddleware(s.gzipMiddleware(root))
}

func (s *Server) registerRoutes() {
	// Favicon & health (static assets handled before ServeMux to keep /{make}/{model} routes clean)
	s.mux.HandleFunc("GET /favicon.ico", s.handleFavicon)
	s.mux.HandleFunc("GET /health", s.handleHealth)
	s.mux.HandleFunc("GET /healthz", s.handleHealth)

	// Datastar SSE endpoints (explicitly excluded from outer gzip middleware)
	s.mux.HandleFunc("GET /sse/autocomplete", s.handleSSEAutocomplete)
	s.mux.HandleFunc("POST /sse/smart-search", s.handleSSESmartSearch)
	s.mux.HandleFunc("GET /sse/catalog", s.handleSSECatalog)
	s.mux.HandleFunc("GET /sse/defect-modal", s.handleSSEDefectModal)
	s.mux.HandleFunc("GET /sse/fuse-filter", s.handleSSEFuseFilter)
	s.mux.HandleFunc("GET /sse/lights-filter", s.handleSSELightsFilter)
	s.mux.HandleFunc("GET /sse/compare-filter", s.handleSSECompareFilter)

	// Clean JSON BFF API (/api/v1/*)
	s.mux.HandleFunc("GET /api/v1/catalog", s.handleAPICatalog)
	s.mux.HandleFunc("POST /api/v1/smart-search", s.handleAPISmartSearch)
	s.mux.HandleFunc("GET /api/v1/models/{make}/{model}", s.handleAPIModelHub)
	s.mux.HandleFunc("GET /api/v1/models/{make}/{model}/defectos", s.handleAPIDefects)
	s.mux.HandleFunc("GET /api/v1/models/{make}/{model}/fusibles", s.handleAPIFuseboxIndex)
	s.mux.HandleFunc("GET /api/v1/models/{make}/{model}/fusibles/{year}", s.handleAPIFuseboxYear)
	s.mux.HandleFunc("GET /api/v1/models/{make}/{model}/luces-testigo", s.handleAPIWarningLights)
	s.mux.HandleFunc("GET /api/v1/models/{make}/{model}/guias", s.handleAPIGuides)
	s.mux.HandleFunc("GET /api/v1/models/{make}/{model}/manuales", s.handleAPIManuals)
	s.mux.HandleFunc("GET /api/v1/models/{make}/{model}/opiniones", s.handleAPIReviews)
	s.mux.HandleFunc("GET /api/v1/models/{make}/{model}/comparar/{make2}/{model2}", s.handleAPICompare)

	// Progressive-enhancement redirects & pages
	s.mux.HandleFunc("GET /buscar", s.handleSearchRedirect)
	s.mux.HandleFunc("GET /ir-fusible", s.handleFuseYearRedirect)
	s.mux.HandleFunc("GET /elegirmarca", s.handleBrands)
	s.mux.HandleFunc("GET /{make}/elegirmodelo", s.handleBrandModels)

	// Model sub-pages (mirroring Opinautos URL structure seamlessly!)
	s.mux.HandleFunc("GET /{make}/{model}/defectos/{id}/{slug}", s.handleDefectDetail)
	s.mux.HandleFunc("GET /{make}/{model}/defectos/{tag}", s.handleDefects)
	s.mux.HandleFunc("GET /{make}/{model}/defectos", s.handleDefects)
	s.mux.HandleFunc("GET /{make}/{model}/info/fusibles/{year}/{variant...}", s.handleFuseboxYear)
	s.mux.HandleFunc("GET /{make}/{model}/info/fusibles/{year}", s.handleFuseboxYear)
	s.mux.HandleFunc("GET /{make}/{model}/info/fusibles", s.handleFuseboxIndex)
	s.mux.HandleFunc("GET /{make}/{model}/info/luces-testigo", s.handleWarningLights)
	s.mux.HandleFunc("GET /{make}/{model}/guias/{slug}", s.handleGuideDetail)
	s.mux.HandleFunc("GET /{make}/{model}/guias", s.handleGuides)
	s.mux.HandleFunc("GET /{make}/{model}/info/manuales/taller-reparacion", s.handleManualsTaller)
	s.mux.HandleFunc("GET /{make}/{model}/info/manuales/{year}", s.handleManualDetail)
	s.mux.HandleFunc("GET /{make}/{model}/info/manuales", s.handleManualsOwner)
	s.mux.HandleFunc("GET /{make}/{model}/opiniones", s.handleReviews)
	s.mux.HandleFunc("GET /{make}/{model}/comparar/{make2}/{model2}", s.handleCompare)
	s.mux.HandleFunc("GET /{make}/{model}", s.handleModelHub)
	s.mux.HandleFunc("GET /{$}", s.handleHome)
}

func (s *Server) handleFavicon(w http.ResponseWriter, r *http.Request) {
	data, err := fs.ReadFile(s.staticFS, "favicon.svg")
	if err != nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	w.Header().Set("Content-Type", "image/svg+xml")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	_, _ = w.Write(data)
}

func (s *Server) renderPage(w http.ResponseWriter, status int, data PageData) {
	var buf bytes.Buffer
	if err := s.templates.ExecuteTemplate(&buf, "layout", data); err != nil {
		http.Error(w, "template error: "+err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(buf.Bytes())
}

func (s *Server) renderFragment(name string, data any) (string, error) {
	var buf bytes.Buffer
	if err := s.templates.ExecuteTemplate(&buf, name, data); err != nil {
		return "", err
	}
	return buf.String(), nil
}

func (s *Server) renderUpstreamError(w http.ResponseWriter, err error) {
	status := http.StatusBadGateway
	title := "Error al consultar el origen HTTP"
	msg := err.Error()
	var blocked *upstream.UpstreamBlockedError
	if errors.As(err, &blocked) {
		title = "Origen bloqueado por WAF / anti-bot (HTTP 502)"
		msg = fmt.Sprintf("No se pudo acceder a %s (%s). Esta aplicación nunca evade controles anti-bot.", blocked.URL, blocked.Reason)
	}
	s.renderPage(w, status, PageData{
		Page:         "error",
		Title:        title,
		Description:  "Diagnóstico de error HTTP al consultar el origen.",
		ErrorTitle:   title,
		ErrorMessage: msg,
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func makeJSONLD(v any) template.JS {
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return template.JS(b)
}

func formatTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Local().Format("15:04:05")
}

func forceRefresh(r *http.Request) bool {
	return r.URL.Query().Get("refresh") == "1"
}

func (s *Server) securityMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		if strings.HasPrefix(r.URL.Path, "/static/") {
			w.Header().Set("Cache-Control", "public, max-age=86400")
		}
		next.ServeHTTP(w, r)
	})
}

type gzipResponseWriter struct {
	io.Writer
	http.ResponseWriter
}

func (g *gzipResponseWriter) Write(b []byte) (int, error) { return g.Writer.Write(b) }

func (s *Server) gzipMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Skip outer gzip middleware on SSE routes (datastar.NewSSE handles SSE compression)
		if strings.HasPrefix(r.URL.Path, "/sse/") || !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Content-Encoding", "gzip")
		w.Header().Add("Vary", "Accept-Encoding")
		gz, err := gzip.NewWriterLevel(w, gzip.BestSpeed)
		if err != nil {
			next.ServeHTTP(w, r)
			return
		}
		defer gz.Close()
		next.ServeHTTP(&gzipResponseWriter{Writer: gz, ResponseWriter: w}, r)
	})
}
