package upstream

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"
)

const logosBaseURL = "https://static.opinautos.com/images/logos-transparent/"

var (
	reAutocompleteURL = regexp.MustCompile(`"dataUrl"\s*:\s*"(/utils/search-autocomplete/[^"]+)"`)
	reFuseboxesJSON   = regexp.MustCompile(`(?s)window\.fuseboxesData\s*=\s*(\[.*?\]);\s*\n`)
	reBackgroundURL   = regexp.MustCompile(`url\(([^)]+)\)`)
	reWidthPercent    = regexp.MustCompile(`width\s*:\s*(\d+)%`)
	reBGColor         = regexp.MustCompile(`background-color\s*:\s*([^;"]+)`)
	reDefectIDSlug    = regexp.MustCompile(`^/[^/]+/[^/]+/defectos/(\d+)/([^/?#]+)`)
	reDefectTag       = regexp.MustCompile(`^/[^/]+/[^/]+/defectos/([^/?#]+)$`)
	rePDFURL          = regexp.MustCompile(`https?://[^\s"'<>]+\.pdf(?:\?[^\s"'<>]*)?`)
	reMultiSpace      = regexp.MustCompile(`\s+`)
	reDigits          = regexp.MustCompile(`\d+`)
)

// DiscoverAutocompletePath extracts the versioned autocomplete JSON URL from homepage HTML.
func DiscoverAutocompletePath(homeHTML []byte) string {
	if m := reAutocompleteURL.FindSubmatch(homeHTML); len(m) == 2 {
		return string(m[1])
	}
	return "/utils/search-autocomplete/30130f62d3"
}

type rawAutocomplete struct {
	Version  string `json:"version"`
	Entities struct {
		Models struct {
			Powertrains []string `json:"powertrains"`
			Makes       []struct {
				N string          `json:"n"`
				S string          `json:"s"`
				M [][]interface{} `json:"m"`
			} `json:"makes"`
		} `json:"models"`
	} `json:"entities"`
}

// ParseCatalog parses /utils/search-autocomplete/<ver> JSON into our clean Catalog domain type.
func ParseCatalog(data []byte, fetchedAt time.Time) (*Catalog, error) {
	var raw rawAutocomplete
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("parse autocomplete json: %w", err)
	}
	pts := raw.Entities.Models.Powertrains
	cat := &Catalog{
		Version:     raw.Version,
		Powertrains: pts,
		Makes:       make([]Make, 0, len(raw.Entities.Models.Makes)),
		FetchedAt:   fetchedAt,
	}
	for _, rm := range raw.Entities.Models.Makes {
		logo := logosBaseURL + rm.S + ".png"
		mk := Make{
			Name:    rm.N,
			Slug:    rm.S,
			LogoURL: logo,
			Models:  make([]ModelRef, 0, len(rm.M)),
		}
		for _, item := range rm.M {
			if len(item) < 2 {
				continue
			}
			mName, _ := item[0].(string)
			mSlug, _ := item[1].(string)
			pt := "ICE"
			if len(item) >= 3 {
				if idxFloat, ok := item[2].(float64); ok {
					idx := int(idxFloat)
					if idx >= 0 && idx < len(pts) {
						pt = pts[idx]
					}
				}
			}
			mk.Models = append(mk.Models, ModelRef{
				Name:       mName,
				Slug:       mSlug,
				MakeName:   rm.N,
				MakeSlug:   rm.S,
				Powertrain: pt,
				LogoURL:    logo,
			})
			cat.TotalModels++
		}
		cat.Makes = append(cat.Makes, mk)
	}
	return cat, nil
}

// ParseModelHub extracts overview cards, recent defects, and popular comparisons from /{make}/{model}.
func ParseModelHub(body []byte, makeSlug, makeName, modelSlug, modelName string, fetchedAt time.Time) (*ModelHub, error) {
	doc, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	hub := &ModelHub{
		MakeSlug:  makeSlug,
		MakeName:  makeName,
		ModelSlug: modelSlug,
		ModelName: modelName,
		LogoURL:   logosBaseURL + makeSlug + ".png",
		FetchedAt: fetchedAt,
	}

	prefix := "/" + makeSlug + "/" + modelSlug
	hub.Sections = []HubSection{
		{Key: "defectos", Title: "Problemas y fallas", Description: "Reportes reales de dueños, síntomas y soluciones verificadas", Path: prefix + "/defectos", Icon: "wrench"},
		{Key: "fusibles", Title: "Diagramas de fusibles y relés", Description: "Mapa interactivo de cajas de fusibles, amperajes y circuitos por año", Path: prefix + "/info/fusibles", Icon: "bolt"},
		{Key: "luces-testigo", Title: "Luces testigo del tablero", Description: "Significado, nivel de riesgo y acción recomendada para cada indicador", Path: prefix + "/info/luces-testigo", Icon: "alert"},
		{Key: "guias", Title: "Guías de reparación", Description: "Tutoriales paso a paso para diagnóstico y mantenimiento DIY", Path: prefix + "/guias", Icon: "book"},
		{Key: "manuales", Title: "Manuales del propietario y taller", Description: "Descarga manuales oficiales en PDF y vistas previas por año", Path: prefix + "/info/manuales", Icon: "file"},
		{Key: "opiniones", Title: "Opiniones de dueños", Description: "Calificaciones, lo mejor y lo peor según propietarios reales", Path: prefix + "/opiniones", Icon: "star"},
	}

	// Recent defects embedded on model hub
	for _, n := range findAllByClass(doc, "Report") {
		if d := parseReportNode(n); d.Title != "" {
			hub.RecentDefects = append(hub.RecentDefects, d)
		}
	}

	// Popular comparisons linked from model hub
	compPrefix := prefix + "/comparar/"
	seenComp := map[string]bool{}
	walk(doc, func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "a" {
			href := getAttr(n, "href")
			if strings.HasPrefix(href, compPrefix) && !seenComp[href] {
				rest := strings.TrimPrefix(href, compPrefix)
				parts := strings.Split(strings.Trim(rest, "/"), "/")
				if len(parts) == 2 {
					seenComp[href] = true
					label := cleanText(nodeText(n))
					if label == "" {
						label = titleSlug(parts[0]) + " " + titleSlug(parts[1])
					}
					hub.PopularComparisons = append(hub.PopularComparisons, ComparisonLink{
						Label:     label,
						MakeSlug:  parts[0],
						ModelSlug: parts[1],
						Path:      href,
					})
				}
			}
		}
	})

	return hub, nil
}

