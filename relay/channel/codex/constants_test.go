package codex

import (
	"slices"
	"testing"

	"github.com/abingyyds/Coresubrouter/setting/ratio_setting"
)

func TestModelListIncludesAutoReviewWithoutCompactVariant(t *testing.T) {
	if !slices.Contains(ModelList, "codex-auto-review") {
		t.Fatal("codex-auto-review is missing from Codex model list")
	}
	compactAutoReview := ratio_setting.WithCompactModelSuffix("codex-auto-review")
	if slices.Contains(ModelList, compactAutoReview) {
		t.Fatalf("unexpected compact auto-review model %q", compactAutoReview)
	}
	if !slices.Contains(ModelList, ratio_setting.WithCompactModelSuffix("gpt-5.4")) {
		t.Fatal("gpt-5.4 compact variant is missing")
	}
}
