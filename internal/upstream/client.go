package upstream

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"
)

const DefaultBaseURL = "https://www.opinautos.com"

// ErrUpstreamBlocked is returned when an upstream WAF or anti-bot gate blocks automated access.
var ErrUpstreamBlocked = errors.New("upstream blocked by WAF or anti-bot challenge")

// UpstreamBlockedError carries diagnostic metadata for honest HTTP 502 reporting.
type UpstreamBlockedError struct {
	URL        string
	StatusCode int
	Reason     string
}

func (e *UpstreamBlockedError) Error() string {
	return fmt.Sprintf("upstream blocked (%d) at %s: %s", e.StatusCode, e.URL, e.Reason)
}

func (e *UpstreamBlockedError) Unwrap() error { return ErrUpstreamBlocked }

// Config controls the real-time Opinautos HTTP upstream client.
type Config struct {
	BaseURL      string
	CacheTTL     time.Duration
	Timeout      time.Duration
	AuthHeader   string
	CookieHeader string
	HTTPClient   *http.Client
}

type cacheEntry struct {
	val       any
	expiresAt time.Time
}

// Client is a real-time HTTP aggregator & parser for opinautos.com.
type Client struct {
	baseURL      string
	cacheTTL     time.Duration
	authHeader   string
	cookieHeader string
	httpClient   *http.Client

	mu    sync.RWMutex
	cache map[string]cacheEntry
	sf    singleflight.Group
}

// NewClient constructs a real-time HTTP client with TTL caching and singleflight deduplication.
func NewClient(cfg Config) *Client {
	base := strings.TrimRight(cfg.BaseURL, "/")
	if base == "" {
		base = DefaultBaseURL
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	hc := cfg.HTTPClient
	if hc == nil {
		hc = &http.Client{
			Timeout: timeout,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 6 {
					return errors.New("too many redirects")
				}
				return nil
			},
		}
	}
	return &Client{
		baseURL:      base,
		cacheTTL:     cfg.CacheTTL,
		authHeader:   cfg.AuthHeader,
		cookieHeader: cfg.CookieHeader,
		httpClient:   hc,
		cache:        make(map[string]cacheEntry),
	}
}

// BaseURL returns the configured upstream origin.
func (c *Client) BaseURL() string { return c.baseURL }

func (c *Client) getCache(key string) (any, bool) {
	if c.cacheTTL <= 0 {
		return nil, false
	}
	c.mu.RLock()
	ent, ok := c.cache[key]
	c.mu.RUnlock()
	if !ok || time.Now().After(ent.expiresAt) {
		return nil, false
	}
	return ent.val, true
}

func (c *Client) setCache(key string, val any, ttl time.Duration) {
	if ttl <= 0 {
		return
	}
	c.mu.Lock()
	c.cache[key] = cacheEntry{val: val, expiresAt: time.Now().Add(ttl)}
	c.mu.Unlock()
}

func (c *Client) cachedFetch(ctx context.Context, key string, ttl time.Duration, forceRefresh bool, fn func(context.Context) (any, error)) (any, error) {
	if !forceRefresh {
		if v, ok := c.getCache(key); ok {
			return v, nil
		}
	}
	v, err, _ := c.sf.Do(key, func() (any, error) {
		if !forceRefresh {
			if cached, ok := c.getCache(key); ok {
				return cached, nil
			}
		}
		res, err := fn(ctx)
		if err != nil {
			return nil, err
		}
		c.setCache(key, res, ttl)
		return res, nil
	})
	return v, err
}