// ParseDefects parses /{make}/{model}/defectos[/{tag}].
func ParseDefects(body []byte, makeSlug, makeName, modelSlug, modelName, tag string, page int, fetchedAt time.Time) (*DefectList, error) {
	doc, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	if page < 1 {
		page = 1
	}
	list := &DefectList{
		MakeSlug:  makeSlug,
		MakeName:  makeName,
		ModelSlug: modelSlug,
		ModelName: modelName,
		Tag:       tag,
		Page:      page,
		Title:     fmt.Sprintf("Problemas y fallas del %s %s", makeName, modelName),
		FetchedAt: fetchedAt,
	}
	if h1 := findFirstTag(doc, "h1"); h1 != nil {
		if t := cleanText(nodeText(h1)); t != "" {
			list.Title = t
		}
	}

	tagSeen := map[string]bool{}
	for _, r := range findAllByClass(doc, "Report") {
		d := parseReportNode(r)
		if d.Title != "" {
			list.Items = append(list.Items, d)
			for _, tg := range d.Tags {
				if !tagSeen[tg.Slug] {
					tagSeen[tg.Slug] = true
					list.PopularTags = append(list.PopularTags, tg)
				}
			}
		}
	}

	// Detect pagination next link (?pag=N or pag=page+1)
	nextNeedle := fmt.Sprintf("pag=%d", page+1)
	walk(doc, func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "a" {
			href := getAttr(n, "href")
			if strings.Contains(href, nextNeedle) {
				list.HasNext = true
				list.NextPage = page + 1
			}
		}
	})

	return list, nil
}

func parseReportNode(n *html.Node) DefectSummary {
	var d DefectSummary
	if h := findFirstByClass(n, "TitleListing"); h != nil {
		if a := findFirstTag(h, "a"); a != nil {
			d.Title = cleanText(nodeText(a))
			d.Path = getAttr(a, "href")
			if m := reDefectIDSlug.FindStringSubmatch(d.Path); len(m) == 3 {
				d.ID = m[1]
				d.Slug = m[2]
			}
		} else {
			d.Title = cleanText(nodeText(h))
		}
	}
	if h := findFirstByClass(n, "TitleReport"); h != nil && d.Title == "" {
		d.Title = cleanText(nodeText(h))
	}
	if meta := findFirstByClass(n, "color-text-gray"); meta != nil {
		txt := cleanText(nodeText(meta))
		if len(txt) < 120 && !strings.Contains(txt, "hace ") {
			d.VehicleInfo = txt
		}
	}
	if body := findFirstByClass(n, "js-report-body"); body != nil {
		d.Excerpt = cleanText(nodeText(body))
	}
	if tags := findFirstByClass(n, "TagList"); tags != nil {
		for _, a := range findAllByClass(tags, "TagLink") {
			href := getAttr(a, "href")
			slug := ""
			if m := reDefectTag.FindStringSubmatch(href); len(m) == 2 {
				slug = m[1]
			}
			d.Tags = append(d.Tags, TagRef{
				Name: cleanText(nodeText(a)),
				Slug: slug,
				Path: href,
			})
		}
	}
	if auth := findFirstByClass(n, "AuthorShort"); auth != nil {
		if a := findFirstTag(auth, "a"); a != nil {
			d.Author = cleanText(nodeText(a))
		}
		if f := findFirstByClass(auth, "fecha"); f != nil {
			d.DateISO = getAttr(f, "title")
			d.DateRelative = cleanText(nodeText(f))
		}
		fullAuth := cleanText(nodeText(auth))
		if idx := strings.Index(fullAuth, " de "); idx != -1 {
			rest := fullAuth[idx+4:]
			if d.DateRelative != "" {
				rest = strings.Replace(rest, d.DateRelative, "", 1)
			}
			// strip trailing initials
			fields := strings.Fields(rest)
			if len(fields) > 0 && len(fields[len(fields)-1]) == 2 && strings.ToUpper(fields[len(fields)-1]) == fields[len(fields)-1] {
				fields = fields[:len(fields)-1]
			}
			d.AuthorCountry = strings.TrimSpace(strings.Join(fields, " "))
		}
	}
	if same := findFirstByClass(n, "same-problem-users"); same != nil {
		d.SameProblemCount = extractFirstInt(nodeText(same))
	}
	if cm := findFirstByClass(n, "CommentCountBtn"); cm != nil {
		d.CommentCount = extractFirstInt(nodeText(cm))
	}
	if findFirstByClass(n, "color-text-solved") != nil || strings.Contains(strings.ToLower(cleanText(nodeText(n))), "solucionado") {
		d.IsSolved = true
	}
	return d
}

// ParseDefectDetail parses /{make}/{model}/defectos/{id}/{slug}.
func ParseDefectDetail(body []byte, makeSlug, makeName, modelSlug, modelName, id, slug string, fetchedAt time.Time) (*DefectDetail, error) {
	doc, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	detail := &DefectDetail{
		MakeSlug:  makeSlug,
		MakeName:  makeName,
		ModelSlug: modelSlug,
		ModelName: modelName,
		FetchedAt: fetchedAt,
	}

	// Main report block
	summary := parseReportNode(doc)
	summary.ID = id
	summary.Slug = slug
	summary.Path = fmt.Sprintf("/%s/%s/defectos/%s/%s", makeSlug, modelSlug, id, slug)
	detail.Summary = summary

	if rb := findFirstByClass(doc, "js-report-body"); rb != nil {
		for _, line := range strings.Split(extractTextWithBreaks(rb), "\n") {
			if t := cleanText(line); t != "" {
				detail.BodyParagraphs = append(detail.BodyParagraphs, t)
			}
		}
	}

	// Comments
	for _, cn := range findAllByClass(doc, "CommentCard") {
		cls := getAttr(cn, "class")
		c := DefectComment{
			ID:         getAttr(cn, "data-comment-id"),
			IsSolution: strings.Contains(cls, "labelSolution") || strings.Contains(cls, "Solved"),
		}
		if a := findFirstByClass(cn, "AuthorShort"); a != nil {
			for _, link := range findAllTag(a, "a") {
				t := cleanText(nodeText(link))
				if len(t) > 2 && !strings.HasPrefix(getAttr(link, "class"), "avt") {
					c.Author = t
					break
				}
			}
			if c.Author == "" {
				if av := findFirstByClass(a, "avatar-small"); av != nil {
					c.Author = getAttr(av, "title")
				}
			}
			if f := findFirstByClass(a, "fecha"); f != nil {
				c.DateRelative = cleanText(nodeText(f))
			}
		}
		if v := findFirstByClass(cn, "js-comment-votes"); v != nil {
			c.Votes = extractFirstInt(nodeText(v))
		}
		// Comment text is inside .Text inside .CommentCard__body
		if bodyEl := findFirstByClass(cn, "CommentCard__body"); bodyEl != nil {
			if txtEl := findFirstByClass(bodyEl, "Text"); txtEl != nil {
				c.Body = cleanText(nodeText(txtEl))
			}
		}
		if c.Body != "" {
			if c.Author == "" {
				c.Author = "Miembro de la comunidad"
			}
			detail.Comments = append(detail.Comments, c)
		}
	}
	return detail, nil
}

// ParseFuseboxIndex parses /{make}/{model}/info/fusibles.
func ParseFuseboxIndex(body []byte, makeSlug, makeName, modelSlug, modelName string, fetchedAt time.Time) (*FuseboxIndex, error) {
	doc, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	idx := &FuseboxIndex{
		MakeSlug:  makeSlug,
		MakeName:  makeName,
		ModelSlug: modelSlug,
		ModelName: modelName,
		Title:     fmt.Sprintf("Diagramas de fusibles y relés %s %s", makeName, modelName),
		FetchedAt: fetchedAt,
	}
	if h1 := findFirstTag(doc, "h1"); h1 != nil {
		if t := cleanText(nodeText(h1)); t != "" {
			idx.Title = t
		}
	}
	idx.Years = extractFuseboxYears(doc, makeSlug, modelSlug)
	return idx, nil
}

