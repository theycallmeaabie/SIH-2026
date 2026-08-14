package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildRoutesFromOverpass_ExtractsOrderedStops(t *testing.T) {
	resp := overpassResponse{Elements: []overpassElement{
		{Type: "node", ID: 1, Lat: 30.70, Lon: 76.70, Tags: map[string]string{"name": "Sector 17"}},
		{Type: "node", ID: 2, Lat: 30.75, Lon: 76.75, Tags: map[string]string{"name": "PGI"}},
		{
			Type: "relation", ID: 100, Tags: map[string]string{"route": "bus", "name": "Route 24"},
			Members: []overpassMember{
				{Type: "node", Ref: 1, Role: "stop"},
				{Type: "way", Ref: 500, Role: ""},
				{Type: "node", Ref: 2, Role: "platform"},
			},
		},
	}}

	routes := buildRoutesFromOverpass(resp)

	require.Len(t, routes, 1)
	assert.Equal(t, "osm-100", routes[0].ID)
	assert.Equal(t, "Route 24", routes[0].Name)
	require.Len(t, routes[0].Stops, 2)
	assert.Equal(t, "Sector 17", routes[0].Stops[0].Name)
	assert.Equal(t, 0, routes[0].Stops[0].Seq)
	assert.Equal(t, "PGI", routes[0].Stops[1].Name)
	assert.Equal(t, 1, routes[0].Stops[1].Seq)
}

func TestBuildRoutesFromOverpass_SkipsRoutesWithFewerThanTwoStops(t *testing.T) {
	resp := overpassResponse{Elements: []overpassElement{
		{Type: "node", ID: 1, Lat: 30.70, Lon: 76.70, Tags: map[string]string{"name": "Sector 17"}},
		{
			Type: "relation", ID: 101, Tags: map[string]string{"route": "bus", "name": "Short Route"},
			Members: []overpassMember{{Type: "node", Ref: 1, Role: "stop"}},
		},
	}}

	assert.Empty(t, buildRoutesFromOverpass(resp))
}

func TestBuildRoutesFromOverpass_IgnoresNonBusRelations(t *testing.T) {
	resp := overpassResponse{Elements: []overpassElement{
		{Type: "relation", ID: 102, Tags: map[string]string{"route": "train"}},
	}}

	assert.Empty(t, buildRoutesFromOverpass(resp))
}

func TestBuildRoutesFromOverpass_FallsBackToGeneratedNames(t *testing.T) {
	resp := overpassResponse{Elements: []overpassElement{
		{Type: "node", ID: 1, Lat: 30.70, Lon: 76.70, Tags: map[string]string{}},
		{Type: "node", ID: 2, Lat: 30.75, Lon: 76.75, Tags: map[string]string{}},
		{
			Type: "relation", ID: 103, Tags: map[string]string{"route": "bus"},
			Members: []overpassMember{
				{Type: "node", Ref: 1, Role: "stop"},
				{Type: "node", Ref: 2, Role: "stop"},
			},
		},
	}}

	routes := buildRoutesFromOverpass(resp)

	require.Len(t, routes, 1)
	assert.Equal(t, "Route 103", routes[0].Name)
	assert.Equal(t, "Stop 1", routes[0].Stops[0].Name)
	assert.Equal(t, "Stop 2", routes[0].Stops[1].Name)
}

func TestBuildRoutesFromOverpass_FallsBackToWayGeometryWhenNoStopMembers(t *testing.T) {
	// Matches real Chandigarh OSM data: a route relation whose only members
	// are ways (the road path), with no stop/platform node members at all.
	resp := overpassResponse{Elements: []overpassElement{
		{Type: "node", ID: 1, Lat: 30.700, Lon: 76.700},
		{Type: "node", ID: 2, Lat: 30.701, Lon: 76.701},
		{Type: "node", ID: 3, Lat: 30.702, Lon: 76.702},
		{Type: "node", ID: 4, Lat: 30.703, Lon: 76.703},
		{Type: "way", ID: 500, Nodes: []int64{1, 2, 3}},
		{Type: "way", ID: 501, Nodes: []int64{3, 4}}, // shares node 3 with way 500's end
		{
			Type: "relation", ID: 200, Tags: map[string]string{"route": "bus", "name": "Route 9"},
			Members: []overpassMember{
				{Type: "way", Ref: 500, Role: ""},
				{Type: "way", Ref: 501, Role: ""},
			},
		},
	}}

	routes := buildRoutesFromOverpass(resp)

	require.Len(t, routes, 1)
	assert.Equal(t, "osm-200", routes[0].ID)
	require.GreaterOrEqual(t, len(routes[0].Stops), 2)
	assert.Equal(t, 30.700, routes[0].Stops[0].Lat, "first sampled stop is the route's actual start")
	last := routes[0].Stops[len(routes[0].Stops)-1]
	assert.Equal(t, 30.703, last.Lat, "last stop is the route's actual end, not wherever the stride landed")
}

func TestBuildRoutesFromOverpass_WayOnlyRouteWithSinglePointIsSkipped(t *testing.T) {
	resp := overpassResponse{Elements: []overpassElement{
		{Type: "node", ID: 1, Lat: 30.700, Lon: 76.700},
		{Type: "way", ID: 500, Nodes: []int64{1}},
		{
			Type: "relation", ID: 201, Tags: map[string]string{"route": "bus", "name": "Too Short"},
			Members: []overpassMember{{Type: "way", Ref: 500, Role: ""}},
		},
	}}

	assert.Empty(t, buildRoutesFromOverpass(resp))
}

func TestBuildRoutesFromOverpass_DeduplicatesRepeatedStopMembers(t *testing.T) {
	resp := overpassResponse{Elements: []overpassElement{
		{Type: "node", ID: 1, Lat: 30.70, Lon: 76.70, Tags: map[string]string{"name": "A"}},
		{Type: "node", ID: 2, Lat: 30.75, Lon: 76.75, Tags: map[string]string{"name": "B"}},
		{
			Type: "relation", ID: 104, Tags: map[string]string{"route": "bus", "name": "R"},
			Members: []overpassMember{
				{Type: "node", Ref: 1, Role: "stop_entry_only"},
				{Type: "node", Ref: 1, Role: "stop_exit_only"},
				{Type: "node", Ref: 2, Role: "stop"},
			},
		},
	}}

	routes := buildRoutesFromOverpass(resp)

	require.Len(t, routes, 1)
	require.Len(t, routes[0].Stops, 2, "the repeated node-1 member must not produce a duplicate stop")
}
