package web

import (
	"fmt"
	"html/template"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/starfederation/datastar-go/datastar"

	"autos-scan-rev-eng/internal/upstream"
)

type Breadcrumb struct {
	Label string
	Path  string
}

type ModelChrome struct {
	MakeSlug          string
	MakeName          string
	ModelSlug         string
	ModelName         string
	LogoURL           string
	Heading           string
	ActiveTab         string
	RefreshPath       string
	FetchedAtLabel    string
	DefaultRivalMake  string
	DefaultRivalModel string
}

type AutocompleteFrag struct {
	Show  bool
	Items []upstream.ModelRef
}

type CatalogGridFrag struct {
	Query      string
	Powertrain string
	Models     []upstream.ModelRef
}

type FuseboxWorkspaceFrag struct {
	MakeSlug     string
	MakeName     string
	ModelSlug    string
	ModelName    string
	Year         string
	Variant      string
	ActiveBox    int
	Query        string
	SelectedID   string
	SelectedFuse *upstream.FuseRow
	Boxes        []upstream.Fusebox
	CurrentBox   *upstream.Fusebox
	BoxJSON      template.JS
	FilteredRows []upstream.FuseRow
}

type LightsFrag struct {
	Query  string
	Lights []upstream.WarningLight
}

type CompareFrag struct {
	Model1Name string
	Model2Name string
	Query      string
	ShownRows  int
	TotalRows  int
	Groups     []upstream.CompareGroup
}

type PageData struct {
	Page          string
	Title         string
	Description   string
	JSONLD        template.JS
	Breadcrumbs   []Breadcrumb
	Chrome        ModelChrome
	Catalog       *upstream.Catalog
	FeaturedMakes []upstream.Make
	Autocomplete  AutocompleteFrag
	CatalogGrid   CatalogGridFrag
	Make          *upstream.Make
	Hub           *upstream.ModelHub
	Defects       *upstream.DefectList
	Detail        *upstream.DefectDetail
	FuseIndex     *upstream.FuseboxIndex
	FusePage      *upstream.FuseboxPage
	Workspace     FuseboxWorkspaceFrag
	LightsPage    *upstream.WarningLightsPage
	LightsFrag    LightsFrag
	Guides        *upstream.GuidesPage
	Guide         *upstream.GuideDetail
	Manuals       *upstream.ManualsPage
	Manual        *upstream.ManualDetail
	Reviews       *upstream.ReviewsPage
	Compare       *upstream.ComparePage
	CompareFrag   CompareFrag
	ErrorTitle    string
	ErrorMessage  string
}

func defaultRival(makeSlug, modelSlug string) (string, string) {
	if makeSlug == "volkswagen" && modelSlug == "jetta" {
		return "nissan", "versa"
	}
	return "volkswagen", "jetta"
}

func makeChrome(makeSlug, makeName, modelSlug, modelName, heading, tab, refreshPath string, fetchedAt time.Time) ModelChrome {
	rm, rd := defaultRival(makeSlug, modelSlug)
	return ModelChrome{
		MakeSlug:          makeSlug,
		MakeName:          makeName,
		ModelSlug:         modelSlug,
		ModelName:         modelName,
		LogoURL:           "https://static.opinautos.com/images/logos-transparent/" + makeSlug + ".png",
		Heading:           heading,
		ActiveTab:         tab,
		RefreshPath:       refreshPath,
		FetchedAtLabel:    formatTime(fetchedAt),
		DefaultRivalMake:  rm,
		DefaultRivalModel: rd,
	}
}

func (s *Server) handleHome(w http.ResponseWriter, r *http.Request) {
	cat, err := s.client.GetCatalog(r.Context(), forceRefresh(r))
	if err != nil {
		s.renderUpstreamError(w, err)
		return
	}
	featured := cat.Makes
	if len(featured) > 12 {
		featured = featured[:12]
	}
	models := upstream.SearchCatalog(cat, "", "", "", 24)
	s.renderPage(w, http.StatusOK, PageData{
		Page:          "home",
		Title:         "Diagnóstico automotriz, fallas y fusibles en tiempo real",
		Description:   fmt.Sprintf("Explora %d marcas y %d modelos: reportes de fallas, diagramas interactivos de fusibles, luces testigo, manuales PDF, guías DIY y comparativas.", len(cat.Makes), cat.TotalModels),
		Catalog:       cat,
		FeaturedMakes: featured,
		CatalogGrid:   CatalogGridFrag{Models: models},
		JSONLD: makeJSONLD(map[string]any{
			"@context": "https://schema.org",
			"@type":    "WebSite",
			"name":     "AutosScan",
			"inLanguage": "es",
			"description": "Plataforma rápida y accesible de diagnóstico automotriz, diagramas de fusibles y reportes de propietarios.",
		}),
	})
}