func (c *Client) fetchBytes(ctx context.Context, method, path string, body []byte, contentType string) ([]byte, int, error) {
	fullURL := c.baseURL + path
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, fullURL, reader)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; AutosScanBFF/1.0; +https://github.com)")
	req.Header.Set("Accept", "text/html,application/json;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "es-MX,es;q=0.9")
	req.Header.Set("Accept-Encoding", "gzip")
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if c.authHeader != "" {
		req.Header.Set("Authorization", c.authHeader)
	}
	if c.cookieHeader != "" {
		req.Header.Set("Cookie", c.cookieHeader)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("fetch %s: %w", path, err)
	}
	defer resp.Body.Close()

	// Honest WAF / anti-bot detection (never bypasses)
	if isWAFResponse(resp) {
		return nil, resp.StatusCode, &UpstreamBlockedError{
			URL:        fullURL,
			StatusCode: resp.StatusCode,
			Reason:     fmt.Sprintf("anti-bot/WAF header detected (server=%q)", resp.Header.Get("Server")),
		}
	}

	var r io.Reader = resp.Body
	if strings.EqualFold(resp.Header.Get("Content-Encoding"), "gzip") {
		gz, err := gzip.NewReader(resp.Body)
		if err != nil {
			return nil, resp.StatusCode, fmt.Errorf("gzip decode %s: %w", path, err)
		}
		defer gz.Close()
		r = gz
	}
	data, err := io.ReadAll(io.LimitReader(r, 8<<20))
	if err != nil {
		return nil, resp.StatusCode, fmt.Errorf("read %s: %w", path, err)
	}

	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests {
		lower := strings.ToLower(string(data[:min(len(data), 1024)]))
		if strings.Contains(lower, "captcha") || strings.Contains(lower, "cloudflare") || strings.Contains(lower, "shieldsquare") {
			return nil, resp.StatusCode, &UpstreamBlockedError{
				URL:        fullURL,
				StatusCode: resp.StatusCode,
				Reason:     "anti-bot challenge page returned",
			}
		}
	}
	if resp.StatusCode >= 400 {
		return data, resp.StatusCode, fmt.Errorf("upstream %s returned HTTP %d", path, resp.StatusCode)
	}
	return data, resp.StatusCode, nil
}

func isWAFResponse(resp *http.Response) bool {
	srv := strings.ToLower(resp.Header.Get("Server"))
	if strings.Contains(srv, "rdwr") || resp.Header.Get("Cf-Mitigated") != "" {
		return true
	}
	if resp.StatusCode == http.StatusFound || resp.StatusCode == http.StatusTemporaryRedirect {
		loc := strings.ToLower(resp.Header.Get("Location"))
		if strings.Contains(loc, "captcha") || strings.Contains(loc, "validate.perfdrive") || strings.Contains(loc, "challenge") {
			return true
		}
	}
	return false
}

// GetCatalog dynamically discovers the versioned autocomplete JSON URL from homepage HTML
// and fetches all 96 automotive makes & 2,521 models in real time.
func (c *Client) GetCatalog(ctx context.Context, forceRefresh bool) (*Catalog, error) {
	ttl := c.cacheTTL * 5
	if c.cacheTTL == 0 {
		ttl = 0
	}
	v, err := c.cachedFetch(ctx, "catalog", ttl, forceRefresh, func(ctx context.Context) (any, error) {
		homeHTML, _, err := c.fetchBytes(ctx, http.MethodGet, "/", nil, "")
		if err != nil {
			return nil, err
		}
		acPath := DiscoverAutocompletePath(homeHTML)
		raw, _, err := c.fetchBytes(ctx, http.MethodGet, acPath, nil, "")
		if err != nil {
			return nil, err
		}
		return ParseCatalog(raw, time.Now())
	})
	if err != nil {
		return nil, err
	}
	return v.(*Catalog), nil
}

// ResolveNames returns display names for makeSlug and modelSlug using the live catalog when available.
func (c *Client) ResolveNames(ctx context.Context, makeSlug, modelSlug string) (string, string) {
	cat, err := c.GetCatalog(ctx, false)
	if err == nil && cat != nil {
		for _, mk := range cat.Makes {
			if mk.Slug == makeSlug {
				for _, m := range mk.Models {
					if m.Slug == modelSlug {
						return mk.Name, m.Name
					}
				}
				return mk.Name, titleSlug(modelSlug)
			}
		}
	}
	return titleSlug(makeSlug), titleSlug(modelSlug)
}

// SmartSearch proxies natural-language automotive queries to POST /utils/smart-search.
func (c *Client) SmartSearch(ctx context.Context, query string) (*SmartSearchResult, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return &SmartSearchResult{Success: false, Query: ""}, nil
	}
	payload, _ := json.Marshal(map[string]string{"query": q})
	raw, _, err := c.fetchBytes(ctx, http.MethodPost, "/utils/smart-search", payload, "application/json")
	if err != nil {
		return nil, err
	}
	var res SmartSearchResult
	if err := json.Unmarshal(raw, &res); err != nil {
		return nil, fmt.Errorf("parse smart-search response: %w", err)
	}
	res.Query = q
	return &res, nil
}

