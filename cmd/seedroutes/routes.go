package main

import "fmt"

type overpassResponse struct {
	Elements []overpassElement `json:"elements"`
}

type overpassElement struct {
	Type    string            `json:"type"`
	ID      int64             `json:"id"`
	Lat     float64           `json:"lat"`
	Lon     float64           `json:"lon"`
	Tags    map[string]string `json:"tags"`
	Members []overpassMember  `json:"members"`
	Nodes   []int64           `json:"nodes"`
}

type overpassMember struct {
	Type string `json:"type"`
	Ref  int64  `json:"ref"`
	Role string `json:"role"`
}

type seedStop struct {
	Seq  int
	Name string
	Lat  float64
	Lon  float64
}

type seedRoute struct {
	ID    string
	Name  string
	Stops []seedStop
}

func isStopRole(role string) bool {
	switch role {
	case "stop", "stop_entry_only", "stop_exit_only", "platform", "platform_entry_only", "platform_exit_only":
		return true
	default:
		return false
	}
}

// buildRoutesFromOverpass extracts bus routes and their ordered stops from a
// raw Overpass response. Only relations tagged route=bus are considered;
// routes with fewer than two resolvable stops are skipped as too sparse to
// be useful to a rider.
//
// Stops are taken from explicit stop/platform node members when present
// (PTv2-style mapping). Many real-world relations — including Chandigarh's,
// as mapped on OpenStreetMap — only encode the route as a sequence of ways
// with no stop members at all (older PTv1-style mapping); for those,
// stopsFromWayGeometry samples points along the actual road geometry so the
// route still has a real, road-following stop sequence.
func buildRoutesFromOverpass(resp overpassResponse) []seedRoute {
	nodes := make(map[int64]overpassElement)
	ways := make(map[int64]overpassElement)
	var relations []overpassElement
	for _, el := range resp.Elements {
		switch el.Type {
		case "node":
			nodes[el.ID] = el
		case "way":
			ways[el.ID] = el
		case "relation":
			if el.Tags["route"] == "bus" {
				relations = append(relations, el)
			}
		}
	}

	var routes []seedRoute
	for _, rel := range relations {
		stops := stopsFromMemberRoles(rel, nodes)
		if len(stops) < 2 {
			stops = stopsFromWayGeometry(rel, ways, nodes)
		}
		if len(stops) < 2 {
			continue
		}
		name := rel.Tags["name"]
		if name == "" {
			name = fmt.Sprintf("Route %d", rel.ID)
		}
		routes = append(routes, seedRoute{ID: fmt.Sprintf("osm-%d", rel.ID), Name: name, Stops: stops})
	}
	return routes
}

// stopsFromMemberRoles extracts stops from a relation's explicitly
// stop/platform-tagged node members, in member order.
func stopsFromMemberRoles(rel overpassElement, nodes map[int64]overpassElement) []seedStop {
	var stops []seedStop
	seen := make(map[int64]bool)
	for _, m := range rel.Members {
		if m.Type != "node" || !isStopRole(m.Role) || seen[m.Ref] {
			continue
		}
		node, ok := nodes[m.Ref]
		if !ok {
			continue
		}
		seen[m.Ref] = true
		name := node.Tags["name"]
		if name == "" {
			name = fmt.Sprintf("Stop %d", len(stops)+1)
		}
		stops = append(stops, seedStop{Seq: len(stops), Name: name, Lat: node.Lat, Lon: node.Lon})
	}
	return stops
}

// stopsForRouteSampling caps how many sampled points a way-geometry
// fallback route produces, keeping the rider's stop list readable.
const stopsForRouteSampling = 10

// stopsFromWayGeometry builds a road-following stop sequence for a relation
// that has no usable stop members: it concatenates the node sequence of the
// relation's member ways, in member order, and samples evenly along it.
// Stop names are generic ("Stop N") since the source data carries no name
// for these points — only their position is real.
func stopsFromWayGeometry(rel overpassElement, ways map[int64]overpassElement, nodes map[int64]overpassElement) []seedStop {
	var path []int64
	for _, m := range rel.Members {
		if m.Type != "way" {
			continue
		}
		way, ok := ways[m.Ref]
		if !ok {
			continue
		}
		for _, nodeID := range way.Nodes {
			if len(path) > 0 && path[len(path)-1] == nodeID {
				continue // skip the shared endpoint where consecutive ways join
			}
			path = append(path, nodeID)
		}
	}
	if len(path) < 2 {
		return nil
	}

	stride := len(path) / stopsForRouteSampling
	if stride < 1 {
		stride = 1
	}

	var stops []seedStop
	for i := 0; i < len(path); i += stride {
		node, ok := nodes[path[i]]
		if !ok {
			continue
		}
		stops = append(stops, seedStop{Seq: len(stops), Name: fmt.Sprintf("Stop %d", len(stops)+1), Lat: node.Lat, Lon: node.Lon})
	}
	// Always include the final point so the route's last stop is its actual end, not wherever the stride landed.
	last, ok := nodes[path[len(path)-1]]
	if ok && (len(stops) == 0 || stops[len(stops)-1].Lat != last.Lat || stops[len(stops)-1].Lon != last.Lon) {
		stops = append(stops, seedStop{Seq: len(stops), Name: fmt.Sprintf("Stop %d", len(stops)+1), Lat: last.Lat, Lon: last.Lon})
	}
	return stops
}