func (s *Server) handleBrands(w http.ResponseWriter, r *http.Request) {
	cat, err := s.client.GetCatalog(r.Context(), forceRefresh(r))
	if err != nil {
		s.renderUpstreamError(w, err)
		return
	}
	s.renderPage(w, http.StatusOK, PageData{
		Page:        "brands",
		Title:       "Todas las marcas automotrices",
		Description: fmt.Sprintf("Directorio completo de %d marcas automotrices y %d modelos.", len(cat.Makes), cat.TotalModels),
		Catalog:     cat,
		Breadcrumbs: []Breadcrumb{{Label: "Inicio", Path: "/"}, {Label: "Marcas"}},
	})
}

func (s *Server) handleBrandModels(w http.ResponseWriter, r *http.Request) {
	makeSlug := r.PathValue("make")
	cat, err := s.client.GetCatalog(r.Context(), forceRefresh(r))
	if err != nil {
		s.renderUpstreamError(w, err)
		return
	}
	var found *upstream.Make
	for i := range cat.Makes {
		if cat.Makes[i].Slug == makeSlug {
			found = &cat.Makes[i]
			break
		}
	}
	if found == nil {
		s.renderPage(w, http.StatusNotFound, PageData{
			Page:         "error",
			Title:        "Marca no encontrada",
			Description:  "La marca solicitada no existe en el catálogo.",
			ErrorTitle:   "Marca no encontrada",
			ErrorMessage: fmt.Sprintf("No encontramos la marca %q en el catálogo actual.", makeSlug),
		})
		return
	}
	s.renderPage(w, http.StatusOK, PageData{
		Page:        "brand_models",
		Title:       "Modelos de " + found.Name,
		Description: fmt.Sprintf("Consulta los %d modelos de %s: problemas, fusibles, luces testigo, manuales y opiniones.", len(found.Models), found.Name),
		Make:        found,
		CatalogGrid: CatalogGridFrag{Models: found.Models},
		Breadcrumbs: []Breadcrumb{{Label: "Inicio", Path: "/"}, {Label: "Marcas", Path: "/elegirmarca"}, {Label: found.Name}},
	})
}

func (s *Server) handleModelHub(w http.ResponseWriter, r *http.Request) {
	makeSlug := r.PathValue("make")
	modelSlug := r.PathValue("model")
	hub, err := s.client.GetModelHub(r.Context(), makeSlug, modelSlug, forceRefresh(r))
	if err != nil {
		s.renderUpstreamError(w, err)
		return
	}
	s.renderPage(w, http.StatusOK, PageData{
		Page:        "model_hub",
		Title:       fmt.Sprintf("%s %s — Fallas, fusibles y guías", hub.MakeName, hub.ModelName),
		Description: fmt.Sprintf("Centro de diagnóstico para %s %s: reportes de fallas, diagramas de fusibles, luces testigo, manuales PDF, guías DIY y comparativas.", hub.MakeName, hub.ModelName),
		Hub:         hub,
		Chrome:      makeChrome(hub.MakeSlug, hub.MakeName, hub.ModelSlug, hub.ModelName, hub.MakeName+" "+hub.ModelName, "hub", fmt.Sprintf("/%s/%s?refresh=1", makeSlug, modelSlug), hub.FetchedAt),
		Breadcrumbs: []Breadcrumb{
			{Label: "Inicio", Path: "/"},
			{Label: hub.MakeName, Path: "/" + hub.MakeSlug + "/elegirmodelo"},
			{Label: hub.ModelName},
		},
		JSONLD: makeJSONLD(map[string]any{
			"@context": "https://schema.org",
			"@type":    "Car",
			"name":     hub.MakeName + " " + hub.ModelName,
			"brand":    map[string]any{"@type": "Brand", "name": hub.MakeName},
		}),
	})
}

func (s *Server) handleDefects(w http.ResponseWriter, r *http.Request) {
	makeSlug := r.PathValue("make")
	modelSlug := r.PathValue("model")
	tag := r.PathValue("tag")
	page, _ := strconv.Atoi(r.URL.Query().Get("pag"))
	if page < 1 {
		page = 1
	}
	list, err := s.client.GetDefects(r.Context(), makeSlug, modelSlug, tag, page, forceRefresh(r))
	if err != nil {
		s.renderUpstreamError(w, err)
		return
	}
	refresh := fmt.Sprintf("/%s/%s/defectos", makeSlug, modelSlug)
	if tag != "" {
		refresh += "/" + tag
	}
	refresh += fmt.Sprintf("?pag=%d&refresh=1", page)

	s.renderPage(w, http.StatusOK, PageData{
		Page:        "defects",
		Title:       list.Title,
		Description: fmt.Sprintf("Listado en tiempo real de fallas, problemas y soluciones reportadas por propietarios del %s %s.", list.MakeName, list.ModelName),
		Defects:     list,
		Chrome:      makeChrome(list.MakeSlug, list.MakeName, list.ModelSlug, list.ModelName, list.Title, "defectos", refresh, list.FetchedAt),
		Breadcrumbs: []Breadcrumb{
			{Label: "Inicio", Path: "/"},
			{Label: list.MakeName, Path: "/" + list.MakeSlug + "/elegirmodelo"},
			{Label: list.ModelName, Path: "/" + list.MakeSlug + "/" + list.ModelSlug},
			{Label: "Problemas y fallas"},
		},
	})
}