func extractFuseboxYears(doc *html.Node, makeSlug, modelSlug string) []FuseboxYearLink {
	prefix := fmt.Sprintf("/%s/%s/info/fusibles/", makeSlug, modelSlug)
	seen := map[string]bool{}
	var years []FuseboxYearLink
	walk(doc, func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "a" {
			href := getAttr(n, "href")
			if !strings.HasPrefix(href, prefix) || strings.Contains(href, "#") || seen[href] {
				return
			}
			rest := strings.TrimPrefix(href, prefix)
			parts := strings.Split(strings.Trim(rest, "/"), "/")
			if len(parts) == 0 || len(parts[0]) != 4 {
				return
			}
			if _, err := strconv.Atoi(parts[0]); err != nil {
				return
			}
			// Skip problem sub-articles like /2026/fusible-radio-stereo
			if len(parts) > 1 && strings.HasPrefix(parts[1], "fusible-") {
				return
			}
			seen[href] = true
			variant := ""
			if len(parts) > 1 {
				variant = strings.Join(parts[1:], "/")
			}
			label := cleanText(nodeText(n))
			if label == "" {
				label = parts[0]
				if variant != "" {
					label += " (" + strings.ReplaceAll(variant, "_", " ") + ")"
				}
			}
			years = append(years, FuseboxYearLink{
				Label:   label,
				Year:    parts[0],
				Variant: variant,
				Path:    href,
			})
		}
	})
	return years
}

type rawFusebox struct {
	BoxName            string       `json:"boxName"`
	BoxDescription     *string      `json:"boxDescription"`
	BoxThumbnail       string       `json:"boxThumbnail"`
	BoxAspectRatio     float64      `json:"boxAspectRatio"`
	BoxScaleMultiplier any          `json:"boxScaleMultiplier"`
	Fuses              []rawFuseEl  `json:"fuses"`
	FilteredFuses      []rawFuseRef `json:"filteredFuses"`
}

type rawFuseRef struct {
	ID string `json:"id"`
}

type rawFuseEl struct {
	ID                 string            `json:"id"`
	Description        string            `json:"description"`
	RelatedEntities    []string          `json:"relatedEntities"`
	IndividualPages    []FuseProblemLink `json:"individualFusePages"`
	Vertical           bool              `json:"vertical"`
	NPC                bool              `json:"npc"`
	OnlyBlockSelection bool              `json:"onlyBlockSelection"`
	IgnoreAndCrop      bool              `json:"ignoreAndCrop"`
	SVGPaths           []string          `json:"svgPaths"`
	SVGViewBoxH        float64           `json:"svgViewBoxH"`
	Color              string            `json:"color"`
	Kind               struct {
		Type      string `json:"type"`
		Format    string `json:"format"`
		Amp       any    `json:"amp"`
		NotUsed   *bool  `json:"notUsed"`
		Variation string `json:"variation"`
	} `json:"kind"`
	Layout struct {
		Top            float64 `json:"top"`
		Left           float64 `json:"left"`
		Width          float64 `json:"width"`
		Height         float64 `json:"height"`
		Rotation       float64 `json:"rotation"`
		FlipHorizontal bool    `json:"flipHorizontal"`
		HideText       bool    `json:"hideText"`
	} `json:"layout"`
}

var (
	reInlineFilteredBox = regexp.MustCompile(`\}\)\((\{"boxName":.*?)\)\s*;?\s*\n`)
	reEntityWrapper     = regexp.MustCompile(`^[A-Z_]+\((?:protects|of)=([^,)]+).*?\)$`)
	reEntityParen       = regexp.MustCompile(`\([^)]*\)`)
)

var bladeAmpColors = map[string]string{
	"1": "#373737", "2": "#7C9086", "3": "#724998", "4": "#C98F93",
	"5": "#D88C4E", "7.5": "#622f08", "10": "#b70000", "15": "#0124bf",
	"20": "#C7AF32", "25": "#BCA58F", "30": "#1b925d", "35": "#64ad97",
	"40": "#DA560B", "50": "#900000", "60": "#388db5", "70": "#784a1d",
	"80": "#cbd4b4",
}

var cartridgeAmpColors = map[string]string{
	"15": "#ADAEA8", "20": "#0B80EC", "25": "#EBE8CC", "30": "#F8B7C7",
	"40": "#0EB159", "45": "#D21621", "50": "#C5240E", "60": "#F5D150",
	"70": "#5A3F1F", "80": "#1D1A18", "100": "#1A3C7F", "120": "#D0C5B9",
	"140": "#5B123E",
}

var torpedoAmpColors = map[string]string{
	"5": "#DFCB17", "8": "#FBFBFB", "10": "#DF8117", "16": "#CC383D",
	"20": "#CECFA9", "25": "#407BB6", "30": "#359860",
}

var fuseTypeLabelsES = map[string]string{
	"fuse":             "Fusible",
	"relay":            "Relé",
	"fusepuller":       "Extractor de fusible",
	"diode":            "Diodo",
	"circuitbreaker":   "Disyuntor",
	"connector":        "Conector",
	"fuse-shunt":       "Fusible Shunt",
	"fuse-strip-hsb":   "Fusible lámina",
	"fuse-block":       "Bloque multifusible",
	"fuse-mpf":         "Fusible MPF",
	"fuse-mpf2":        "Fusible MPF2",
	"battery-terminal": "Terminal de batería",
	"fuse-other":       "Fusible",
	"flasher":          "Destellador",
	"other":            "Fusible de potencia",
}

var fuseFormatLabelsES = map[string]string{
	"mini":               "MINI",
	"micro":              "MICRO2",
	"micro2":             "MICRO2",
	"micro3":             "MICRO3",
	"ato":                "ATO",
	"atc":                "ATC",
	"maxi":               "MAXI",
	"cartridge-j":        "JCase",
	"cartridge-m":        "MCase",
	"cartridge-j-pal-283": "PAL 283",
	"cartridge-j-pal-295": "PAL 295",
	"cartridge-flm":      "FLM",
	"cartridge-flf":      "FLF",
	"midi-ami":           "MIDI / AMI",
	"high-current-mega":  "MEGA",
	"torpedo-gbc-6ac":    "Torpedo",
	"glass-cartridge":    "Vidrio",
	"full":               "Completo",
	"half":               "Medio",
	"ultra":              "Micro relé",
	"obd1":               "OBD1",
	"obd2":               "OBD2",
}

func formatAmpValue(raw any) string {
	switch v := raw.(type) {
	case float64:
		if v == 0 {
			return ""
		}
		if v == math.Trunc(v) {
			return strconv.FormatInt(int64(v), 10)
		}
		return strconv.FormatFloat(v, 'f', -1, 64)
	case string:
		s := strings.TrimSpace(strings.TrimSuffix(strings.ToUpper(v), "A"))
		return s
	default:
		return ""
	}
}

func lookupISOAmpColor(format, ampVal string) string {
	if ampVal == "" {
		return ""
	}
	f := strings.ToLower(format)
	switch {
	case strings.HasPrefix(f, "cartridge-"):
		if c, ok := cartridgeAmpColors[ampVal]; ok {
			return c
		}
	case f == "torpedo-gbc-6ac":
		if c, ok := torpedoAmpColors[ampVal]; ok {
			return c
		}
	}
	if c, ok := bladeAmpColors[ampVal]; ok {
		return c
	}
	if c, ok := cartridgeAmpColors[ampVal]; ok {
		return c
	}
	return "#334155"
}

