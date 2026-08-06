package aws

import "testing"

func TestClaudeOpus5BedrockModelMapping(t *testing.T) {
	const model = "claude-opus-5"
	const want = "anthropic.claude-opus-5"

	if got := getAwsModelID(model); got != want {
		t.Fatalf("getAwsModelID(%q) = %q, want %q", model, got, want)
	}
	for _, region := range []string{"us", "eu"} {
		if !awsModelCanCrossRegion(want, region) {
			t.Fatalf("expected %s to support the %s cross-region profile", want, region)
		}
	}
	if awsModelCanCrossRegion(want, "ap") {
		t.Fatal("Opus 5 does not expose the generic apac cross-region profile")
	}
}
