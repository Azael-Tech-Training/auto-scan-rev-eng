package web

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"autos-scan-rev-eng/internal/upstream"
	staticassets "autos-scan-rev-eng/web"
)

func newMockUpstream(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/":
			_, _ = w.Write([]byte(`<script>"dataUrl":"/utils/search-autocomplete/test1"</script>`))
		case "/utils/search-autocomplete/test1":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"version":"test1","entities":{"models":{"powertrains":["ICE","EV"],"makes":[{"n":"Nissan","s":"nissan","m":[["Versa","versa",0],["Leaf","leaf",1]]},{"n":"Volkswagen","s":"volkswagen","m":[["Jetta","jetta",0]]}]}}}`))
		case "/utils/smart-search":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"success":true,"redirect":"/nissan/versa/defectos"}`))
		case "/nissan/versa":
			_, _ = w.Write([]byte(`<html><body><div class="Report"><h3 class="TitleListing"><a href="/nissan/versa/defectos/101/no-arranca">No arranca</a></h3><div class="js-report-body">Al girar la llave no da marcha.</div></div><a href="/nissan/versa/comparar/volkswagen/jetta">Volkswagen Jetta</a></body></html>`))
		case "/nissan/versa/defectos":
			_, _ = w.Write([]byte(`<html><body><h1>Problemas y fallas Nissan Versa</h1><div class="Report"><h3 class="TitleListing"><a href="/nissan/versa/defectos/101/no-arranca">No arranca</a></h3><div class="TagList"><a class="TagLink" href="/nissan/versa/defectos/bateria">Batería</a></div><div class="js-report-body">Síntoma eléctrico.</div></div></body></html>`))
		case "/nissan/versa/defectos/101/no-arranca":
			_, _ = w.Write([]byte(`<html><body><h3 class="TitleReport">No arranca</h3><div class="js-report-body">Detalle completo del problema.</div><div class="CommentCard CommentCard--labelSolution" data-comment-id="c1"><div class="CommentCard__body"><div class="AuthorShort"><a href="/u">Carlos</a><span class="fecha">hace 1 día</span></div><div class="Text">Revisa el relé de arranque.</div></div></div></body></html>`))
		case "/nissan/versa/info/fusibles":
			_, _ = w.Write([]byte(`<html><body><h1>Fusibles Nissan Versa</h1><a href="/nissan/versa/info/fusibles/2026">2026</a></body></html>`))
		case "/nissan/versa/info/fusibles/2026":
			_, _ = w.Write([]byte(`<html><body><h1>Fusibles Nissan Versa 2026</h1><script>
window.fuseboxesData = [{"boxName":"Caja interior","boxAspectRatio":1.33,"boxThumbnail":"https://images.opinautos.com/test.webp","fuses":[{"id":"5","kind":{"type":"fuse","format":"micro"},"layout":{"top":10,"left":20,"width":8,"height":5}}]}];
</script><div class="fusebox-section"><table><tr class="row-fuse" data-fuse-id="5"><td><span class="amp">15A</span></td><td><span class="fuseid">5</span></td><td><div class="fusedesc">Sistema de audio</div></td></tr></table></div></body></html>`))
		case "/nissan/versa/info/luces-testigo":
			_, _ = w.Write([]byte(`<html><body><h1>Luces testigo Nissan Versa</h1><table class="WarningLights__table"><tr class="WarningLights__row"><td class="col-image"><img src="https://images.rewise.ai/abs.png" alt="ABS"></td><td class="col-contents"><strong>Luz ABS</strong><div>Falla en frenos ABS</div><div class="mt-1"><span class="RiskLevel--3 RiskLevel">RIESGO ALTO</span></div></td></tr></table></body></html>`))
		case "/nissan/versa/comparar/volkswagen/jetta":
			_, _ = w.Write([]byte(`<html><body><div class="marca1"><div class="tagGroup"><h3 class="Subtitle">Mecánica</h3><div class="TagComparisonRow"><a href="/nissan/versa/defectos/motor">Motor</a><div class="TagComparisonRow__bar" style="width: 90%"></div></div></div></div><div class="marca2"><div class="tagGroup"><h3 class="Subtitle">Mecánica</h3><div class="TagComparisonRow"><a href="/volkswagen/jetta/defectos/motor">Motor</a><div class="TagComparisonRow__bar" style="width: 75%"></div></div></div></div></body></html>`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
}

func TestServerPagesSSEAndAPI(t *testing.T) {
	up := newMockUpstream(t)
	defer up.Close()

	subStatic, err := fs.Sub(staticassets.StaticFS, "static")
	if err != nil {
		t.Fatal(err)
	}
	client := upstream.NewClient(upstream.Config{BaseURL: up.URL, CacheTTL: time.Minute})
	srv, err := NewServer(client, subStatic)
	if err != nil {
		t.Fatal(err)
	}
	h := srv.Handler()

	// 1. Core SSR pages + favicon + healthz
	for _, path := range []string{
		"/",
		"/elegirmarca",
		"/nissan/elegirmodelo",
		"/nissan/versa",
		"/nissan/versa/defectos",
		"/nissan/versa/defectos/101/no-arranca",
		"/nissan/versa/info/fusibles",
		"/nissan/versa/info/fusibles/2026",
		"/nissan/versa/info/luces-testigo",
		"/nissan/versa/comparar/volkswagen/jetta",
		"/favicon.ico",
		"/health",
		"/healthz",
		"/api/v1/catalog",
		"/api/v1/models/nissan/versa",
		"/api/v1/models/nissan/versa/fusibles/2026",
	} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s: expected 200, got %d (%s)", path, rec.Code, rec.Body.String()[:min(len(rec.Body.String()), 200)])
		}
	}

	// 2. Datastar SSE routes return text/event-stream and patch DOM
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, `/sse/fuse-filter?make=nissan&model=versa&year=2026&box=0&selected=5`, nil)
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("SSE fuse-filter status=%d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/event-stream") {
		t.Fatalf("expected text/event-stream, got %q", ct)
	}
	if !strings.Contains(rec.Body.String(), "Sistema de audio") {
		t.Fatalf("expected patched fuse circuit in SSE output, got: %s", rec.Body.String())
	}

	// 3. Defect modal SSE opens native <dialog> via showModal()
	rec2 := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodGet, `/sse/defect-modal?path=/nissan/versa/defectos/101/no-arranca`, nil)
	h.ServeHTTP(rec2, req2)
	if !strings.Contains(rec2.Body.String(), "showModal()") || !strings.Contains(rec2.Body.String(), "relé de arranque") {
		t.Fatalf("expected modal patch + showModal() in SSE, got: %s", rec2.Body.String())
	}
}