// GetModelHub fetches and parses /{make}/{model}.
func (c *Client) GetModelHub(ctx context.Context, makeSlug, modelSlug string, forceRefresh bool) (*ModelHub, error) {
	key := "hub:" + makeSlug + "/" + modelSlug
	v, err := c.cachedFetch(ctx, key, c.cacheTTL, forceRefresh, func(ctx context.Context) (any, error) {
		mkName, mdName := c.ResolveNames(ctx, makeSlug, modelSlug)
		raw, _, err := c.fetchBytes(ctx, http.MethodGet, fmt.Sprintf("/%s/%s", url.PathEscape(makeSlug), url.PathEscape(modelSlug)), nil, "")
		if err != nil {
			return nil, err
		}
		return ParseModelHub(raw, makeSlug, mkName, modelSlug, mdName, time.Now())
	})
	if err != nil {
		return nil, err
	}
	return v.(*ModelHub), nil
}

// GetDefects fetches and parses /{make}/{model}/defectos[/{tag}][?pag=N].
func (c *Client) GetDefects(ctx context.Context, makeSlug, modelSlug, tag string, page int, forceRefresh bool) (*DefectList, error) {
	if page < 1 {
		page = 1
	}
	path := fmt.Sprintf("/%s/%s/defectos", url.PathEscape(makeSlug), url.PathEscape(modelSlug))
	if tag != "" {
		path += "/" + url.PathEscape(tag)
	}
	if page > 1 {
		path += fmt.Sprintf("?pag=%d", page)
	}
	key := "defects:" + path
	v, err := c.cachedFetch(ctx, key, c.cacheTTL, forceRefresh, func(ctx context.Context) (any, error) {
		mkName, mdName := c.ResolveNames(ctx, makeSlug, modelSlug)
		raw, _, err := c.fetchBytes(ctx, http.MethodGet, path, nil, "")
		if err != nil {
			return nil, err
		}
		return ParseDefects(raw, makeSlug, mkName, modelSlug, mdName, tag, page, time.Now())
	})
	if err != nil {
		return nil, err
	}
	return v.(*DefectList), nil
}

// GetDefectDetail fetches and parses /{make}/{model}/defectos/{id}/{slug}.
func (c *Client) GetDefectDetail(ctx context.Context, makeSlug, modelSlug, id, slug string, forceRefresh bool) (*DefectDetail, error) {
	path := fmt.Sprintf("/%s/%s/defectos/%s/%s", url.PathEscape(makeSlug), url.PathEscape(modelSlug), url.PathEscape(id), url.PathEscape(slug))
	key := "defect-detail:" + path
	v, err := c.cachedFetch(ctx, key, c.cacheTTL, forceRefresh, func(ctx context.Context) (any, error) {
		mkName, mdName := c.ResolveNames(ctx, makeSlug, modelSlug)
		raw, _, err := c.fetchBytes(ctx, http.MethodGet, path, nil, "")
		if err != nil {
			return nil, err
		}
		return ParseDefectDetail(raw, makeSlug, mkName, modelSlug, mdName, id, slug, time.Now())
	})
	if err != nil {
		return nil, err
	}
	return v.(*DefectDetail), nil
}

// GetFuseboxIndex fetches /{make}/{model}/info/fusibles.
func (c *Client) GetFuseboxIndex(ctx context.Context, makeSlug, modelSlug string, forceRefresh bool) (*FuseboxIndex, error) {
	path := fmt.Sprintf("/%s/%s/info/fusibles", url.PathEscape(makeSlug), url.PathEscape(modelSlug))
	key := "fuse-idx:" + path
	v, err := c.cachedFetch(ctx, key, c.cacheTTL*2, forceRefresh, func(ctx context.Context) (any, error) {
		mkName, mdName := c.ResolveNames(ctx, makeSlug, modelSlug)
		raw, _, err := c.fetchBytes(ctx, http.MethodGet, path, nil, "")
		if err != nil {
			return nil, err
		}
		return ParseFuseboxIndex(raw, makeSlug, mkName, modelSlug, mdName, time.Now())
	})
	if err != nil {
		return nil, err
	}
	return v.(*FuseboxIndex), nil
}