func (s *Server) handleDefectDetail(w http.ResponseWriter, r *http.Request) {
	makeSlug := r.PathValue("make")
	modelSlug := r.PathValue("model")
	id := r.PathValue("id")
	slug := r.PathValue("slug")
	detail, err := s.client.GetDefectDetail(r.Context(), makeSlug, modelSlug, id, slug, forceRefresh(r))
	if err != nil {
		s.renderUpstreamError(w, err)
		return
	}
	heading := detail.Summary.Title
	if heading == "" {
		heading = "Reporte de falla #" + id
	}
	s.renderPage(w, http.StatusOK, PageData{
		Page:        "defect_detail",
		Title:       fmt.Sprintf("%s — %s %s", heading, detail.MakeName, detail.ModelName),
		Description: fmt.Sprintf("Reporte de falla y soluciones de la comunidad para %s %s: %s", detail.MakeName, detail.ModelName, heading),
		Detail:      detail,
		Chrome:      makeChrome(detail.MakeSlug, detail.MakeName, detail.ModelSlug, detail.ModelName, heading, "defectos", detail.Summary.Path+"?refresh=1", detail.FetchedAt),
		Breadcrumbs: []Breadcrumb{
			{Label: "Inicio", Path: "/"},
			{Label: detail.MakeName, Path: "/" + detail.MakeSlug + "/elegirmodelo"},
			{Label: detail.ModelName, Path: "/" + detail.MakeSlug + "/" + detail.ModelSlug},
			{Label: "Fallas", Path: "/" + detail.MakeSlug + "/" + detail.ModelSlug + "/defectos"},
			{Label: "#" + id},
		},
	})
}

func (s *Server) handleFuseboxIndex(w http.ResponseWriter, r *http.Request) {
	makeSlug := r.PathValue("make")
	modelSlug := r.PathValue("model")
	idx, err := s.client.GetFuseboxIndex(r.Context(), makeSlug, modelSlug, forceRefresh(r))
	if err != nil {
		s.renderUpstreamError(w, err)
		return
	}
	s.renderPage(w, http.StatusOK, PageData{
		Page:        "fusibles_index",
		Title:       idx.Title,
		Description: fmt.Sprintf("Selecciona el año de tu %s %s para explorar sus diagramas interactivos de fusibles y relés.", idx.MakeName, idx.ModelName),
		FuseIndex:   idx,
		Chrome:      makeChrome(idx.MakeSlug, idx.MakeName, idx.ModelSlug, idx.ModelName, idx.Title, "fusibles", fmt.Sprintf("/%s/%s/info/fusibles?refresh=1", makeSlug, modelSlug), idx.FetchedAt),
		Breadcrumbs: []Breadcrumb{
			{Label: "Inicio", Path: "/"},
			{Label: idx.MakeName, Path: "/" + idx.MakeSlug + "/elegirmodelo"},
			{Label: idx.ModelName, Path: "/" + idx.MakeSlug + "/" + idx.ModelSlug},
			{Label: "Fusibles"},
		},
	})
}

