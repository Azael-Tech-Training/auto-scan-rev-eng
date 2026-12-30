package web

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"autos-scan-rev-eng/internal/upstream"
)

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":   "ok",
		"service":  "autos-scan-rev-eng",
		"upstream": s.client.BaseURL(),
		"time":     time.Now().UTC().Format(time.RFC3339),
	})
}

func (s *Server) handleAPICatalog(w http.ResponseWriter, r *http.Request) {
	cat, err := s.client.GetCatalog(r.Context(), forceRefresh(r))
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error()})
		return
	}
	q := r.URL.Query().Get("q")
	mk := r.URL.Query().Get("make")
	pt := r.URL.Query().Get("powertrain")
	if q != "" || mk != "" || pt != "" {
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		if limit <= 0 {
			limit = 50
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"version": cat.Version,
			"query":   q,
			"models":  upstream.SearchCatalog(cat, q, mk, pt, limit),
		})
		return
	}
	writeJSON(w, http.StatusOK, cat)
}

func (s *Server) handleAPISmartSearch(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Query string `json:"query"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid json body"})
		return
	}
	res, err := s.client.SmartSearch(r.Context(), body.Query)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleAPIModelHub(w http.ResponseWriter, r *http.Request) {
	hub, err := s.client.GetModelHub(r.Context(), r.PathValue("make"), r.PathValue("model"), forceRefresh(r))
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, hub)
}

func (s *Server) handleAPIDefects(w http.ResponseWriter, r *http.Request) {
	page, _ := strconv.Atoi(r.URL.Query().Get("pag"))
	list, err := s.client.GetDefects(r.Context(), r.PathValue("make"), r.PathValue("model"), r.URL.Query().Get("tag"), page, forceRefresh(r))
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) handleAPIFuseboxIndex(w http.ResponseWriter, r *http.Request) {
	idx, err := s.client.GetFuseboxIndex(r.Context(), r.PathValue("make"), r.PathValue("model"), forceRefresh(r))
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, idx)
}

func (s *Server) handleAPIFuseboxYear(w http.ResponseWriter, r *http.Request) {
	fp, err := s.client.GetFuseboxPage(r.Context(), r.PathValue("make"), r.PathValue("model"), r.PathValue("year"), r.URL.Query().Get("variant"), forceRefresh(r))
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, fp)
}

func (s *Server) handleAPIWarningLights(w http.ResponseWriter, r *http.Request) {
	lp, err := s.client.GetWarningLights(r.Context(), r.PathValue("make"), r.PathValue("model"), forceRefresh(r))
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, lp)
}

func (s *Server) handleAPIGuides(w http.ResponseWriter, r *http.Request) {
	gp, err := s.client.GetGuides(r.Context(), r.PathValue("make"), r.PathValue("model"), forceRefresh(r))
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, gp)
}

func (s *Server) handleAPIManuals(w http.ResponseWriter, r *http.Request) {
	kind := r.URL.Query().Get("kind")
	mp, err := s.client.GetManuals(r.Context(), r.PathValue("make"), r.PathValue("model"), kind, forceRefresh(r))
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, mp)
}

func (s *Server) handleAPIReviews(w http.ResponseWriter, r *http.Request) {
	rp, err := s.client.GetReviews(r.Context(), r.PathValue("make"), r.PathValue("model"), forceRefresh(r))
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, rp)
}

func (s *Server) handleAPICompare(w http.ResponseWriter, r *http.Request) {
	cp, err := s.client.GetCompare(r.Context(), r.PathValue("make"), r.PathValue("model"), r.PathValue("make2"), r.PathValue("model2"), forceRefresh(r))
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, cp)
}