// GetFuseboxPage fetches /{make}/{model}/info/fusibles/{year}[/{variant}].
func (c *Client) GetFuseboxPage(ctx context.Context, makeSlug, modelSlug, year, variant string, forceRefresh bool) (*FuseboxPage, error) {
	path := fmt.Sprintf("/%s/%s/info/fusibles/%s", url.PathEscape(makeSlug), url.PathEscape(modelSlug), url.PathEscape(year))
	if variant != "" {
		path += "/" + variant
	}
	key := "fuse-page:" + path
	v, err := c.cachedFetch(ctx, key, c.cacheTTL*2, forceRefresh, func(ctx context.Context) (any, error) {
		mkName, mdName := c.ResolveNames(ctx, makeSlug, modelSlug)
		raw, _, err := c.fetchBytes(ctx, http.MethodGet, path, nil, "")
		if err != nil {
			return nil, err
		}
		return ParseFuseboxPage(raw, makeSlug, mkName, modelSlug, mdName, year, variant, time.Now())
	})
	if err != nil {
		return nil, err
	}
	return v.(*FuseboxPage), nil
}

// GetWarningLights fetches /{make}/{model}/info/luces-testigo.
func (c *Client) GetWarningLights(ctx context.Context, makeSlug, modelSlug string, forceRefresh bool) (*WarningLightsPage, error) {
	path := fmt.Sprintf("/%s/%s/info/luces-testigo", url.PathEscape(makeSlug), url.PathEscape(modelSlug))
	key := "lights:" + path
	v, err := c.cachedFetch(ctx, key, c.cacheTTL*2, forceRefresh, func(ctx context.Context) (any, error) {
		mkName, mdName := c.ResolveNames(ctx, makeSlug, modelSlug)
		raw, _, err := c.fetchBytes(ctx, http.MethodGet, path, nil, "")
		if err != nil {
			return nil, err
		}
		return ParseWarningLights(raw, makeSlug, mkName, modelSlug, mdName, time.Now())
	})
	if err != nil {
		return nil, err
	}
	return v.(*WarningLightsPage), nil
}

// GetGuides fetches /{make}/{model}/guias.
func (c *Client) GetGuides(ctx context.Context, makeSlug, modelSlug string, forceRefresh bool) (*GuidesPage, error) {
	path := fmt.Sprintf("/%s/%s/guias", url.PathEscape(makeSlug), url.PathEscape(modelSlug))
	key := "guides:" + path
	v, err := c.cachedFetch(ctx, key, c.cacheTTL*2, forceRefresh, func(ctx context.Context) (any, error) {
		mkName, mdName := c.ResolveNames(ctx, makeSlug, modelSlug)
		raw, _, err := c.fetchBytes(ctx, http.MethodGet, path, nil, "")
		if err != nil {
			return nil, err
		}
		return ParseGuides(raw, makeSlug, mkName, modelSlug, mdName, time.Now())
	})
	if err != nil {
		return nil, err
	}
	return v.(*GuidesPage), nil
}

// GetGuideDetail fetches /{make}/{model}/guias/{slug}.
func (c *Client) GetGuideDetail(ctx context.Context, makeSlug, modelSlug, slug string, forceRefresh bool) (*GuideDetail, error) {
	path := fmt.Sprintf("/%s/%s/guias/%s", url.PathEscape(makeSlug), url.PathEscape(modelSlug), url.PathEscape(slug))
	key := "guide-detail:" + path
	v, err := c.cachedFetch(ctx, key, c.cacheTTL*2, forceRefresh, func(ctx context.Context) (any, error) {
		mkName, mdName := c.ResolveNames(ctx, makeSlug, modelSlug)
		raw, _, err := c.fetchBytes(ctx, http.MethodGet, path, nil, "")
		if err != nil {
			return nil, err
		}
		return ParseGuideDetail(raw, makeSlug, mkName, modelSlug, mdName, slug, time.Now())
	})
	if err != nil {
		return nil, err
	}
	return v.(*GuideDetail), nil
}

// GetManuals fetches /{make}/{model}/info/manuales or /taller-reparacion.
func (c *Client) GetManuals(ctx context.Context, makeSlug, modelSlug, kind string, forceRefresh bool) (*ManualsPage, error) {
	path := fmt.Sprintf("/%s/%s/info/manuales", url.PathEscape(makeSlug), url.PathEscape(modelSlug))
	if kind == "taller" {
		path += "/taller-reparacion"
	}
	key := "manuals:" + path
	v, err := c.cachedFetch(ctx, key, c.cacheTTL*2, forceRefresh, func(ctx context.Context) (any, error) {
		mkName, mdName := c.ResolveNames(ctx, makeSlug, modelSlug)
		raw, _, err := c.fetchBytes(ctx, http.MethodGet, path, nil, "")
		if err != nil {
			return nil, err
		}
		return ParseManuals(raw, makeSlug, mkName, modelSlug, mdName, kind, time.Now())
	})
	if err != nil {
		return nil, err
	}
	return v.(*ManualsPage), nil
}