func (s *Server) handleFuseboxYear(w http.ResponseWriter, r *http.Request) {
	makeSlug := r.PathValue("make")
	modelSlug := r.PathValue("model")
	year := r.PathValue("year")
	variant := strings.Trim(r.PathValue("variant"), "/")
	fp, err := s.client.GetFuseboxPage(r.Context(), makeSlug, modelSlug, year, variant, forceRefresh(r))
	if err != nil {
		s.renderUpstreamError(w, err)
		return
	}
	boxIdx, _ := strconv.Atoi(r.URL.Query().Get("box"))
	ws := buildFuseWorkspace(fp, boxIdx, r.URL.Query().Get("q"), r.URL.Query().Get("selected"))
	refresh := fmt.Sprintf("/%s/%s/info/fusibles/%s", makeSlug, modelSlug, year)
	if variant != "" {
		refresh += "/" + variant
	}
	refresh += "?refresh=1"

	s.renderPage(w, http.StatusOK, PageData{
		Page:        "fusibles_year",
		Title:       fp.Title,
		Description: fmt.Sprintf("Diagrama interactivo de fusibles y relés del %s %s %s (%d circuitos en %d cajas).", fp.MakeName, fp.ModelName, fp.Year, fp.TotalFuses, len(fp.Boxes)),
		FusePage:    fp,
		Workspace:   ws,
		Chrome:      makeChrome(fp.MakeSlug, fp.MakeName, fp.ModelSlug, fp.ModelName, fp.Title, "fusibles", refresh, fp.FetchedAt),
		Breadcrumbs: []Breadcrumb{
			{Label: "Inicio", Path: "/"},
			{Label: fp.MakeName, Path: "/" + fp.MakeSlug + "/elegirmodelo"},
			{Label: fp.ModelName, Path: "/" + fp.MakeSlug + "/" + fp.ModelSlug},
			{Label: "Fusibles", Path: "/" + fp.MakeSlug + "/" + fp.ModelSlug + "/info/fusibles"},
			{Label: fp.Year},
		},
	})
}

func buildFuseWorkspace(fp *upstream.FuseboxPage, boxIdx int, query, selectedID string) FuseboxWorkspaceFrag {
	if boxIdx < 0 || boxIdx >= len(fp.Boxes) {
		boxIdx = 0
	}
	ws := FuseboxWorkspaceFrag{
		MakeSlug:   fp.MakeSlug,
		MakeName:   fp.MakeName,
		ModelSlug:  fp.ModelSlug,
		ModelName:  fp.ModelName,
		Year:       fp.Year,
		Variant:    fp.Variant,
		ActiveBox:  boxIdx,
		Query:      strings.TrimSpace(query),
		SelectedID: strings.TrimSpace(selectedID),
		Boxes:      fp.Boxes,
	}
	if len(fp.Boxes) == 0 {
		return ws
	}
	box := fp.Boxes[boxIdx]
	ws.CurrentBox = &box
	ws.BoxJSON = makeJSONLD(box)
	q := strings.ToLower(ws.Query)
	for i := range box.Rows {
		row := box.Rows[i]
		if ws.SelectedID != "" && row.FuseID == ws.SelectedID && ws.SelectedFuse == nil {
			rCopy := row
			ws.SelectedFuse = &rCopy
		}
		if q == "" || strings.Contains(strings.ToLower(row.FuseID+" "+row.Amp+" "+row.Type+" "+row.TypeLabel+" "+row.Format+" "+row.FormatLabel+" "+row.Category+" "+row.Description+" "+strings.Join(row.RelatedEntities, " ")), q) {
			ws.FilteredRows = append(ws.FilteredRows, row)
		}
	}
	return ws
}

func (s *Server) handleWarningLights(w http.ResponseWriter, r *http.Request) {
	makeSlug := r.PathValue("make")
	modelSlug := r.PathValue("model")
	lp, err := s.client.GetWarningLights(r.Context(), makeSlug, modelSlug, forceRefresh(r))
	if err != nil {
		s.renderUpstreamError(w, err)
		return
	}
	s.renderPage(w, http.StatusOK, PageData{
		Page:        "warning_lights",
		Title:       lp.Title,
		Description: fmt.Sprintf("Significado y nivel de riesgo de las %d luces testigo del tablero del %s %s.", len(lp.Lights), lp.MakeName, lp.ModelName),
		LightsPage:  lp,
		LightsFrag:  LightsFrag{Lights: lp.Lights},
		Chrome:      makeChrome(lp.MakeSlug, lp.MakeName, lp.ModelSlug, lp.ModelName, lp.Title, "luces", fmt.Sprintf("/%s/%s/info/luces-testigo?refresh=1", makeSlug, modelSlug), lp.FetchedAt),
		Breadcrumbs: []Breadcrumb{
			{Label: "Inicio", Path: "/"},
			{Label: lp.MakeName, Path: "/" + lp.MakeSlug + "/elegirmodelo"},
			{Label: lp.ModelName, Path: "/" + lp.MakeSlug + "/" + lp.ModelSlug},
			{Label: "Luces testigo"},
		},
	})
}

