package constant

import "testing"

func TestPath2RelayModeFalRoutes(t *testing.T) {
	tests := map[string]int{
		"/v1/fal/queue":                  RelayModeFalQueue,
		"/v1/fal/requests/task-1":        RelayModeFalFetch,
		"/v1/fal/requests/task-1/status": RelayModeFalFetch,
		"/v1/fal/requests/task-1/cancel": RelayModeFalFetch,
	}
	for path, want := range tests {
		if got := Path2RelayMode(path); got != want {
			t.Fatalf("Path2RelayMode(%q) = %d, want %d", path, got, want)
		}
	}
}