func srgbLinear(c uint64) float64 {
	v := float64(c) / 255.0
	if v <= 0.03928 {
		return v / 12.92
	}
	return math.Pow((v+0.055)/1.055, 2.4)
}

func contrastingTextColor(hex string) string {
	h := strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(h) != 6 {
		return "#ffffff"
	}
	r, err1 := strconv.ParseUint(h[0:2], 16, 8)
	g, err2 := strconv.ParseUint(h[2:4], 16, 8)
	b, err3 := strconv.ParseUint(h[4:6], 16, 8)
	if err1 != nil || err2 != nil || err3 != nil {
		return "#ffffff"
	}
	// Exact WCAG 2.1 relative luminance: choose whichever of #ffffff vs #0f172a maximizes contrast
	lum := 0.2126*srgbLinear(r) + 0.7152*srgbLinear(g) + 0.0722*srgbLinear(b)
	contrastWhite := 1.05 / (lum + 0.05)
	contrastDark := (lum + 0.05) / 0.056 // #0f172a has L ~= 0.006
	if contrastDark > contrastWhite {
		return "#0f172a"
	}
	return "#ffffff"
}

func humanizeEntity(e string) string {
	s := strings.TrimSpace(e)
	if m := reEntityWrapper.FindStringSubmatch(s); len(m) == 2 {
		s = m[1]
	}
	s = reEntityParen.ReplaceAllString(s, "")
	s = strings.ReplaceAll(s, "_", " ")
	s = strings.ToLower(cleanText(s))
	return capitalizeFirst(s)
}

func computeFuseViewBox(hotspots []FuseHotspot) FuseViewBox {
	minX, minY := 100.0, 100.0
	maxX, maxY := 0.0, 0.0
	found := false

	rotPt := func(cx, cy, x, y, deg float64) (float64, float64) {
		rad := deg * math.Pi / 180.0
		cos, sin := math.Cos(rad), math.Sin(rad)
		dx, dy := x-cx, y-cy
		return cx + dx*cos - dy*sin, cy + dx*sin + dy*cos
	}

	for _, h := range hotspots {
		if h.Width <= 0 || h.Height <= 0 {
			continue
		}
		found = true
		x1, y1, x2, y2 := h.Left, h.Top, h.Left+h.Width, h.Top+h.Height
		if h.Rotation != 0 {
			cx, cy := h.Left+h.Width/2, h.Top+h.Height/2
			pts := [4][2]float64{
				{x1, y1}, {x2, y1}, {x1, y2}, {x2, y2},
			}
			x1, y1, x2, y2 = 1e9, 1e9, -1e9, -1e9
			for _, pt := range pts {
				rx, ry := rotPt(cx, cy, pt[0], pt[1], h.Rotation)
				if rx < x1 {
					x1 = rx
				}
				if ry < y1 {
					y1 = ry
				}
				if rx > x2 {
					x2 = rx
				}
				if ry > y2 {
					y2 = ry
				}
			}
		}
		if x1 < minX {
			minX = x1
		}
		if y1 < minY {
			minY = y1
		}
		if x2 > maxX {
			maxX = x2
		}
		if y2 > maxY {
			maxY = y2
		}
	}

	if !found || maxX <= minX || maxY <= minY {
		return FuseViewBox{Top: 0, Left: 0, Width: 100, Height: 100, AspectRatio: 1}
	}
	w := maxX - minX
	h := maxY - minY
	pad := math.Max(0.03*w, 0.03*h)
	vbW := w + 2*pad
	vbH := h + 2*pad
	return FuseViewBox{
		Top:         minY - pad,
		Left:        minX - pad,
		Width:       vbW,
		Height:      vbH,
		AspectRatio: vbW / vbH,
	}
}

