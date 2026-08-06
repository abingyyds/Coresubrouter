package constant

import "testing"

func TestEffectiveMaxRequestBodyMB(t *testing.T) {
	old := MaxRequestBodyMB
	t.Cleanup(func() {
		MaxRequestBodyMB = old
	})

	tests := []struct {
		name       string
		configured int
		want       int
	}{
		{name: "positive", configured: 256, want: 256},
		{name: "zero", configured: 0, want: DefaultMaxRequestBodyMB},
		{name: "negative", configured: -1, want: DefaultMaxRequestBodyMB},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			MaxRequestBodyMB = tt.configured
			if got := EffectiveMaxRequestBodyMB(); got != tt.want {
				t.Fatalf("EffectiveMaxRequestBodyMB() = %d, want %d", got, tt.want)
			}
		})
	}
}
