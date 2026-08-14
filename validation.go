package main

import "regexp"

// vehicleIDPattern matches the allowed shape for a vehicle_id: alphanumerics
// plus '.', '_', '-'. Max length is enforced separately.
var vehicleIDPattern = regexp.MustCompile(`^[a-zA-Z0-9._-]+$`)

const maxVehicleIDLength = 50

func isValidVehicleID(id string) bool {
	return id != "" && len(id) <= maxVehicleIDLength && vehicleIDPattern.MatchString(id)
}