// ParseFuseboxPage parses /{make}/{model}/info/fusibles/{year}[/{variant}] (and individual fuse pages)
// combining window.fuseboxesData / filteredFuses JSON with the circuit specification tables in the DOM.
func ParseFuseboxPage(body []byte, makeSlug, makeName, modelSlug, modelName, year, variant string, fetchedAt time.Time) (*FuseboxPage, error) {
	doc, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	page := &FuseboxPage{
		MakeSlug:  makeSlug,
		MakeName:  makeName,
		ModelSlug: modelSlug,
		ModelName: modelName,
		Year:      year,
		Variant:   variant,
		Title:     fmt.Sprintf("Diagrama de fusibles %s %s %s", makeName, modelName, year),
		Years:     extractFuseboxYears(doc, makeSlug, modelSlug),
		FetchedAt: fetchedAt,
	}
	if h1 := findFirstTag(doc, "h1"); h1 != nil {
		if t := cleanText(nodeText(h1)); t != "" {
			page.Title = t
		}
	} else if t := findFirstTag(doc, "title"); t != nil {
		if tt := strings.TrimSuffix(cleanText(nodeText(t)), " - Opinautos"); tt != "" {
			page.Title = tt
		}
	}

	// 1. Parse window.fuseboxesData JSON, or fall back to individual-fuse inline JSON boxes
	var rawBoxes []rawFusebox
	if m := reFuseboxesJSON.FindSubmatch(body); len(m) == 2 {
		_ = json.Unmarshal(m[1], &rawBoxes)
	}
	if len(rawBoxes) == 0 {
		for _, m := range reInlineFilteredBox.FindAllSubmatch(body, -1) {
			var rb rawFusebox
			if json.Unmarshal(m[1], &rb) == nil && (rb.BoxName != "" || len(rb.Fuses) > 0) {
				rawBoxes = append(rawBoxes, rb)
			}
		}
	}

	// 2. Parse HTML .fusebox-section tables
	sections := findAllByClass(doc, "fusebox-section")
	boxCount := len(rawBoxes)
	if len(sections) > boxCount {
		boxCount = len(sections)
	}

	for i := 0; i < boxCount; i++ {
		box := Fusebox{Index: i, AspectRatio: 1.333}
		if i < len(rawBoxes) {
			rb := rawBoxes[i]
			box.Name = rb.BoxName
			if rb.BoxDescription != nil {
				box.Description = cleanText(*rb.BoxDescription)
			}
			box.ThumbnailURL = rb.BoxThumbnail
			if rb.BoxAspectRatio > 0 {
				box.AspectRatio = rb.BoxAspectRatio
			}
			switch sv := rb.BoxScaleMultiplier.(type) {
			case float64:
				box.ScaleMultiplier = sv
			case string:
				box.ScaleMultiplier, _ = strconv.ParseFloat(sv, 64)
			}
			for _, ff := range rb.FilteredFuses {
				if ff.ID != "" {
					box.HighlightedIDs = append(box.HighlightedIDs, ff.ID)
				}
			}

			// Count multi-option occurrences per ID (matching bundle-fusebox.js groupBy)
			idCounts := map[string]int{}
			for _, f := range rb.Fuses {
				if f.Kind.Type != "svg" && f.ID != "" {
					idCounts[f.ID]++
				}
			}
			idSeen := map[string]int{}

			for idx, f := range rb.Fuses {
				ampVal := formatAmpValue(f.Kind.Amp)
				ampStr := ""
				if ampVal != "" {
					ampStr = ampVal + "A"
				}
				notUsed := false
				if f.Kind.NotUsed != nil {
					notUsed = *f.Kind.NotUsed
				} else if f.Kind.Type == "fuse" && ampVal == "" && strings.Contains(strings.ToLower(f.Description), "no usad") {
					notUsed = true
				}
				ampColor := lookupISOAmpColor(f.Kind.Format, ampVal)
				entities := make([]string, 0, len(f.RelatedEntities))
				seenEnt := map[string]bool{}
				for _, reEnt := range f.RelatedEntities {
					h := humanizeEntity(reEnt)
					if h != "" && !seenEnt[h] {
						seenEnt[h] = true
						entities = append(entities, h)
					}
				}
				tLabel := fuseTypeLabelsES[f.Kind.Type]
				if tLabel == "" {
					tLabel = capitalizeFirst(f.Kind.Type)
				}
				fLabel := fuseFormatLabelsES[strings.ToLower(f.Kind.Format)]
				if fLabel == "" && f.Kind.Format != "" {
					fLabel = strings.ToUpper(f.Kind.Format)
				}

				opt, totOpt := 0, 0
				if f.Kind.Type != "svg" && idCounts[f.ID] > 1 {
					idSeen[f.ID]++
					opt = idSeen[f.ID]
					totOpt = idCounts[f.ID]
				}

				box.Hotspots = append(box.Hotspots, FuseHotspot{
					Index:              idx,
					ID:                 f.ID,
					Type:               f.Kind.Type,
					TypeLabel:          tLabel,
					Format:             f.Kind.Format,
					FormatLabel:        fLabel,
					Top:                f.Layout.Top,
					Left:               f.Layout.Left,
					Width:              f.Layout.Width,
					Height:             f.Layout.Height,
					Rotation:           f.Layout.Rotation,
					FlipHorizontal:     f.Layout.FlipHorizontal,
					HideText:           f.Layout.HideText,
					Vertical:           f.Vertical,
					NotUsed:            notUsed,
					NPC:                f.NPC,
					OnlyBlockSelection: f.OnlyBlockSelection,
					Amp:                ampStr,
					AmpValue:           ampVal,
					AmpColor:           ampColor,
					AmpTextColor:       contrastingTextColor(ampColor),
					Description:        cleanText(f.Description),
					RelatedEntities:    entities,
					ProblemLinks:       f.IndividualPages,
					Option:             opt,
					TotalOptions:       totOpt,
					SVGPaths:           f.SVGPaths,
					SVGViewBoxH:        f.SVGViewBoxH,
					Color:              f.Color,
				})
			}
		}

		// Parse table rows from HTML section (if present)
		if i < len(sections) {
			sec := sections[i]
			if box.Name == "" {
				if titleEl := findFirstByClass(sec, "deferred-fusebox-placeholder__title"); titleEl != nil {
					box.Name = cleanText(nodeText(titleEl))
				}
			}
			for rPos, tr := range findAllByClass(sec, "row-fuse") {
				idxVal, errIdx := strconv.Atoi(getAttr(tr, "data-fuse-index"))
				if errIdx != nil {
					idxVal = rPos
				}
				row := FuseRow{
					FuseID: getAttr(tr, "data-fuse-id"),
					Index:  idxVal,
				}
				if ft := findFirstByClass(tr, "fusetype"); ft != nil {
					row.Type = cleanText(nodeText(ft))
					row.TypeLabel = row.Type
				}
				if fm := findFirstByClass(tr, "format"); fm != nil {
					row.Format = cleanText(nodeText(fm))
					row.FormatLabel = row.Format
				}
				if amp := findFirstByClass(tr, "amp"); amp != nil {
					row.Amp = cleanText(nodeText(amp))
					if mc := reBGColor.FindStringSubmatch(getAttr(amp, "style")); len(mc) == 2 {
						row.AmpColor = strings.TrimSpace(mc[1])
					}
				}
				if fid := findFirstByClass(tr, "fuseid"); fid != nil && row.FuseID == "" {
					row.FuseID = cleanText(nodeText(fid))
				}
				if ic := findFirstByClass(tr, "fuseIcon"); ic != nil {
					row.Category = getAttr(ic, "title")
				}
				if desc := findFirstByClass(tr, "fusedesc"); desc != nil {
					row.Description = cleanText(nodeText(desc))
				}
				for _, a := range findAllTag(tr, "a") {
					href := getAttr(a, "href")
					if strings.Contains(href, "/fusibles/") {
						lbl := cleanText(nodeText(a))
						if row.ProblemPath == "" {
							row.ProblemPath = href
							row.ProblemLabel = lbl
						}
						row.ProblemLinks = append(row.ProblemLinks, FuseProblemLink{
							URL:           strings.Split(href, "#")[0],
							URLWithAnchor: href,
							ProblemsTitle: lbl,
						})
					}
				}
				if row.AmpColor == "" && row.Amp != "" {
					row.AmpColor = lookupISOAmpColor(row.Format, formatAmpValue(row.Amp))
				}
				row.AmpTextColor = contrastingTextColor(row.AmpColor)
				box.Rows = append(box.Rows, row)
			}
		}

		// Bidirectionally enrich hotspots <-> rows by Index first, then by FuseID
		rowByIdx := make(map[int]FuseRow, len(box.Rows))
		rowByID := make(map[string]FuseRow, len(box.Rows))
		for _, r := range box.Rows {
			rowByIdx[r.Index] = r
			if _, exists := rowByID[r.FuseID]; !exists {
				rowByID[r.FuseID] = r
			}
		}
		for hi := range box.Hotspots {
			h := &box.Hotspots[hi]
			if h.Type == "svg" {
				continue
			}
			r, ok := rowByIdx[h.Index]
			if !ok {
				r, ok = rowByID[h.ID]
			}
			if ok {
				if h.Amp == "" && r.Amp != "" {
					h.Amp = r.Amp
					h.AmpValue = formatAmpValue(r.Amp)
				}
				if h.AmpColor == "" && r.AmpColor != "" {
					h.AmpColor = r.AmpColor
					h.AmpTextColor = contrastingTextColor(r.AmpColor)
				}
				if h.Description == "" && r.Description != "" {
					h.Description = r.Description
				}
				if len(h.ProblemLinks) == 0 && len(r.ProblemLinks) > 0 {
					h.ProblemLinks = r.ProblemLinks
				}
			}
		}

		// Synthesize rows from hotspots if HTML table was omitted (e.g. individual fuse highlight pages)
		if len(box.Rows) == 0 && len(box.Hotspots) > 0 {
			for _, h := range box.Hotspots {
				if h.Type == "svg" || h.NPC || (h.Description == "" && h.Amp == "" && h.Type != "relay") {
					continue
				}
				row := FuseRow{
					FuseID:          h.ID,
					Index:           h.Index,
					Type:            h.Type,
					TypeLabel:       h.TypeLabel,
					Format:          h.Format,
					FormatLabel:     h.FormatLabel,
					Amp:             h.Amp,
					AmpColor:        h.AmpColor,
					AmpTextColor:    h.AmpTextColor,
					NotUsed:         h.NotUsed,
					Description:     h.Description,
					RelatedEntities: h.RelatedEntities,
					ProblemLinks:    h.ProblemLinks,
				}
				if len(h.ProblemLinks) > 0 {
					row.ProblemPath = h.ProblemLinks[0].URL
					row.ProblemLabel = h.ProblemLinks[0].ProblemsTitle
				}
				box.Rows = append(box.Rows, row)
			}
		} else {
			// Enrich HTML rows with hotspot metadata (relatedEntities, notUsed, typeLabel, problemLinks)
			hsByIdx := make(map[int]FuseHotspot, len(box.Hotspots))
			for _, h := range box.Hotspots {
				hsByIdx[h.Index] = h
			}
			for ri := range box.Rows {
				if h, ok := hsByIdx[box.Rows[ri].Index]; ok {
					if len(box.Rows[ri].RelatedEntities) == 0 {
						box.Rows[ri].RelatedEntities = h.RelatedEntities
					}
					if len(box.Rows[ri].ProblemLinks) == 0 {
						box.Rows[ri].ProblemLinks = h.ProblemLinks
					}
					if box.Rows[ri].FormatLabel == "" {
						box.Rows[ri].FormatLabel = h.FormatLabel
					}
					if box.Rows[ri].TypeLabel == "" {
						box.Rows[ri].TypeLabel = h.TypeLabel
					}
					box.Rows[ri].NotUsed = h.NotUsed
				}
			}
		}

		box.ViewBox = computeFuseViewBox(box.Hotspots)
		if box.Name == "" {
			box.Name = fmt.Sprintf("Caja de fusibles #%d", i+1)
		}
		page.TotalFuses += len(box.Rows)
		page.Boxes = append(page.Boxes, box)
	}

	return page, nil
}

