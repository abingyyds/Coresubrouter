package fal

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/abingyyds/Coresubrouter/service"
)

type ModelMetadata struct {
	DisplayName string   `json:"display_name"`
	Category    string   `json:"category"`
	Description string   `json:"description"`
	Status      string   `json:"status"`
	Tags        []string `json:"tags"`
}

type ModelInfo struct {
	EndpointID string        `json:"endpoint_id"`
	Metadata   ModelMetadata `json:"metadata"`
}

type ModelPrice struct {
	EndpointID string  `json:"endpoint_id"`
	UnitPrice  float64 `json:"unit_price"`
	Unit       string  `json:"unit"`
	Currency   string  `json:"currency"`
}

type modelPage struct {
	Models     []ModelInfo `json:"models"`
	NextCursor string      `json:"next_cursor"`
}

type pricingPage struct {
	Prices []ModelPrice `json:"prices"`
}

func FetchModels(ctx context.Context, key string) ([]ModelInfo, error) {
	client, err := service.NewDownloadHTTPClient(45 * time.Second)
	if err != nil {
		return nil, err
	}
	return fetchModels(ctx, client, PlatformModelsURL, key)
}

func FetchModelNames(ctx context.Context, key string) ([]string, error) {
	models, err := FetchModels(ctx, key)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(models))
	for _, item := range models {
		if name := strings.TrimSpace(item.EndpointID); name != "" {
			names = append(names, name)
		}
	}
	return names, nil
}

func fetchModels(ctx context.Context, client *http.Client, endpoint string, key string) ([]ModelInfo, error) {
	if client == nil {
		return nil, errors.New("fal.ai model catalog client is nil")
	}
	models := make([]ModelInfo, 0, 1024)
	seen := make(map[string]struct{}, 1024)
	cursor := ""
	for page := 0; page < 100; page++ {
		parsed, err := url.Parse(endpoint)
		if err != nil {
			return nil, err
		}
		query := parsed.Query()
		query.Set("limit", "100")
		query.Set("status", "active")
		if cursor != "" {
			query.Set("cursor", cursor)
		}
		parsed.RawQuery = query.Encode()

		var response modelPage
		if err := getPlatformJSON(ctx, client, parsed.String(), key, &response); err != nil {
			return nil, fmt.Errorf("fetch fal.ai model page %d: %w", page+1, err)
		}
		for _, item := range response.Models {
			name := strings.TrimSpace(item.EndpointID)
			if name == "" {
				continue
			}
			key := strings.ToLower(name)
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			item.EndpointID = name
			models = append(models, item)
		}
		cursor = strings.TrimSpace(response.NextCursor)
		if cursor == "" {
			return models, nil
		}
	}
	return nil, errors.New("fal.ai model catalog pagination exceeded 100 pages")
}

func FetchPricing(ctx context.Context, key string, endpointIDs []string) (map[string]ModelPrice, error) {
	key = firstKey(key)
	if key == "" {
		return nil, errors.New("fal.ai API key is required to fetch pricing")
	}
	client, err := service.NewDownloadHTTPClient(45 * time.Second)
	if err != nil {
		return nil, err
	}
	prices := make(map[string]ModelPrice, len(endpointIDs))
	for start := 0; start < len(endpointIDs); start += 50 {
		end := start + 50
		if end > len(endpointIDs) {
			end = len(endpointIDs)
		}
		parsed, err := url.Parse(PlatformPricingURL)
		if err != nil {
			return nil, err
		}
		query := parsed.Query()
		for _, endpointID := range endpointIDs[start:end] {
			if endpointID = strings.TrimSpace(endpointID); endpointID != "" {
				query.Add("endpoint_id", endpointID)
			}
		}
		parsed.RawQuery = query.Encode()
		var response pricingPage
		if err := getPlatformJSON(ctx, client, parsed.String(), key, &response); err != nil {
			return nil, fmt.Errorf("fetch fal.ai pricing batch %d: %w", start/50+1, err)
		}
		for _, price := range response.Prices {
			if endpointID := strings.TrimSpace(price.EndpointID); endpointID != "" {
				price.EndpointID = endpointID
				prices[endpointID] = price
			}
		}
	}
	return prices, nil
}

func getPlatformJSON(ctx context.Context, client *http.Client, endpoint string, key string, dst any) error {
	for attempt := 0; attempt < 3; attempt++ {
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return err
		}
		if apiKey := firstKey(key); apiKey != "" {
			request.Header.Set("Authorization", "Key "+apiKey)
		}
		request.Header.Set("Accept", "application/json")
		response, err := client.Do(request)
		if err != nil {
			return err
		}
		if response.StatusCode == http.StatusTooManyRequests && attempt < 2 {
			retryAfter := retryAfterDuration(response.Header.Get("Retry-After"))
			_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4096))
			_ = response.Body.Close()
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(retryAfter):
			}
			continue
		}
		if response.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
			_ = response.Body.Close()
			return fmt.Errorf("fal.ai platform API returned %d: %s", response.StatusCode, strings.TrimSpace(string(body)))
		}
		err = json.NewDecoder(response.Body).Decode(dst)
		_ = response.Body.Close()
		return err
	}
	return errors.New("fal.ai platform API request exhausted retries")
}

func retryAfterDuration(value string) time.Duration {
	seconds, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || seconds <= 0 {
		return time.Second
	}
	if seconds > 5 {
		seconds = 5
	}
	return time.Duration(seconds) * time.Second
}

func firstKey(key string) string {
	key = strings.TrimSpace(key)
	if key == "" {
		return ""
	}
	key = strings.TrimSpace(strings.Split(key, "\n")[0])
	lower := strings.ToLower(key)
	for _, prefix := range []string{"key ", "bearer "} {
		if strings.HasPrefix(lower, prefix) {
			return strings.TrimSpace(key[len(prefix):])
		}
	}
	return key
}
