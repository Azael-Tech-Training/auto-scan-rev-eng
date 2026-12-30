package upstream

import "time"

// Catalog holds the full vehicle directory discovered dynamically from Opinautos.
type Catalog struct {
	Version     string    `json:"version"`
	Powertrains []string  `json:"powertrains"`
	Makes       []Make    `json:"makes"`
	TotalModels int       `json:"totalModels"`
	FetchedAt   time.Time `json:"fetchedAt"`
}

// Make represents an automotive manufacturer and all of its models.
type Make struct {
	Name    string     `json:"name"`
	Slug    string     `json:"slug"`
	LogoURL string     `json:"logoUrl"`
	Models  []ModelRef `json:"models"`
}

// ModelRef is a single vehicle model entry in the catalog.
type ModelRef struct {
	Name       string `json:"name"`
	Slug       string `json:"slug"`
	MakeName   string `json:"makeName"`
	MakeSlug   string `json:"makeSlug"`
	Powertrain string `json:"powertrain"`
	LogoURL    string `json:"logoUrl"`
}

// SmartSearchResult is the JSON response from POST /utils/smart-search.
type SmartSearchResult struct {
	Success  bool   `json:"success"`
	Redirect string `json:"redirect"`
	Query    string `json:"query"`
}

// HubSection is a quick-link summary module on a model hub page.
type HubSection struct {
	Key         string `json:"key"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Path        string `json:"path"`
	Icon        string `json:"icon"`
}

// ComparisonLink points to a popular model-vs-model comparison.
type ComparisonLink struct {
	Label     string `json:"label"`
	MakeSlug  string `json:"makeSlug"`
	ModelSlug string `json:"modelSlug"`
	Path      string `json:"path"`
}

// ModelHub aggregates overview sections, recent defects, and comparisons for a vehicle model.
type ModelHub struct {
	MakeSlug           string           `json:"makeSlug"`
	MakeName           string           `json:"makeName"`
	ModelSlug          string           `json:"modelSlug"`
	ModelName          string           `json:"modelName"`
	LogoURL            string           `json:"logoUrl"`
	Sections           []HubSection     `json:"sections"`
	RecentDefects      []DefectSummary  `json:"recentDefects"`
	PopularComparisons []ComparisonLink `json:"popularComparisons"`
	FetchedAt          time.Time        `json:"fetchedAt"`
}

// TagRef represents a mechanical/electrical subsystem tag.
type TagRef struct {
	Name string `json:"name"`
	Slug string `json:"slug"`
	Path string `json:"path"`
}

// DefectSummary represents a single owner-reported issue card.
type DefectSummary struct {
	ID               string   `json:"id"`
	Slug             string   `json:"slug"`
	Path             string   `json:"path"`
	Title            string   `json:"title"`
	VehicleInfo      string   `json:"vehicleInfo"`
	Excerpt          string   `json:"excerpt"`
	Author           string   `json:"author"`
	AuthorCountry    string   `json:"authorCountry"`
	DateISO          string   `json:"dateIso"`
	DateRelative     string   `json:"dateRelative"`
	Tags             []TagRef `json:"tags"`
	SameProblemCount int      `json:"sameProblemCount"`
	CommentCount     int      `json:"commentCount"`
	IsSolved         bool     `json:"isSolved"`
}

// DefectList is a paginated list of reported issues for a model (optionally filtered by tag).
type DefectList struct {
	MakeSlug    string          `json:"makeSlug"`
	MakeName    string          `json:"makeName"`
	ModelSlug   string          `json:"modelSlug"`
	ModelName   string          `json:"modelName"`
	Title       string          `json:"title"`
	Tag         string          `json:"tag,omitempty"`
	Page        int             `json:"page"`
	PopularTags []TagRef        `json:"popularTags"`
	Items       []DefectSummary `json:"items"`
	HasNext     bool            `json:"hasNext"`
	NextPage    int             `json:"nextPage,omitempty"`
	FetchedAt   time.Time       `json:"fetchedAt"`
}

// DefectComment is a community reply or marked solution on a defect thread.
type DefectComment struct {
	ID           string `json:"id"`
	Author       string `json:"author"`
	DateRelative string `json:"dateRelative"`
	IsSolution   bool   `json:"isSolution"`
	Votes        int    `json:"votes"`
	Body         string `json:"body"`
}

// DefectDetail is a full defect report with community answers.
type DefectDetail struct {
	MakeSlug       string          `json:"makeSlug"`
	MakeName       string          `json:"makeName"`
	ModelSlug      string          `json:"modelSlug"`
	ModelName      string          `json:"modelName"`
	Summary        DefectSummary   `json:"summary"`
	BodyParagraphs []string        `json:"bodyParagraphs"`
	Comments       []DefectComment `json:"comments"`
	FetchedAt      time.Time       `json:"fetchedAt"`
}

// FuseboxYearLink links to a year/generation fusebox diagram.
type FuseboxYearLink struct {
	Label   string `json:"label"`
	Year    string `json:"year"`
	Variant string `json:"variant,omitempty"`
	Path    string `json:"path"`
}

// FuseboxIndex lists all available fusebox years/variants for a vehicle model.
type FuseboxIndex struct {
	MakeSlug  string            `json:"makeSlug"`
	MakeName  string            `json:"makeName"`
	ModelSlug string            `json:"modelSlug"`
	ModelName string            `json:"modelName"`
	Title     string            `json:"title"`
	Years     []FuseboxYearLink `json:"years"`
	FetchedAt time.Time         `json:"fetchedAt"`
}

// FuseProblemLink points to a dedicated diagnostic/problem article for a specific fuse or relay.
type FuseProblemLink struct {
	URL           string `json:"url"`
	URLWithAnchor string `json:"urlWithAnchor,omitempty"`
	Title         string `json:"title"`
	ProblemsTitle string `json:"problemsTitle"`
}

// FuseViewBox is the tightly cropped coordinate viewport computed over all elements in a fusebox.
type FuseViewBox struct {
	Top         float64 `json:"top"`
	Left        float64 `json:"left"`
	Width       float64 `json:"width"`
	Height      float64 `json:"height"`
	AspectRatio float64 `json:"aspectRatio"`
}

// FuseHotspot is a complete reverse-engineered interactive component inside a fusebox diagram.
type FuseHotspot struct {
	Index              int               `json:"index"`
	ID                 string            `json:"id"`
	Type               string            `json:"type"`
	TypeLabel          string            `json:"typeLabel"`
	Format             string            `json:"format"`
	FormatLabel        string            `json:"formatLabel,omitempty"`
	Top                float64           `json:"top"`
	Left               float64           `json:"left"`
	Width              float64           `json:"width"`
	Height             float64           `json:"height"`
	Rotation           float64           `json:"rotation,omitempty"`
	FlipHorizontal     bool              `json:"flipHorizontal,omitempty"`
	HideText           bool              `json:"hideText,omitempty"`
	Vertical           bool              `json:"vertical,omitempty"`
	NotUsed            bool              `json:"notUsed,omitempty"`
	NPC                bool              `json:"npc,omitempty"`
	OnlyBlockSelection bool              `json:"onlyBlockSelection,omitempty"`
	Amp                string            `json:"amp,omitempty"`
	AmpValue           string            `json:"ampValue,omitempty"`
	AmpColor           string            `json:"ampColor,omitempty"`
	AmpTextColor       string            `json:"ampTextColor,omitempty"`
	Description        string            `json:"description,omitempty"`
	RelatedEntities    []string          `json:"relatedEntities,omitempty"`
	ProblemLinks       []FuseProblemLink `json:"problemLinks,omitempty"`
	Option             int               `json:"option,omitempty"`
	TotalOptions       int               `json:"totalOptions,omitempty"`
	SVGPaths           []string          `json:"svgPaths,omitempty"`
	SVGViewBoxH        float64           `json:"svgViewBoxH,omitempty"`
	Color              string            `json:"color,omitempty"`
}

// FuseRow is a row in a fusebox circuit table synced with diagram indices.
type FuseRow struct {
	FuseID          string            `json:"fuseId"`
	Index           int               `json:"index"`
	Type            string            `json:"type"`
	TypeLabel       string            `json:"typeLabel"`
	Format          string            `json:"format"`
	FormatLabel     string            `json:"formatLabel,omitempty"`
	Amp             string            `json:"amp"`
	AmpColor        string            `json:"ampColor"`
	AmpTextColor    string            `json:"ampTextColor,omitempty"`
	NotUsed         bool              `json:"notUsed,omitempty"`
	Category        string            `json:"category,omitempty"`
	Description     string            `json:"description"`
	RelatedEntities []string          `json:"relatedEntities,omitempty"`
	ProblemPath     string            `json:"problemPath,omitempty"`
	ProblemLabel    string            `json:"problemLabel,omitempty"`
	ProblemLinks    []FuseProblemLink `json:"problemLinks,omitempty"`
}

// Fusebox represents one physical fuse panel (interior, engine bay, battery, etc.).
type Fusebox struct {
	Index           int           `json:"index"`
	Name            string        `json:"name"`
	Description     string        `json:"description,omitempty"`
	ThumbnailURL    string        `json:"thumbnailUrl"`
	AspectRatio     float64       `json:"aspectRatio"`
	ScaleMultiplier float64       `json:"scaleMultiplier,omitempty"`
	ViewBox         FuseViewBox   `json:"viewBox"`
	HighlightedIDs  []string      `json:"highlightedIds,omitempty"`
	Hotspots        []FuseHotspot `json:"hotspots"`
	Rows            []FuseRow     `json:"rows"`
}

// FuseboxPage contains all fuseboxes and interactive vector data for a model year.
type FuseboxPage struct {
	MakeSlug   string            `json:"makeSlug"`
	MakeName   string            `json:"makeName"`
	ModelSlug  string            `json:"modelSlug"`
	ModelName  string            `json:"modelName"`
	Year       string            `json:"year"`
	Variant    string            `json:"variant,omitempty"`
	Title      string            `json:"title"`
	Years      []FuseboxYearLink `json:"years"`
	Boxes      []Fusebox         `json:"boxes"`
	TotalFuses int               `json:"totalFuses"`
	FetchedAt  time.Time         `json:"fetchedAt"`
}

// WarningLight describes a dashboard indicator light and its severity.
type WarningLight struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	RiskLevel   int    `json:"riskLevel"` // 3=high, 2=medium, 1=low/info
	RiskLabel   string `json:"riskLabel"`
	IconURL     string `json:"iconUrl"`
	DetailPath  string `json:"detailPath,omitempty"`
}

// WarningLightsPage holds all dashboard warning lights for a model.
type WarningLightsPage struct {
	MakeSlug  string         `json:"makeSlug"`
	MakeName  string         `json:"makeName"`
	ModelSlug string         `json:"modelSlug"`
	ModelName string         `json:"modelName"`
	Title     string         `json:"title"`
	Lights    []WarningLight `json:"lights"`
	FetchedAt time.Time      `json:"fetchedAt"`
}

// GuideLink is an entry in the DIY guides index.
type GuideLink struct {
	Title    string `json:"title"`
	Slug     string `json:"slug"`
	Path     string `json:"path"`
	ThumbURL string `json:"thumbUrl"`
}

// GuideGroup groups DIY guides under a category heading.
type GuideGroup struct {
	Category string      `json:"category"`
	Items    []GuideLink `json:"items"`
}

// GuidesPage lists categorized DIY repair guides for a model.
type GuidesPage struct {
	MakeSlug    string       `json:"makeSlug"`
	MakeName    string       `json:"makeName"`
	ModelSlug   string       `json:"modelSlug"`
	ModelName   string       `json:"modelName"`
	Title       string       `json:"title"`
	Groups      []GuideGroup `json:"groups"`
	TotalGuides int          `json:"totalGuides"`
	FetchedAt   time.Time    `json:"fetchedAt"`
}

// GuideBlock is a structured content block inside a DIY repair guide.
type GuideBlock struct {
	Kind   string   `json:"kind"` // "heading", "paragraph", "list", "image"
	Text   string   `json:"text,omitempty"`
	Items  []string `json:"items,omitempty"`
	ImgURL string   `json:"imgUrl,omitempty"`
}

// GuideDetail is a full DIY repair article.
type GuideDetail struct {
	MakeSlug  string       `json:"makeSlug"`
	MakeName  string       `json:"makeName"`
	ModelSlug string       `json:"modelSlug"`
	ModelName string       `json:"modelName"`
	Slug      string       `json:"slug"`
	Title     string       `json:"title"`
	HeroImg   string       `json:"heroImg,omitempty"`
	Summary   string       `json:"summary,omitempty"`
	Blocks    []GuideBlock `json:"blocks"`
	FetchedAt time.Time    `json:"fetchedAt"`
}

// ManualItem is a single owner or workshop manual card.
type ManualItem struct {
	Year     string `json:"year"`
	Title    string `json:"title"`
	Path     string `json:"path"`
	CoverURL string `json:"coverUrl"`
	Subtitle string `json:"subtitle"`
}

// ManualsPage lists available manuals for a model.
type ManualsPage struct {
	MakeSlug  string       `json:"makeSlug"`
	MakeName  string       `json:"makeName"`
	ModelSlug string       `json:"modelSlug"`
	ModelName string       `json:"modelName"`
	Kind      string       `json:"kind"` // "propietario" or "taller"
	Title     string       `json:"title"`
	Items     []ManualItem `json:"items"`
	FetchedAt time.Time    `json:"fetchedAt"`
}

// ManualDetail holds the PDF link and preview pages for a specific model-year manual.
type ManualDetail struct {
	MakeSlug      string    `json:"makeSlug"`
	MakeName      string    `json:"makeName"`
	ModelSlug     string    `json:"modelSlug"`
	ModelName     string    `json:"modelName"`
	Year          string    `json:"year"`
	Title         string    `json:"title"`
	PDFURL        string    `json:"pdfUrl,omitempty"`
	PreviewImages []string  `json:"previewImages"`
	FetchedAt     time.Time `json:"fetchedAt"`
}

// ReviewItem is an owner review card.
type ReviewItem struct {
	Author       string `json:"author"`
	VehicleInfo  string `json:"vehicleInfo"`
	DateRelative string `json:"dateRelative"`
	Stars        int    `json:"stars"`
	Best         string `json:"best"`
	Worst        string `json:"worst"`
	Body         string `json:"body"`
	Votes        int    `json:"votes"`
}

// ReviewsPage holds owner rating aggregates and review cards.
type ReviewsPage struct {
	MakeSlug    string       `json:"makeSlug"`
	MakeName    string       `json:"makeName"`
	ModelSlug   string       `json:"modelSlug"`
	ModelName   string       `json:"modelName"`
	Title       string       `json:"title"`
	AverageStar float64      `json:"averageStar"`
	TotalCount  int          `json:"totalCount"`
	Items       []ReviewItem `json:"items"`
	FetchedAt   time.Time    `json:"fetchedAt"`
}

// CompareRow compares one subsystem defect incidence between two models.
type CompareRow struct {
	Label    string `json:"label"`
	Path1    string `json:"path1,omitempty"`
	Percent1 int    `json:"percent1"`
	Path2    string `json:"path2,omitempty"`
	Percent2 int    `json:"percent2"`
}

// CompareGroup groups subsystem comparison rows by system category (Mecánica, Eléctrica, etc.).
type CompareGroup struct {
	Name string       `json:"name"`
	Rows []CompareRow `json:"rows"`
}

// ComparePage compares two vehicle models head-to-head across defect categories.
type ComparePage struct {
	Make1      string         `json:"make1"`
	Make1Name  string         `json:"make1Name"`
	Model1     string         `json:"model1"`
	Model1Name string         `json:"model1Name"`
	Logo1      string         `json:"logo1"`
	Make2      string         `json:"make2"`
	Make2Name  string         `json:"make2Name"`
	Model2     string         `json:"model2"`
	Model2Name string         `json:"model2Name"`
	Logo2      string         `json:"logo2"`
	Groups     []CompareGroup `json:"groups"`
	TotalRows  int            `json:"totalRows"`
	FetchedAt  time.Time      `json:"fetchedAt"`
}