// ParseWarningLights parses /{make}/{model}/info/luces-testigo.
func ParseWarningLights(body []byte, makeSlug, makeName, modelSlug, modelName string, fetchedAt time.Time) (*WarningLightsPage, error) {
	doc, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	page := &WarningLightsPage{
		MakeSlug:  makeSlug,
		MakeName:  makeName,
		ModelSlug: modelSlug,
		ModelName: modelName,
		Title:     fmt.Sprintf("Luces testigo del tablero — %s %s", makeName, modelName),
		FetchedAt: fetchedAt,
	}
	if h1 := findFirstTag(doc, "h1"); h1 != nil {
		if t := cleanText(nodeText(h1)); t != "" {
			page.Title = t
		}
	}
	for _, tr := range findAllByClass(doc, "WarningLights__row") {
		var wl WarningLight
		if img := findFirstTag(tr, "img"); img != nil {
			wl.IconURL = getAttr(img, "src")
			if wl.Name == "" {
				wl.Name = getAttr(img, "alt")
			}
		}
		if col := findFirstByClass(tr, "col-contents"); col != nil {
			if st := findFirstTag(col, "strong"); st != nil {
				wl.Name = cleanText(nodeText(st))
			}
			// First plain div after strong holds description
			if st := findFirstTag(col, "strong"); st != nil {
				for sib := st.NextSibling; sib != nil; sib = sib.NextSibling {
					if sib.Type == html.ElementNode && sib.Data == "div" && !hasClass(sib, "mt-1") {
						wl.Description = cleanText(nodeText(sib))
						break
					}
				}
			}
			if rl := findFirstByClass(col, "RiskLevel"); rl != nil {
				wl.RiskLabel = cleanText(nodeText(rl))
				cls := getAttr(rl, "class")
				switch {
				case strings.Contains(cls, "RiskLevel--3"):
					wl.RiskLevel = 3
				case strings.Contains(cls, "RiskLevel--2"):
					wl.RiskLevel = 2
				default:
					wl.RiskLevel = 1
				}
			}
			for _, a := range findAllTag(col, "a") {
				href := getAttr(a, "href")
				if strings.HasPrefix(href, "/") {
					wl.DetailPath = href
					break
				}
			}
		}
		if wl.Name != "" {
			if wl.RiskLevel == 0 {
				wl.RiskLevel = 1
				wl.RiskLabel = "INFORMATIVO"
			}
			page.Lights = append(page.Lights, wl)
		}
	}
	return page, nil
}

// ParseGuides parses /{make}/{model}/guias.
func ParseGuides(body []byte, makeSlug, makeName, modelSlug, modelName string, fetchedAt time.Time) (*GuidesPage, error) {
	doc, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	page := &GuidesPage{
		MakeSlug:  makeSlug,
		MakeName:  makeName,
		ModelSlug: modelSlug,
		ModelName: modelName,
		Title:     fmt.Sprintf("Guías de reparación — %s %s", makeName, modelName),
		FetchedAt: fetchedAt,
	}
	prefix := fmt.Sprintf("/%s/%s/guias/", makeSlug, modelSlug)

	var currentGroup *GuideGroup
	seen := map[string]bool{}
	walk(doc, func(n *html.Node) {
		if n.Type != html.ElementNode {
			return
		}
		if hasClass(n, "TitleGray") {
			txt := cleanText(nodeText(n))
			if txt != "" && !strings.HasPrefix(strings.ToLower(txt), "guías útiles") {
				page.Groups = append(page.Groups, GuideGroup{Category: capitalizeFirst(txt)})
				currentGroup = &page.Groups[len(page.Groups)-1]
			}
		}
		if n.Data == "a" && hasClass(n, "ArticleLink") {
			href := getAttr(n, "href")
			if !strings.HasPrefix(href, prefix) || seen[href] {
				return
			}
			seen[href] = true
			if currentGroup == nil {
				page.Groups = append(page.Groups, GuideGroup{Category: "Guías generales"})
				currentGroup = &page.Groups[len(page.Groups)-1]
			}
			title := ""
			if txtEl := findFirstByClass(n, "ArticleLink__text"); txtEl != nil {
				title = cleanText(nodeText(txtEl))
			}
			thumb := ""
			if imgEl := findFirstByClass(n, "ArticleLink__img"); imgEl != nil {
				if m := reBackgroundURL.FindStringSubmatch(getAttr(imgEl, "style")); len(m) == 2 {
					thumb = strings.Trim(strings.TrimSpace(m[1]), `"'`)
				}
			}
			slug := strings.TrimPrefix(href, prefix)
			currentGroup.Items = append(currentGroup.Items, GuideLink{
				Title:    title,
				Slug:     slug,
				Path:     href,
				ThumbURL: thumb,
			})
			page.TotalGuides++
		}
	})

	// Drop empty groups
	filtered := page.Groups[:0]
	for _, g := range page.Groups {
		if len(g.Items) > 0 {
			filtered = append(filtered, g)
		}
	}
	page.Groups = filtered
	return page, nil
}

