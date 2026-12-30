package upstream

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestParseCatalogAndSearch(t *testing.T) {
	raw := []byte(`{"version":"abc123","entities":{"models":{"powertrains":["ICE","HEV","EV"],"makes":[{"n":"Nissan","s":"nissan","m":[["Versa","versa",0],["Leaf","leaf",2]]},{"n":"Toyota","s":"toyota","m":[["Prius","prius",1]]}]}}}`)
	cat, err := ParseCatalog(raw, time.Now())
	if err != nil {
		t.Fatalf("ParseCatalog: %v", err)
	}
	if cat.TotalModels != 3 || len(cat.Makes) != 2 {
		t.Fatalf("unexpected totals: makes=%d models=%d", len(cat.Makes), cat.TotalModels)
	}
	if cat.Makes[0].Models[1].Powertrain != "EV" {
		t.Fatalf("expected Leaf powertrain EV, got %s", cat.Makes[0].Models[1].Powertrain)
	}

	ev := SearchCatalog(cat, "", "", "EV", 10)
	if len(ev) != 1 || ev[0].Slug != "leaf" {
		t.Fatalf("expected 1 EV match (leaf), got %+v", ev)
	}
	q := SearchCatalog(cat, "nissan versa", "", "", 10)
	if len(q) != 1 || q[0].Slug != "versa" {
		t.Fatalf("expected versa match, got %+v", q)
	}
}

func TestParseFuseboxPage(t *testing.T) {
	html := []byte(`<!doctype html><html><body>
<h1>Diagrama de fusibles Nissan Versa 2026</h1>
<a href="/nissan/versa/info/fusibles/2026">2026</a>
<a href="/nissan/versa/info/fusibles/2025">2025</a>
<script>
window.fuseboxesData = [{"boxName":"Caja interior","boxAspectRatio":1.333,"boxThumbnail":"https://images.opinautos.com/b0.webp","fuses":[{"id":"5","kind":{"type":"fuse","format":"micro"},"layout":{"top":10.5,"left":20.5,"width":8.0,"height":4.0}}]}];
</script>
<div class="fusebox-section" id="fusebox0">
  <table><tr class="row-fuse" data-fuse-id="5" data-fuse-index="4">
    <td><div class="fusetype">Fusible <span class="format">MICRO2</span></div><span class="amp" style="background-color:#0124bf">15A</span></td>
    <td><span class="fuseid">5</span></td>
    <td><span class="fuseIcon" title="ESTEREO"></span></td>
    <td><div class="fusedesc">Sistema de audio</div></td>
  </tr></table>
</div>
</body></html>`)

	fp, err := ParseFuseboxPage(html, "nissan", "Nissan", "versa", "Versa", "2026", "", time.Now())
	if err != nil {
		t.Fatalf("ParseFuseboxPage: %v", err)
	}
	if len(fp.Boxes) != 1 || fp.TotalFuses != 1 {
		t.Fatalf("unexpected boxes=%d totalFuses=%d", len(fp.Boxes), fp.TotalFuses)
	}
	if fp.Boxes[0].Hotspots[0].Amp != "15A" || fp.Boxes[0].Hotspots[0].Description != "Sistema de audio" {
		t.Fatalf("hotspot enrichment failed: %+v", fp.Boxes[0].Hotspots[0])
	}
	if len(fp.Years) != 2 {
		t.Fatalf("expected 2 years, got %d", len(fp.Years))
	}
}