// GetManualDetail fetches /{make}/{model}/info/manuales/{year}.
func (c *Client) GetManualDetail(ctx context.Context, makeSlug, modelSlug, year string, forceRefresh bool) (*ManualDetail, error) {
	path := fmt.Sprintf("/%s/%s/info/manuales/%s", url.PathEscape(makeSlug), url.PathEscape(modelSlug), url.PathEscape(year))
	key := "manual-detail:" + path
	v, err := c.cachedFetch(ctx, key, c.cacheTTL*2, forceRefresh, func(ctx context.Context) (any, error) {
		mkName, mdName := c.ResolveNames(ctx, makeSlug, modelSlug)
		raw, _, err := c.fetchBytes(ctx, http.MethodGet, path, nil, "")
		if err != nil {
			return nil, err
		}
		return ParseManualDetail(raw, makeSlug, mkName, modelSlug, mdName, year, time.Now())
	})
	if err != nil {
		return nil, err
	}
	return v.(*ManualDetail), nil
}

// GetReviews fetches /{make}/{model}/opiniones.
func (c *Client) GetReviews(ctx context.Context, makeSlug, modelSlug string, forceRefresh bool) (*ReviewsPage, error) {
	path := fmt.Sprintf("/%s/%s/opiniones", url.PathEscape(makeSlug), url.PathEscape(modelSlug))
	key := "reviews:" + path
	v, err := c.cachedFetch(ctx, key, c.cacheTTL, forceRefresh, func(ctx context.Context) (any, error) {
		mkName, mdName := c.ResolveNames(ctx, makeSlug, modelSlug)
		raw, _, err := c.fetchBytes(ctx, http.MethodGet, path, nil, "")
		if err != nil {
			return nil, err
		}
		return ParseReviews(raw, makeSlug, mkName, modelSlug, mdName, time.Now())
	})
	if err != nil {
		return nil, err
	}
	return v.(*ReviewsPage), nil
}

// GetCompare fetches /{make1}/{model1}/comparar/{make2}/{model2}.
func (c *Client) GetCompare(ctx context.Context, make1, model1, make2, model2 string, forceRefresh bool) (*ComparePage, error) {
	path := fmt.Sprintf("/%s/%s/comparar/%s/%s", url.PathEscape(make1), url.PathEscape(model1), url.PathEscape(make2), url.PathEscape(model2))
	key := "compare:" + path
	v, err := c.cachedFetch(ctx, key, c.cacheTTL*2, forceRefresh, func(ctx context.Context) (any, error) {
		mk1, md1 := c.ResolveNames(ctx, make1, model1)
		mk2, md2 := c.ResolveNames(ctx, make2, model2)
		raw, _, err := c.fetchBytes(ctx, http.MethodGet, path, nil, "")
		if err != nil {
			return nil, err
		}
		return ParseCompare(raw, make1, mk1, model1, md1, make2, mk2, model2, md2, time.Now())
	})
	if err != nil {
		return nil, err
	}
	return v.(*ComparePage), nil
}

// SearchCatalog filters makes/models in memory by text query, make slug, and powertrain.
func SearchCatalog(cat *Catalog, query, makeFilter, powertrain string, limit int) []ModelRef {
	if cat == nil {
		return nil
	}
	q := strings.ToLower(strings.TrimSpace(query))
	mkF := strings.ToLower(strings.TrimSpace(makeFilter))
	ptF := strings.ToUpper(strings.TrimSpace(powertrain))
	if limit <= 0 {
		limit = 36
	}
	out := make([]ModelRef, 0, min(limit, 64))
	for _, mk := range cat.Makes {
		if mkF != "" && mk.Slug != mkF {
			continue
		}
		for _, m := range mk.Models {
			if ptF != "" && strings.ToUpper(m.Powertrain) != ptF {
				continue
			}
			if q != "" {
				hay := strings.ToLower(mk.Name + " " + m.Name + " " + m.Powertrain)
				match := true
				for _, tok := range strings.Fields(q) {
					if !strings.Contains(hay, tok) {
						match = false
						break
					}
				}
				if !match {
					continue
				}
			}
			out = append(out, m)
			if len(out) >= limit {
				return out
			}
		}
	}
	return out
}