// ParseGuideDetail parses /{make}/{model}/guias/{slug}.
func ParseGuideDetail(body []byte, makeSlug, makeName, modelSlug, modelName, slug string, fetchedAt time.Time) (*GuideDetail, error) {
	doc, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	gd := &GuideDetail{
		MakeSlug:  makeSlug,
		MakeName:  makeName,
		ModelSlug: modelSlug,
		ModelName: modelName,
		Slug:      slug,
		Title:     titleSlug(slug),
		FetchedAt: fetchedAt,
	}
	art := findFirstByClass(doc, "js-article")
	if art == nil {
		art = findFirstByClass(doc, "Article")
	}
	if art == nil {
		return gd, nil
	}
	if img := findFirstByClass(art, "Article__img"); img != nil {
		gd.HeroImg = getAttr(img, "src")
		if alt := cleanText(getAttr(img, "alt")); alt != "" {
			gd.Title = alt
		}
	}
	if h2 := findFirstTag(art, "h2"); h2 != nil {
		if t := cleanText(nodeText(h2)); t != "" {
			gd.Title = t
		}
	}
	if sum := findFirstByClass(art, "ArticleSummary"); sum != nil {
		gd.Summary = cleanText(nodeText(sum))
	}

	walk(art, func(n *html.Node) {
		if n.Type != html.ElementNode {
			return
		}
		switch n.Data {
		case "h2", "h3", "h4":
			t := cleanText(nodeText(n))
			if t != "" && t != gd.Title {
				gd.Blocks = append(gd.Blocks, GuideBlock{Kind: "heading", Text: t})
			}
		case "p":
			if hasClass(n, "ArticleSummary") {
				return
			}
			t := cleanText(nodeText(n))
			if t != "" {
				gd.Blocks = append(gd.Blocks, GuideBlock{Kind: "paragraph", Text: t})
			}
		case "ol", "ul":
			var items []string
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				if c.Type == html.ElementNode && c.Data == "li" {
					if t := cleanText(nodeText(c)); t != "" {
						items = append(items, t)
					}
				}
			}
			if len(items) > 0 {
				gd.Blocks = append(gd.Blocks, GuideBlock{Kind: "list", Items: items})
			}
		case "img":
			if !hasClass(n, "Article__img") {
				if src := getAttr(n, "src"); strings.HasPrefix(src, "http") {
					gd.Blocks = append(gd.Blocks, GuideBlock{Kind: "image", ImgURL: src, Text: getAttr(n, "alt")})
				}
			}
		}
	})
	return gd, nil
}

// ParseManuals parses /{make}/{model}/info/manuales[/{kind}].
func ParseManuals(body []byte, makeSlug, makeName, modelSlug, modelName, kind string, fetchedAt time.Time) (*ManualsPage, error) {
	doc, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	if kind == "" {
		kind = "propietario"
	}
	page := &ManualsPage{
		MakeSlug:  makeSlug,
		MakeName:  makeName,
		ModelSlug: modelSlug,
		ModelName: modelName,
		Kind:      kind,
		Title:     fmt.Sprintf("Manuales del %s %s", makeName, modelName),
		FetchedAt: fetchedAt,
	}
	if h1 := findFirstTag(doc, "h1"); h1 != nil {
		if t := cleanText(nodeText(h1)); t != "" {
			page.Title = t
		}
	}
	seen := map[string]bool{}
	for _, a := range findAllByClass(doc, "manual") {
		if a.Data != "a" {
			continue
		}
		href := getAttr(a, "href")
		if href == "" || seen[href] {
			continue
		}
		seen[href] = true
		item := ManualItem{Path: href}
		if img := findFirstByClass(a, "ManualCoverThumb"); img != nil {
			item.CoverURL = getAttr(img, "src")
		}
		if yr := findFirstByClass(a, "big-year"); yr != nil {
			item.Year = cleanText(nodeText(yr))
		}
		if tx := findFirstByClass(a, "texto"); tx != nil {
			item.Title = cleanText(nodeText(tx))
		}
		if sub := findFirstByClass(a, "text-small"); sub != nil {
			item.Subtitle = cleanText(nodeText(sub))
		}
		if item.Title == "" {
			item.Title = fmt.Sprintf("Manual %s %s %s", makeName, modelName, item.Year)
		}
		page.Items = append(page.Items, item)
	}
	return page, nil
}

// ParseManualDetail parses /{make}/{model}/info/manuales/{year}.
func ParseManualDetail(body []byte, makeSlug, makeName, modelSlug, modelName, year string, fetchedAt time.Time) (*ManualDetail, error) {
	doc, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	md := &ManualDetail{
		MakeSlug:  makeSlug,
		MakeName:  makeName,
		ModelSlug: modelSlug,
		ModelName: modelName,
		Year:      year,
		Title:     fmt.Sprintf("Manual del propietario %s %s %s", makeName, modelName, year),
		FetchedAt: fetchedAt,
	}
	if h1 := findFirstTag(doc, "h1"); h1 != nil {
		if t := cleanText(nodeText(h1)); t != "" {
			md.Title = t
		}
	}
	if m := rePDFURL.Find(body); len(m) > 0 {
		md.PDFURL = string(m)
	}
	seenImg := map[string]bool{}
	walk(doc, func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == "img" {
			src := getAttr(n, "src")
			if strings.Contains(src, "/thumbnails/page-") && !seenImg[src] {
				seenImg[src] = true
				md.PreviewImages = append(md.PreviewImages, src)
			}
		}
	})
	return md, nil
}

// ParseReviews parses /{make}/{model}/opiniones.
func ParseReviews(body []byte, makeSlug, makeName, modelSlug, modelName string, fetchedAt time.Time) (*ReviewsPage, error) {
	doc, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	page := &ReviewsPage{
		MakeSlug:  makeSlug,
		MakeName:  makeName,
		ModelSlug: modelSlug,
		ModelName: modelName,
		Title:     fmt.Sprintf("Opiniones de dueños — %s %s", makeName, modelName),
		FetchedAt: fetchedAt,
	}
	if h1 := findFirstTag(doc, "h1"); h1 != nil {
		if t := cleanText(nodeText(h1)); t != "" {
			page.Title = t
		}
	}

	var starSum int
	for _, card := range findAllByClass(doc, "js-review") {
		var r ReviewItem
		// Count gold star icons
		for _, img := range findAllTag(card, "img") {
			if strings.Contains(getAttr(img, "src"), "icon_star--gold") {
				r.Stars++
			}
		}
		if mt := findFirstByClass(card, "ModelTrim"); mt != nil {
			r.VehicleInfo = cleanText(nodeText(mt))
		}
		for _, txtDiv := range findAllByClass(card, "Text") {
			txt := cleanText(nodeText(txtDiv))
			switch {
			case strings.HasPrefix(txt, "Lo mejor:"):
				r.Best = strings.TrimSpace(strings.TrimPrefix(txt, "Lo mejor:"))
			case strings.HasPrefix(txt, "Lo peor:"):
				r.Worst = strings.TrimSpace(strings.TrimPrefix(txt, "Lo peor:"))
			default:
				if r.Body == "" && txt != "" {
					r.Body = txt
				}
			}
		}
		if auth := findFirstByClass(card, "AuthorShort"); auth != nil {
			if a := findFirstTag(auth, "a"); a != nil {
				r.Author = cleanText(nodeText(a))
			}
			if f := findFirstByClass(auth, "fecha"); f != nil {
				r.DateRelative = cleanText(nodeText(f))
			}
		}
		if v := findFirstByClass(card, "js-comment-votes"); v != nil {
			r.Votes = extractFirstInt(nodeText(v))
		}
		if r.Best != "" || r.Worst != "" || r.Body != "" {
			if r.Author == "" {
				r.Author = "Propietario verificado"
			}
			starSum += r.Stars
			page.Items = append(page.Items, r)
		}
	}
	page.TotalCount = len(page.Items)
	if page.TotalCount > 0 {
		page.AverageStar = float64(starSum) / float64(page.TotalCount)
	}
	return page, nil
}

