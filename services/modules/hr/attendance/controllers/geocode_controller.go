package controllers

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	corecontrollers "atlas-erp/services/core/controllers"
	"atlas-erp/services/core/middlewares"

	"github.com/google/uuid"
)

type geocodePlaceRequest struct {
	Query string `json:"query"`
}

type geocodePlaceResponse struct {
	Latitude    float64 `json:"latitude"`
	Longitude   float64 `json:"longitude"`
	DisplayName string  `json:"display_name"`
}

type nominatimHit struct {
	Lat         string `json:"lat"`
	Lon         string `json:"lon"`
	DisplayName string `json:"display_name"`
}

// GeocodePlace resolves a human place name to coordinates (server-side proxy to OpenStreetMap Nominatim).
// Honors Nominatim usage policy: low volume HR admin use only; identifiable User-Agent.
func (c Construct) GeocodePlace(w http.ResponseWriter, r *http.Request) {
	if !middlewares.TenantHRStaffFromClaims(middlewares.GetUserClaims(r)) {
		corecontrollers.WriteError(w, http.StatusForbidden, "HR or tenant administrator access required")
		return
	}
	tenantID := middlewares.GetTenantID(r)
	if tenantID == uuid.Nil {
		corecontrollers.WriteError(w, http.StatusBadRequest, "tenant context missing")
		return
	}

	var req geocodePlaceRequest
	if !corecontrollers.DecodeJSON(r, &req) {
		corecontrollers.WriteError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	q := strings.TrimSpace(req.Query)
	if q == "" {
		corecontrollers.WriteError(w, http.StatusBadRequest, "query is required")
		return
	}
	if len(q) > 200 {
		corecontrollers.WriteError(w, http.StatusBadRequest, "query is too long")
		return
	}

	values := url.Values{}
	values.Set("q", q)
	values.Set("format", "json")
	values.Set("limit", "3")

	u := "https://nominatim.openstreetmap.org/search?" + values.Encode()

	httpClient := &http.Client{Timeout: 12 * time.Second}
	httpReq, err := http.NewRequestWithContext(r.Context(), http.MethodGet, u, nil)
	if err != nil {
		corecontrollers.WriteError(w, http.StatusInternalServerError, "could not prepare geocode request")
		return
	}
	// Provide a reachable contact or policy URL when deploying heavy use; satisfies Nominatim identifiable UA guidance.
	httpReq.Header.Set("User-Agent", "AtlasERP-HRGeocode/1.0 (+https://operations.osmfoundation.org/policies/nominatim/)")

	resp, err := httpClient.Do(httpReq)
	if err != nil {
		corecontrollers.WriteError(w, http.StatusBadGateway, "geocoding service unreachable")
		return
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
	if err != nil {
		corecontrollers.WriteError(w, http.StatusBadGateway, "geocoding response could not be read")
		return
	}
	if resp.StatusCode >= 400 {
		corecontrollers.WriteError(w, http.StatusBadGateway, fmt.Sprintf("geocoding upstream returned %d", resp.StatusCode))
		return
	}

	var hits []nominatimHit
	if err := json.Unmarshal(body, &hits); err != nil {
		corecontrollers.WriteError(w, http.StatusBadGateway, "unexpected geocoder response shape")
		return
	}
	if len(hits) == 0 {
		corecontrollers.WriteError(w, http.StatusNotFound, "no matching place found — try a more specific street, city, or landmark")
		return
	}
	h := hits[0]
	lat, err1 := strconv.ParseFloat(strings.TrimSpace(h.Lat), 64)
	lon, err2 := strconv.ParseFloat(strings.TrimSpace(h.Lon), 64)
	if err1 != nil || err2 != nil {
		corecontrollers.WriteError(w, http.StatusBadGateway, "could not parse coordinates from geocoder")
		return
	}
	if lat < -90 || lat > 90 || lon < -180 || lon > 180 {
		corecontrollers.WriteError(w, http.StatusBadGateway, "coordinates out of range")
		return
	}

	_ = tenantID // reserved for audit / rate quotas later

	out := geocodePlaceResponse{
		Latitude:    lat,
		Longitude:   lon,
		DisplayName: strings.TrimSpace(h.DisplayName),
	}
	corecontrollers.WriteJSON(w, http.StatusOK, out)
}
