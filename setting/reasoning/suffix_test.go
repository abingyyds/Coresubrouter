package reasoning

import "testing"

func TestParseDeepSeekV4ThinkingSuffix(t *testing.T) {
	tests := []struct {
		model        string
		wantBase     string
		wantThinking string
		wantEffort   string
		wantOK       bool
	}{
		{
			model:        "deepseek-v4-flash-none",
			wantBase:     "deepseek-v4-flash",
			wantThinking: "disabled",
			wantOK:       true,
		},
		{
			model:        "deepseek-v4-pro-max",
			wantBase:     "deepseek-v4-pro",
			wantThinking: "enabled",
			wantEffort:   "max",
			wantOK:       true,
		},
		{
			model:    "deepseek-reasoner-max",
			wantBase: "deepseek-reasoner-max",
			wantOK:   false,
		},
	}

	for _, tt := range tests {
		base, thinking, effort, ok := ParseDeepSeekV4ThinkingSuffix(tt.model)
		if base != tt.wantBase || thinking != tt.wantThinking || effort != tt.wantEffort || ok != tt.wantOK {
			t.Fatalf("%s: got base=%q thinking=%q effort=%q ok=%v", tt.model, base, thinking, effort, ok)
		}
	}
}
