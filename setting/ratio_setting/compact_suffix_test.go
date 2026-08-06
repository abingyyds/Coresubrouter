package ratio_setting

import (
	"reflect"
	"testing"
)

func TestWithCompactModelVariantsDeduplicatesModels(t *testing.T) {
	models := WithCompactModelVariants([]string{"gpt-5.4", "gpt-5.4", "gpt-5.4-openai-compact"})
	want := []string{"gpt-5.4", "gpt-5.4-openai-compact"}
	if !reflect.DeepEqual(models, want) {
		t.Fatalf("models = %v, want %v", models, want)
	}
}