func (s *Server) handleGuides(w http.ResponseWriter, r *http.Request) {
	makeSlug := r.PathValue("make")
	modelSlug := r.PathValue("model")
	gp, err := s.client.GetGuides(r.Context(), makeSlug, modelSlug, forceRefresh(r))
	if err != nil {
		s.renderUpstreamError(w, err)
		return
	}
	s.renderPage(w, http.StatusOK, PageData{
		Page:        "guides",
		Title:       gp.Title,
		Description: fmt.Sprintf("%d guías prácticas de reparación y mantenimiento paso a paso para %s %s.", gp.TotalGuides, gp.MakeName, gp.ModelName),
		Guides:      gp,
		Chrome:      makeChrome(gp.MakeSlug, gp.MakeName, gp.ModelSlug, gp.ModelName, gp.Title, "guias", fmt.Sprintf("/%s/%s/guias?refresh=1", makeSlug, modelSlug), gp.FetchedAt),
		Breadcrumbs: []Breadcrumb{
			{Label: "Inicio", Path: "/"},
			{Label: gp.MakeName, Path: "/" + gp.MakeSlug + "/elegirmodelo"},
			{Label: gp.ModelName, Path: "/" + gp.MakeSlug + "/" + gp.ModelSlug},
			{Label: "Guías DIY"},
		},
	})
}

func (s *Server) handleGuideDetail(w http.ResponseWriter, r *http.Request) {
	makeSlug := r.PathValue("make")
	modelSlug := r.PathValue("model")
	slug := r.PathValue("slug")
	gd, err := s.client.GetGuideDetail(r.Context(), makeSlug, modelSlug, slug, forceRefresh(r))
	if err != nil {
		s.renderUpstreamError(w, err)
		return
	}
	s.renderPage(w, http.StatusOK, PageData{
		Page:        "guide_detail",
		Title:       gd.Title,
		Description: fmt.Sprintf("Guía paso a paso para %s %s: %s", gd.MakeName, gd.ModelName, gd.Title),
		Guide:       gd,
		Chrome:      makeChrome(gd.MakeSlug, gd.MakeName, gd.ModelSlug, gd.ModelName, gd.Title, "guias", fmt.Sprintf("/%s/%s/guias/%s?refresh=1", makeSlug, modelSlug, slug), gd.FetchedAt),
		Breadcrumbs: []Breadcrumb{
			{Label: "Inicio", Path: "/"},
			{Label: gd.MakeName, Path: "/" + gd.MakeSlug + "/elegirmodelo"},
			{Label: gd.ModelName, Path: "/" + gd.MakeSlug + "/" + gd.ModelSlug},
			{Label: "Guías", Path: "/" + gd.MakeSlug + "/" + gd.ModelSlug + "/guias"},
			{Label: gd.Title},
		},
	})
}

func (s *Server) handleManualsOwner(w http.ResponseWriter, r *http.Request) {
	s.renderManuals(w, r, "propietario")
}

func (s *Server) handleManualsTaller(w http.ResponseWriter, r *http.Request) {
	s.renderManuals(w, r, "taller")
}

func (s *Server) renderManuals(w http.ResponseWriter, r *http.Request, kind string) {
	makeSlug := r.PathValue("make")
	modelSlug := r.PathValue("model")
	mp, err := s.client.GetManuals(r.Context(), makeSlug, modelSlug, kind, forceRefresh(r))
	if err != nil {
		s.renderUpstreamError(w, err)
		return
	}
	refresh := fmt.Sprintf("/%s/%s/info/manuales?refresh=1", makeSlug, modelSlug)
	if kind == "taller" {
		refresh = fmt.Sprintf("/%s/%s/info/manuales/taller-reparacion?refresh=1", makeSlug, modelSlug)
	}
	s.renderPage(w, http.StatusOK, PageData{
		Page:        "manuals",
		Title:       mp.Title,
		Description: fmt.Sprintf("Descarga manuales del propietario y de taller en PDF para %s %s (%d ediciones).", mp.MakeName, mp.ModelName, len(mp.Items)),
		Manuals:     mp,
		Chrome:      makeChrome(mp.MakeSlug, mp.MakeName, mp.ModelSlug, mp.ModelName, mp.Title, "manuales", refresh, mp.FetchedAt),
		Breadcrumbs: []Breadcrumb{
			{Label: "Inicio", Path: "/"},
			{Label: mp.MakeName, Path: "/" + mp.MakeSlug + "/elegirmodelo"},
			{Label: mp.ModelName, Path: "/" + mp.MakeSlug + "/" + mp.ModelSlug},
			{Label: "Manuales"},
		},
	})
}

