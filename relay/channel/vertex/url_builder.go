package vertex

import (
	"fmt"
	"strings"
)

const (
	DefaultAPIVersion = "v1"
	PublisherGoogle   = "google"
)

func normalizeVertexBaseURL(baseURL string) string {
	return strings.TrimRight(strings.TrimSpace(baseURL), "/")
}

func normalizeVertexRegion(region string) string {
	if region = strings.TrimSpace(region); region == "" {
		return "global"
	}
	return region
}

func appendVertexAPIVersion(baseURL, version string) string {
	version = strings.Trim(strings.TrimSpace(version), "/")
	if version == "" || strings.HasSuffix(baseURL, "/"+version) {
		return baseURL
	}
	return baseURL + "/" + version
}

func BuildAPIBaseURL(baseURL, version, projectID, region string) string {
	if normalized := normalizeVertexBaseURL(baseURL); normalized != "" {
		normalized = appendVertexAPIVersion(normalized, version)
		region = normalizeVertexRegion(region)
		if projectID != "" {
			return fmt.Sprintf("%s/projects/%s/locations/%s", normalized, projectID, region)
		}
		return normalized
	}
	region = normalizeVertexRegion(region)
	if region == "global" {
		return fmt.Sprintf("https://aiplatform.googleapis.com/%s/projects/%s/locations/global", version, projectID)
	}
	return fmt.Sprintf("https://%s-aiplatform.googleapis.com/%s/projects/%s/locations/%s", region, version, projectID, region)
}

func BuildGoogleModelURL(baseURL, version, projectID, region, modelName, action string) string {
	return fmt.Sprintf("%s/publishers/%s/models/%s:%s", BuildAPIBaseURL(baseURL, version, projectID, region), PublisherGoogle, modelName, action)
}
