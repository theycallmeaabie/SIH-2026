package main

import (
	"log/slog"
	"net/http"
)

// handleListRoutes returns all known routes. Public: no authentication.
func handleListRoutes(store RouteLister) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		routes, err := store.ListRoutes(r.Context())
		if err != nil {
			slog.Error("failed to list routes", "error", err)
			writeError(w, http.StatusInternalServerError, "internal server error")
			return
		}
		if routes == nil {
			routes = []RouteResponse{}
		}
		writeJSON(w, http.StatusOK, routes)
	}
}

// handleListRouteStops returns a route's stops in order. Public: no authentication.
func handleListRouteStops(store StopLister) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		routeID := r.PathValue("id")
		stops, err := store.ListStopsByRoute(r.Context(), routeID)
		if err != nil {
			slog.Error("failed to list stops", "route_id", routeID, "error", err)
			writeError(w, http.StatusInternalServerError, "internal server error")
			return
		}
		if stops == nil {
			stops = []StopResponse{}
		}
		writeJSON(w, http.StatusOK, stops)
	}
}