func (s *Server) handleManualDetail(w http.ResponseWriter, r *http.Request) {
	makeSlug := r.PathValue("make")
	modelSlug := r.PathValue("model")
	year := r.PathValue("year")
	md, err := s.client.GetManualDetail(r.Context(), makeSlug, modelSlug, year, forceRefresh(r))
	if err != nil {
		s.renderUpstreamError(w, err)
		return
	}
	s.renderPage(w, http.StatusOK, PageData{
		Page:        "manual_detail",
		Title:       md.Title,
		Description: fmt.Sprintf("Manual oficial PDF y vistas previas para %s %s %s.", md.MakeName, md.ModelName, md.Year),
		Manual:      md,
		Chrome:      makeChrome(md.MakeSlug, md.MakeName, md.ModelSlug, md.ModelName, md.Title, "manuales", fmt.Sprintf("/%s/%s/info/manuales/%s?refresh=1", makeSlug, modelSlug, year), md.FetchedAt),
		Breadcrumbs: []Breadcrumb{
			{Label: "Inicio", Path: "/"},
			{Label: md.MakeName, Path: "/" + md.MakeSlug + "/elegirmodelo"},
			{Label: md.ModelName, Path: "/" + md.MakeSlug + "/" + md.ModelSlug},
			{Label: "Manuales", Path: "/" + md.MakeSlug + "/" + md.ModelSlug + "/info/manuales"},
			{Label: md.Year},
		},
	})
}

func (s *Server) handleReviews(w http.ResponseWriter, r *http.Request) {
	makeSlug := r.PathValue("make")
	modelSlug := r.PathValue("model")
	rp, err := s.client.GetReviews(r.Context(), makeSlug, modelSlug, forceRefresh(r))
	if err != nil {
		s.renderUpstreamError(w, err)
		return
	}
	s.renderPage(w, http.StatusOK, PageData{
		Page:        "reviews",
		Title:       rp.Title,
		Description: fmt.Sprintf("Opiniones reales de dueños del %s %s (calificación promedio %.1f/5).", rp.MakeName, rp.ModelName, rp.AverageStar),
		Reviews:     rp,
		Chrome:      makeChrome(rp.MakeSlug, rp.MakeName, rp.ModelSlug, rp.ModelName, rp.Title, "opiniones", fmt.Sprintf("/%s/%s/opiniones?refresh=1", makeSlug, modelSlug), rp.FetchedAt),
		Breadcrumbs: []Breadcrumb{
			{Label: "Inicio", Path: "/"},
			{Label: rp.MakeName, Path: "/" + rp.MakeSlug + "/elegirmodelo"},
			{Label: rp.ModelName, Path: "/" + rp.MakeSlug + "/" + rp.ModelSlug},
			{Label: "Opiniones"},
		},
	})
}

func (s *Server) handleCompare(w http.ResponseWriter, r *http.Request) {
	m1, d1 := r.PathValue("make"), r.PathValue("model")
	m2, d2 := r.PathValue("make2"), r.PathValue("model2")
	cp, err := s.client.GetCompare(r.Context(), m1, d1, m2, d2, forceRefresh(r))
	if err != nil {
		s.renderUpstreamError(w, err)
		return
	}
	frag := filterCompare(cp, "", 10)
	s.renderPage(w, http.StatusOK, PageData{
		Page:        "compare",
		Title:       fmt.Sprintf("%s %s vs %s %s", cp.Make1Name, cp.Model1Name, cp.Make2Name, cp.Model2Name),
		Description: fmt.Sprintf("Comparativa de fallas por subsistema entre %s %s y %s %s (%d subsistemas analizados).", cp.Make1Name, cp.Model1Name, cp.Make2Name, cp.Model2Name, cp.TotalRows),
		Compare:     cp,
		CompareFrag: frag,
		Breadcrumbs: []Breadcrumb{
			{Label: "Inicio", Path: "/"},
			{Label: cp.Make1Name + " " + cp.Model1Name, Path: "/" + cp.Make1 + "/" + cp.Model1},
			{Label: "vs " + cp.Make2Name + " " + cp.Model2Name},
		},
	})
}

func filterCompare(cp *upstream.ComparePage, query string, maxPerGroup int) CompareFrag {
	q := strings.ToLower(strings.TrimSpace(query))
	if maxPerGroup <= 0 {
		maxPerGroup = 10
	}
	out := CompareFrag{
		Model1Name: cp.Model1Name,
		Model2Name: cp.Model2Name,
		Query:      strings.TrimSpace(query),
		TotalRows:  cp.TotalRows,
	}
	for _, g := range cp.Groups {
		var rows []upstream.CompareRow
		for _, r := range g.Rows {
			if q != "" && !strings.Contains(strings.ToLower(r.Label+" "+g.Name), q) {
				continue
			}
			rows = append(rows, r)
			if q == "" && len(rows) >= maxPerGroup {
				break
			}
		}
		if len(rows) > 0 {
			out.Groups = append(out.Groups, upstream.CompareGroup{Name: g.Name, Rows: rows})
			out.ShownRows += len(rows)
		}
	}
	return out
}