// ParseCompare parses /{make1}/{model1}/comparar/{make2}/{model2}.
func ParseCompare(body []byte, make1, make1Name, model1, model1Name, make2, make2Name, model2, model2Name string, fetchedAt time.Time) (*ComparePage, error) {
	doc, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	cp := &ComparePage{
		Make1:      make1,
		Make1Name:  make1Name,
		Model1:     model1,
		Model1Name: model1Name,
		Logo1:      logosBaseURL + make1 + ".png",
		Make2:      make2,
		Make2Name:  make2Name,
		Model2:     model2,
		Model2Name: model2Name,
		Logo2:      logosBaseURL + make2 + ".png",
		FetchedAt:  fetchedAt,
	}

	col1 := findFirstByClass(doc, "marca1")
	col2 := findFirstByClass(doc, "marca2")
	if col1 == nil && col2 == nil {
		return cp, nil
	}

	type barItem struct {
		label string
		path  string
		pct   int
	}
	extractGroups := func(root *html.Node) (order []string, byGroup map[string][]barItem) {
		byGroup = map[string][]barItem{}
		if root == nil {
			return
		}
		for _, tg := range findAllByClass(root, "tagGroup") {
			gName := "General"
			if h := findFirstByClass(tg, "Subtitle"); h != nil {
				if t := cleanText(nodeText(h)); t != "" {
					gName = t
				}
			}
			if _, ok := byGroup[gName]; !ok {
				order = append(order, gName)
			}
			for _, row := range findAllByClass(tg, "TagComparisonRow") {
				var it barItem
				if a := findFirstTag(row, "a"); a != nil {
					it.label = cleanText(nodeText(a))
					it.path = getAttr(a, "href")
				}
				if bar := findFirstByClass(row, "TagComparisonRow__bar"); bar != nil {
					if m := reWidthPercent.FindStringSubmatch(getAttr(bar, "style")); len(m) == 2 {
						it.pct, _ = strconv.Atoi(m[1])
					}
				}
				if it.label != "" {
					byGroup[gName] = append(byGroup[gName], it)
				}
			}
		}
		return
	}

	order1, g1 := extractGroups(col1)
	order2, g2 := extractGroups(col2)

	groupSeen := map[string]bool{}
	var allGroups []string
	for _, g := range append(order1, order2...) {
		if !groupSeen[g] {
			groupSeen[g] = true
			allGroups = append(allGroups, g)
		}
	}

	for _, gName := range allGroups {
		rowMap := map[string]*CompareRow{}
		var rowOrder []string
		for _, b := range g1[gName] {
			r := &CompareRow{Label: b.label, Path1: b.path, Percent1: b.pct}
			rowMap[b.label] = r
			rowOrder = append(rowOrder, b.label)
		}
		for _, b := range g2[gName] {
			if r, ok := rowMap[b.label]; ok {
				r.Path2 = b.path
				r.Percent2 = b.pct
			} else {
				r := &CompareRow{Label: b.label, Path2: b.path, Percent2: b.pct}
				rowMap[b.label] = r
				rowOrder = append(rowOrder, b.label)
			}
		}
		cg := CompareGroup{Name: gName, Rows: make([]CompareRow, 0, len(rowOrder))}
		for _, lbl := range rowOrder {
			cg.Rows = append(cg.Rows, *rowMap[lbl])
			cp.TotalRows++
		}
		cp.Groups = append(cp.Groups, cg)
	}
	return cp, nil
}

// --- HTML DOM helpers ---

func walk(n *html.Node, fn func(*html.Node)) {
	if n == nil {
		return
	}
	fn(n)
	for c := n.FirstChild; c != nil; c = c.NextSibling {
		walk(c, fn)
	}
}

func getAttr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func hasClass(n *html.Node, cls string) bool {
	if n.Type != html.ElementNode {
		return false
	}
	for _, part := range strings.Fields(getAttr(n, "class")) {
		if part == cls {
			return true
		}
	}
	return false
}

func findFirstByClass(root *html.Node, cls string) *html.Node {
	var found *html.Node
	var rec func(*html.Node)
	rec = func(n *html.Node) {
		if found != nil || n == nil {
			return
		}
		if hasClass(n, cls) {
			found = n
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			rec(c)
		}
	}
	rec(root)
	return found
}

func findAllByClass(root *html.Node, cls string) []*html.Node {
	var out []*html.Node
	walk(root, func(n *html.Node) {
		if hasClass(n, cls) {
			out = append(out, n)
		}
	})
	return out
}

func findFirstTag(root *html.Node, tag string) *html.Node {
	var found *html.Node
	var rec func(*html.Node)
	rec = func(n *html.Node) {
		if found != nil || n == nil {
			return
		}
		if n.Type == html.ElementNode && n.Data == tag {
			found = n
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			rec(c)
		}
	}
	rec(root)
	return found
}

func findAllTag(root *html.Node, tag string) []*html.Node {
	var out []*html.Node
	walk(root, func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == tag {
			out = append(out, n)
		}
	})
	return out
}

func nodeText(n *html.Node) string {
	if n == nil {
		return ""
	}
	var b strings.Builder
	var rec func(*html.Node)
	rec = func(cur *html.Node) {
		if cur.Type == html.ElementNode && (cur.Data == "script" || cur.Data == "style") {
			return
		}
		if cur.Type == html.TextNode {
			b.WriteString(cur.Data)
		}
		for c := cur.FirstChild; c != nil; c = c.NextSibling {
			rec(c)
		}
	}
	rec(n)
	return b.String()
}

func extractTextWithBreaks(n *html.Node) string {
	if n == nil {
		return ""
	}
	var b strings.Builder
	var rec func(*html.Node)
	rec = func(cur *html.Node) {
		if cur.Type == html.ElementNode && (cur.Data == "script" || cur.Data == "style") {
			return
		}
		if cur.Type == html.ElementNode && cur.Data == "br" {
			b.WriteByte('\n')
			return
		}
		if cur.Type == html.TextNode {
			b.WriteString(cur.Data)
		}
		for c := cur.FirstChild; c != nil; c = c.NextSibling {
			rec(c)
		}
	}
	rec(n)
	return b.String()
}

func cleanText(s string) string {
	s = strings.ReplaceAll(s, "\u00a0", " ")
	s = reMultiSpace.ReplaceAllString(strings.TrimSpace(s), " ")
	return s
}

func extractFirstInt(s string) int {
	if m := reDigits.FindString(s); m != "" {
		v, _ := strconv.Atoi(m)
		return v
	}
	return 0
}

func titleSlug(slug string) string {
	parts := strings.Split(strings.ReplaceAll(slug, "_", "-"), "-")
	for i, p := range parts {
		if len(p) > 0 {
			parts[i] = strings.ToUpper(p[:1]) + p[1:]
		}
	}
	return strings.Join(parts, " ")
}

func capitalizeFirst(s string) string {
	if s == "" {
		return s
	}
	runes := []rune(s)
	return strings.ToUpper(string(runes[:1])) + string(runes[1:])
}
