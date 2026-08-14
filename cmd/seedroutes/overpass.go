package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const overpassURL = "https://overpass-api.de/api/interpreter"

// fetchOverpassBusRoutes fetches every route=bus relation within city's
// administrative boundary, along with the tags of every node they
// reference (so stop names/coordinates are available without a second
// round trip).
func fetchOverpassBusRoutes(ctx context.Context, city string) (overpassResponse, error) {
	query := fmt.Sprintf(`[out:json][timeout:60];
area["name"="%s"]["boundary"="administrative"]->.a;
relation["route"="bus"](area.a);
out body;
>;
out body qt;`, city)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, overpassURL, strings.NewReader("data="+url.QueryEscape(query)))
	if err != nil {
		return overpassResponse{}, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "*/*")
	req.Header.Set("User-Agent", "transitpulse-seedroutes/1.0 (+https://github.com/transitpulse/backend)")

	client := &http.Client{Timeout: 90 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return overpassResponse{}, fmt.Errorf("overpass request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return overpassResponse{}, fmt.Errorf("overpass returned %d: %s", resp.StatusCode, string(body))
	}

	var out overpassResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return overpassResponse{}, fmt.Errorf("decode overpass response: %w", err)
	}
	return out, nil
}