func (s *Server) handleSearchRedirect(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}
	res, err := s.client.SmartSearch(r.Context(), q)
	if err == nil && res != nil && res.Success && strings.HasPrefix(res.Redirect, "/") {
		http.Redirect(w, r, res.Redirect, http.StatusSeeOther)
		return
	}
	cat, err := s.client.GetCatalog(r.Context(), false)
	if err == nil {
		if matches := upstream.SearchCatalog(cat, q, "", "", 1); len(matches) > 0 {
			http.Redirect(w, r, "/"+matches[0].MakeSlug+"/"+matches[0].Slug, http.StatusSeeOther)
			return
		}
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (s *Server) handleFuseYearRedirect(w http.ResponseWriter, r *http.Request) {
	p := strings.TrimSpace(r.URL.Query().Get("path"))
	if strings.HasPrefix(p, "/") && !strings.HasPrefix(p, "//") {
		http.Redirect(w, r, p, http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// --- Datastar SSE Handlers (v1.2+ *ServerSentEventGenerator methods) ---

func (s *Server) handleSSEAutocomplete(w http.ResponseWriter, r *http.Request) {
	var sig struct {
		Q string `json:"q"`
	}
	_ = datastar.ReadSignals(r, &sig)
	q := strings.TrimSpace(sig.Q)

	sse := datastar.NewSSE(w, r, datastar.WithCompression())
	frag := AutocompleteFrag{Show: len(q) >= 2}
	if frag.Show {
		cat, err := s.client.GetCatalog(r.Context(), false)
		if err == nil {
			frag.Items = upstream.SearchCatalog(cat, q, "", "", 8)
		}
	}
	html, err := s.renderFragment("frag_autocomplete", frag)
	if err == nil {
		_ = sse.PatchElements(html)
	}
}

func (s *Server) handleSSESmartSearch(w http.ResponseWriter, r *http.Request) {
	var sig struct {
		Q string `json:"q"`
	}
	_ = datastar.ReadSignals(r, &sig)
	q := strings.TrimSpace(sig.Q)

	sse := datastar.NewSSE(w, r, datastar.WithCompression())
	if q == "" {
		_ = sse.PatchElements(`<div id="smart-search-status" class="meta-pill" role="alert">Escribe una marca, modelo o problema para buscar.</div>`)
		return
	}
	res, err := s.client.SmartSearch(r.Context(), q)
	if err == nil && res != nil && res.Success && strings.HasPrefix(res.Redirect, "/") {
		_ = sse.Redirect(res.Redirect)
		return
	}
	// Fallback to catalog autocomplete match
	cat, err := s.client.GetCatalog(r.Context(), false)
	if err == nil {
		if matches := upstream.SearchCatalog(cat, q, "", "", 6); len(matches) > 0 {
			if len(matches) == 1 {
				_ = sse.Redirect("/" + matches[0].MakeSlug + "/" + matches[0].Slug)
				return
			}
			html, _ := s.renderFragment("frag_autocomplete", AutocompleteFrag{Show: true, Items: matches})
			_ = sse.PatchElements(html)
			_ = sse.PatchElements(`<div id="smart-search-status" class="meta-pill">Selecciona uno de los modelos coincidentes abajo.</div>`)
			return
		}
	}
	_ = sse.PatchElements(`<div id="smart-search-status" class="meta-pill" role="alert">No pudimos resolver esa consulta automáticamente. Intenta incluir marca y modelo (ej. "Nissan Versa fusibles").</div>`)
}

func (s *Server) handleSSECatalog(w http.ResponseWriter, r *http.Request) {
	var sig struct {
		CQ    string `json:"cq"`
		CPT   string `json:"cpt"`
		CMake string `json:"cmake"`
	}
	_ = datastar.ReadSignals(r, &sig)

	sse := datastar.NewSSE(w, r, datastar.WithCompression())
	cat, err := s.client.GetCatalog(r.Context(), false)
	if err != nil {
		_ = sse.PatchElements(`<div id="catalog-grid" class="alert" role="alert">No se pudo consultar el catálogo en tiempo real.</div>`)
		return
	}
	limit := 36
	if sig.CMake != "" {
		limit = 200
	}
	models := upstream.SearchCatalog(cat, sig.CQ, sig.CMake, sig.CPT, limit)
	html, err := s.renderFragment("frag_catalog_grid", CatalogGridFrag{
		Query:      strings.TrimSpace(sig.CQ),
		Powertrain: sig.CPT,
		Models:     models,
	})
	if err == nil {
		_ = sse.PatchElements(html)
	}
}

func (s *Server) handleSSEDefectModal(w http.ResponseWriter, r *http.Request) {
	p := strings.TrimSpace(r.URL.Query().Get("path"))
	sse := datastar.NewSSE(w, r, datastar.WithCompression())

	// Expected /{make}/{model}/defectos/{id}/{slug}
	parts := strings.Split(strings.Trim(p, "/"), "/")
	if len(parts) < 5 || parts[2] != "defectos" {
		_ = sse.PatchElements(`<div id="detail-dialog-content" class="dialog-inner"><div class="dialog-body"><p>Ruta de reporte inválida.</p></div></div>`)
		_ = sse.ExecuteScript(`document.getElementById('detail-dialog')?.showModal()`)
		return
	}
	detail, err := s.client.GetDefectDetail(r.Context(), parts[0], parts[1], parts[3], parts[4], false)
	if err != nil {
		_ = sse.PatchElements(`<div id="detail-dialog-content" class="dialog-inner"><div class="dialog-head"><h2 id="dialog-title">Error</h2><button type="button" class="btn" onclick="document.getElementById('detail-dialog')?.close()">Cerrar</button></div><div class="dialog-body"><p>No se pudo cargar el reporte en vivo.</p></div></div>`)
		_ = sse.ExecuteScript(`document.getElementById('detail-dialog')?.showModal()`)
		return
	}
	html, err := s.renderFragment("frag_defect_modal", detail)
	if err == nil {
		_ = sse.PatchElements(html)
		_ = sse.ExecuteScript(`document.getElementById('detail-dialog')?.showModal()`)
	}
}

func (s *Server) handleSSEFuseFilter(w http.ResponseWriter, r *http.Request) {
	var sig struct {
		FQ string `json:"fq"`
	}
	_ = datastar.ReadSignals(r, &sig)
	q := strings.TrimSpace(sig.FQ)
	if q == "" {
		q = strings.TrimSpace(r.URL.Query().Get("q"))
	}
	makeSlug := r.URL.Query().Get("make")
	modelSlug := r.URL.Query().Get("model")
	year := r.URL.Query().Get("year")
	variant := r.URL.Query().Get("variant")
	boxIdx, _ := strconv.Atoi(r.URL.Query().Get("box"))
	selected := r.URL.Query().Get("selected")

	sse := datastar.NewSSE(w, r, datastar.WithCompression())
	fp, err := s.client.GetFuseboxPage(r.Context(), makeSlug, modelSlug, year, variant, false)
	if err != nil {
		_ = sse.PatchElements(`<div id="fusebox-workspace" class="alert" role="alert">Error al cargar los diagramas de fusibles.</div>`)
		return
	}
	ws := buildFuseWorkspace(fp, boxIdx, q, selected)
	html, err := s.renderFragment("frag_fusebox_workspace", ws)
	if err == nil {
		_ = sse.PatchElements(html)
	}
}

func (s *Server) handleSSELightsFilter(w http.ResponseWriter, r *http.Request) {
	var sig struct {
		LQ    string `json:"lq"`
		LRisk int    `json:"lrisk"`
	}
	_ = datastar.ReadSignals(r, &sig)
	makeSlug := r.URL.Query().Get("make")
	modelSlug := r.URL.Query().Get("model")

	sse := datastar.NewSSE(w, r, datastar.WithCompression())
	lp, err := s.client.GetWarningLights(r.Context(), makeSlug, modelSlug, false)
	if err != nil {
		_ = sse.PatchElements(`<div id="lights-list" class="alert" role="alert">Error al cargar luces testigo.</div>`)
		return
	}
	q := strings.ToLower(strings.TrimSpace(sig.LQ))
	var filtered []upstream.WarningLight
	for _, l := range lp.Lights {
		if sig.LRisk > 0 && l.RiskLevel != sig.LRisk {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(l.Name+" "+l.Description+" "+l.RiskLabel), q) {
			continue
		}
		filtered = append(filtered, l)
	}
	html, err := s.renderFragment("frag_lights_list", LightsFrag{Query: strings.TrimSpace(sig.LQ), Lights: filtered})
	if err == nil {
		_ = sse.PatchElements(html)
	}
}

func (s *Server) handleSSECompareFilter(w http.ResponseWriter, r *http.Request) {
	var sig struct {
		CmpQ     string `json:"cmpq"`
		CmpLimit int    `json:"cmplimit"`
	}
	_ = datastar.ReadSignals(r, &sig)
	m1, d1 := r.URL.Query().Get("m1"), r.URL.Query().Get("d1")
	m2, d2 := r.URL.Query().Get("m2"), r.URL.Query().Get("d2")

	sse := datastar.NewSSE(w, r, datastar.WithCompression())
	cp, err := s.client.GetCompare(r.Context(), m1, d1, m2, d2, false)
	if err != nil {
		_ = sse.PatchElements(`<div id="compare-groups" class="alert" role="alert">Error al cargar la comparativa.</div>`)
		return
	}
	frag := filterCompare(cp, sig.CmpQ, sig.CmpLimit)
	html, err := s.renderFragment("frag_compare_groups", frag)
	if err == nil {
		_ = sse.PatchElements(html)
	}
}