func TestParseFuseboxRichEcoSportAndFilteredPage(t *testing.T) {
	// 1. Rich JSON with SVG chassis, JCase cartridge, mini fuse, relay, and individualFusePages
	rich := []byte(`<!doctype html><html><body>
<h1>Diagrama de fusibles Ford EcoSport 2014</h1>
<script>
window.fuseboxesData = [{
  "boxName":"Caja motor",
  "boxDescription":"En el compartimiento del motor.",
  "boxAspectRatio":0.93,
  "fuses":[
    {"id":"SVG1","kind":{"type":"svg","format":""},"layout":{"top":0,"left":0,"width":100,"height":100},"svgPaths":["M 0 0 L 100 0 L 100 100 Z"],"svgViewBoxH":100},
    {"id":"1","kind":{"type":"fuse","format":"cartridge-j","amp":40},"layout":{"top":8,"left":30,"width":8,"height":7},"description":"Sistema ABS","relatedEntities":["SISTEMA_ABS"],"individualFusePages":[{"url":"/ford/ecosport/info/fusibles/2014/mexico/fusible-abs","problemsTitle":"Ver problemas ABS"}]},
    {"id":"R1","kind":{"type":"relay","format":"full","notUsed":false},"layout":{"top":20,"left":40,"width":14,"height":14},"description":"Encendido"}
  ]
}];
</script></body></html>`)

	fp, err := ParseFuseboxPage(rich, "ford", "Ford", "ecosport", "EcoSport", "2014", "mexico", time.Now())
	if err != nil {
		t.Fatalf("ParseFuseboxPage rich: %v", err)
	}
	if len(fp.Boxes) != 1 || len(fp.Boxes[0].Hotspots) != 3 {
		t.Fatalf("expected 1 box with 3 hotspots, got %+v", fp.Boxes)
	}
	hs1 := fp.Boxes[0].Hotspots[1]
	if hs1.Amp != "40A" || hs1.AmpColor != "#0EB159" || hs1.FormatLabel != "JCase" {
		t.Fatalf("unexpected JCase ISO color/format: %+v", hs1)
	}
	if len(hs1.RelatedEntities) != 1 || hs1.RelatedEntities[0] != "Sistema abs" {
		t.Fatalf("unexpected related entities: %+v", hs1.RelatedEntities)
	}
	if len(fp.Boxes[0].Rows) != 2 {
		t.Fatalf("expected 2 synthesized rows (excluding svg), got %d", len(fp.Boxes[0].Rows))
	}

	// 2. Individual fuse highlight page (filteredFuses inline IIFE JSON)
	indiv := []byte(`<!doctype html><html><head><title>Fusible del aire acondicionado Ford EcoSport 2014 - Opinautos</title></head><body><script>
})({"boxName":"Caja pasajeros","boxAspectRatio":0.61,"fuses":[{"id":"1","kind":{"type":"fuse","format":"mini","amp":7.5},"layout":{"top":8,"left":3,"width":10,"height":7},"description":"Embrague del aire acondicionado"}],"filteredFuses":[{"id":"1"}]});
</script></body></html>`)
	fp2, err := ParseFuseboxPage(indiv, "ford", "Ford", "ecosport", "EcoSport", "2014", "mexico/fusible-aire-acondicionado", time.Now())
	if err != nil {
		t.Fatalf("ParseFuseboxPage indiv: %v", err)
	}
	if len(fp2.Boxes) != 1 || len(fp2.Boxes[0].HighlightedIDs) != 1 || fp2.Boxes[0].HighlightedIDs[0] != "1" {
		t.Fatalf("expected highlightedId '1', got %+v", fp2.Boxes)
	}
	if fp2.Boxes[0].Hotspots[0].AmpColor != "#622f08" {
		t.Fatalf("expected 7.5A brown ISO color #622f08, got %s", fp2.Boxes[0].Hotspots[0].AmpColor)
	}
}

func TestClientWAFDetectionAndCaching(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/blocked":
			w.Header().Set("Server", "rdwr")
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte("blocked"))
		case "/":
			hits.Add(1)
			_, _ = w.Write([]byte(`<script>"dataUrl":"/utils/search-autocomplete/v1"</script>`))
		case "/utils/search-autocomplete/v1":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"version":"v1","entities":{"models":{"powertrains":["ICE"],"makes":[{"n":"Nissan","s":"nissan","m":[["Versa","versa",0]]}]}}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	c := NewClient(Config{BaseURL: srv.URL, CacheTTL: time.Minute})
	ctx := context.Background()

	// Cached fetch should hit upstream once
	if _, err := c.GetCatalog(ctx, false); err != nil {
		t.Fatalf("first GetCatalog: %v", err)
	}
	if _, err := c.GetCatalog(ctx, false); err != nil {
		t.Fatalf("second GetCatalog: %v", err)
	}
	if hits.Load() != 1 {
		t.Fatalf("expected 1 upstream hit due to cache, got %d", hits.Load())
	}

	// Force refresh bypasses cache
	if _, err := c.GetCatalog(ctx, true); err != nil {
		t.Fatalf("refresh GetCatalog: %v", err)
	}
	if hits.Load() != 2 {
		t.Fatalf("expected 2 upstream hits after refresh, got %d", hits.Load())
	}

	// WAF detection returns UpstreamBlockedError
	_, _, err := c.fetchBytes(ctx, http.MethodGet, "/blocked", nil, "")
	if err == nil {
		t.Fatal("expected WAF error")
	}
	if _, ok := err.(*UpstreamBlockedError); !ok {
		t.Fatalf("expected *UpstreamBlockedError, got %T: %v", err, err)
	}
}
