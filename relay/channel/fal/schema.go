package fal

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/abingyyds/Coresubrouter/service"
)

type ModelBillingDefaults struct {
	Loaded              bool
	DurationSeconds     float64
	HasDuration         bool
	DurationRequired    bool
	OutputCount         float64
	HasOutputCount      bool
	OutputCountRequired bool
	ImageSize           string
	HasImageSize        bool
	ImageSizeRequired   bool
}

func FetchBillingDefaultsBatch(ctx context.Context, endpointIDs []string) (map[string]ModelBillingDefaults, map[string]error) {
	client, err := service.NewDownloadHTTPClient(30 * time.Second)
	if err != nil {
		return nil, map[string]error{"*": err}
	}
	defaults := make(map[string]ModelBillingDefaults, len(endpointIDs))
	errorsByEndpoint := make(map[string]error)
	jobs := make(chan string)
	var mutex sync.Mutex
	var workers sync.WaitGroup
	workerCount := 6
	if len(endpointIDs) < workerCount {
		workerCount = len(endpointIDs)
	}
	for i := 0; i < workerCount; i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for endpointID := range jobs {
				value, fetchErr := fetchBillingDefaults(ctx, client, QueueOpenAPIURL, endpointID)
				mutex.Lock()
				if fetchErr != nil {
					errorsByEndpoint[endpointID] = fetchErr
				} else {
					defaults[endpointID] = value
				}
				mutex.Unlock()
			}
		}()
	}
	for _, endpointID := range endpointIDs {
		endpointID = strings.TrimSpace(endpointID)
		if endpointID == "" {
			continue
		}
		select {
		case <-ctx.Done():
			close(jobs)
			workers.Wait()
			errorsByEndpoint[endpointID] = ctx.Err()
			return defaults, errorsByEndpoint
		case jobs <- endpointID:
		}
	}
	close(jobs)
	workers.Wait()
	return defaults, errorsByEndpoint
}

func fetchBillingDefaults(ctx context.Context, client *http.Client, endpoint string, endpointID string) (ModelBillingDefaults, error) {
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return ModelBillingDefaults{}, err
	}
	query := parsed.Query()
	query.Set("endpoint_id", strings.TrimSpace(endpointID))
	parsed.RawQuery = query.Encode()
	var document map[string]any
	if err := getPlatformJSON(ctx, client, parsed.String(), "", &document); err != nil {
		return ModelBillingDefaults{}, fmt.Errorf("fetch fal.ai schema for %s: %w", endpointID, err)
	}
	root := openAPIRequestSchema(document)
	if root == nil {
		return ModelBillingDefaults{}, fmt.Errorf("fal.ai schema for %s has no JSON request body", endpointID)
	}
	root = resolveOpenAPISchema(document, root, map[string]bool{})
	if root == nil {
		return ModelBillingDefaults{}, fmt.Errorf("fal.ai schema for %s has an invalid request schema", endpointID)
	}
	required := schemaRequiredFields(root)
	result := ModelBillingDefaults{Loaded: true}
	if value, name, ok := schemaPropertyDefault(document, root, []string{"seconds", "duration", "duration_seconds"}); ok {
		if parsedValue, parseErr := positiveSchemaFloat(value); parseErr == nil {
			result.DurationSeconds = parsedValue
			result.HasDuration = true
		}
		result.DurationRequired = required[name]
	} else {
		result.DurationRequired = schemaHasRequiredField(required, []string{"seconds", "duration", "duration_seconds"})
	}
	if value, name, ok := schemaPropertyDefault(document, root, []string{"num_images", "n", "num_videos", "num_audios", "num_outputs"}); ok {
		if parsedValue, parseErr := positiveSchemaFloat(value); parseErr == nil {
			result.OutputCount = parsedValue
			result.HasOutputCount = true
		}
		result.OutputCountRequired = required[name]
	} else {
		result.OutputCountRequired = schemaHasRequiredField(required, []string{"num_images", "n", "num_videos", "num_audios", "num_outputs"})
	}
	if value, name, ok := schemaPropertyDefault(document, root, []string{"image_size", "size", "resolution"}); ok {
		if text, valueOK := value.(string); valueOK && strings.TrimSpace(text) != "" {
			result.ImageSize = strings.TrimSpace(text)
			result.HasImageSize = true
		}
		result.ImageSizeRequired = required[name]
	} else {
		result.ImageSizeRequired = schemaHasRequiredField(required, []string{"image_size", "size", "resolution"})
	}
	return result, nil
}

func openAPIRequestSchema(document map[string]any) map[string]any {
	paths, _ := document["paths"].(map[string]any)
	for _, rawPath := range paths {
		path, _ := rawPath.(map[string]any)
		post, _ := path["post"].(map[string]any)
		requestBody, _ := post["requestBody"].(map[string]any)
		content, _ := requestBody["content"].(map[string]any)
		media, _ := content["application/json"].(map[string]any)
		if schema, ok := media["schema"].(map[string]any); ok {
			return schema
		}
	}
	return nil
}

func resolveOpenAPISchema(document map[string]any, schema map[string]any, visited map[string]bool) map[string]any {
	if schema == nil {
		return nil
	}
	if reference, _ := schema["$ref"].(string); reference != "" {
		if visited[reference] {
			return nil
		}
		visited[reference] = true
		const prefix = "#/components/schemas/"
		if !strings.HasPrefix(reference, prefix) {
			return nil
		}
		components, _ := document["components"].(map[string]any)
		schemas, _ := components["schemas"].(map[string]any)
		resolved, _ := schemas[strings.TrimPrefix(reference, prefix)].(map[string]any)
		return resolveOpenAPISchema(document, resolved, visited)
	}
	for _, combination := range []string{"allOf", "oneOf", "anyOf"} {
		items, _ := schema[combination].([]any)
		for _, raw := range items {
			candidate, _ := raw.(map[string]any)
			resolved := resolveOpenAPISchema(document, candidate, visited)
			if resolved != nil {
				if _, ok := resolved["properties"]; ok {
					return resolved
				}
			}
		}
	}
	return schema
}

func schemaRequiredFields(schema map[string]any) map[string]bool {
	result := make(map[string]bool)
	values, _ := schema["required"].([]any)
	for _, raw := range values {
		if value, ok := raw.(string); ok {
			result[value] = true
		}
	}
	return result
}

func schemaPropertyDefault(document map[string]any, schema map[string]any, names []string) (any, string, bool) {
	properties, _ := schema["properties"].(map[string]any)
	for _, name := range names {
		raw, ok := properties[name]
		if !ok {
			continue
		}
		property, _ := raw.(map[string]any)
		property = resolveOpenAPISchema(document, property, map[string]bool{})
		if property == nil {
			continue
		}
		if value, exists := property["default"]; exists {
			return value, name, true
		}
		for _, combination := range []string{"allOf", "oneOf", "anyOf"} {
			items, _ := property[combination].([]any)
			for _, item := range items {
				candidate, _ := item.(map[string]any)
				if value, exists := candidate["default"]; exists {
					return value, name, true
				}
			}
		}
	}
	return nil, "", false
}

func schemaHasRequiredField(required map[string]bool, names []string) bool {
	for _, name := range names {
		if required[name] {
			return true
		}
	}
	return false
}

func positiveSchemaFloat(value any) (float64, error) {
	switch typed := value.(type) {
	case float64:
		if typed > 0 {
			return typed, nil
		}
	case string:
		parsed, err := strconv.ParseFloat(strings.TrimSpace(typed), 64)
		if err == nil && parsed > 0 {
			return parsed, nil
		}
	}
	return 0, fmt.Errorf("schema default is not a positive number")
}
