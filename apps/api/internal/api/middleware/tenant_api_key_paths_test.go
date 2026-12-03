package middleware

import "testing"

// The device management routes are user routes: a dashboard session *or* an API
// key, the same as every other tenant surface. Classifying the prefix public made
// cookieAuth answer "session cookie required" before the API-key middleware was
// consulted, which is exactly what a CLI client must not get.
func TestDeviceManagementPathsAreTenant(t *testing.T) {
	for _, path := range []string{
		"/v1/device/d-1/docker",
		"/v1/device/d-1/command",
		"/v1/device/d-1/connection-status",
		"/v1/device/count",
	} {
		if !IsTenantPath(path) {
			t.Errorf("%s must be tenant (session or API key), got %v", path, ClassifyPath(path))
		}
	}
}

func TestDevicePublicPathsStayPublic(t *testing.T) {
	// The registration inbox is matched exactly, before the /v1/device/ prefix.
	if !IsPublicPath("/v1/device/inbox") {
		t.Errorf("/v1/device/inbox must stay public, got %v", ClassifyPath("/v1/device/inbox"))
	}
}
