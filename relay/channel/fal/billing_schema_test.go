package fal

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/shopspring/decimal"
)

func TestFetchBillingEventAggregatesExactRequest(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("request_id") != "req-1" {
			t.Fatalf("request_id = %q", r.URL.Query().Get("request_id"))
		}
		if r.Header.Get("Authorization") != "Key test-key" {
			t.Fatalf("authorization = %q", r.Header.Get("Authorization"))
		}
		fmt.Fprint(w, `{"billing_events":[{"request_id":"req-1","endpoint_id":"fal-ai/model","timestamp":"2026-07-16T00:00:00Z","cost_estimate_nano_usd":1500000},{"request_id":"req-1","endpoint_id":"fal-ai/model","timestamp":"2026-07-16T00:00:01Z","cost_estimate_nano_usd":2500000},{"request_id":"other","cost_estimate_nano_usd":9999999}]}`)
	}))
	defer server.Close()

	summary, found, err := fetchBillingEvent(context.Background(), server.Client(), server.URL, "test-key", "req-1")
	if err != nil {
		t.Fatal(err)
	}
	if !found || summary.EventCount != 2 || summary.CostEstimateNanoUSD != 4_000_000 || summary.Timestamp != "2026-07-16T00:00:01Z" {
		t.Fatalf("summary = %#v, found=%v", summary, found)
	}
}

func TestFetchBillingEventFollowsPagination(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("request_id") != "req-page" {
			t.Fatalf("request_id = %q", r.URL.Query().Get("request_id"))
		}
		if r.URL.Query().Get("cursor") == "" {
			fmt.Fprint(w, `{"billing_events":[{"request_id":"req-page","endpoint_id":"fal-ai/model","timestamp":"2026-07-16T00:00:00Z","cost_estimate_nano_usd":1000000}],"next_cursor":"next","has_more":true}`)
			return
		}
		if r.URL.Query().Get("cursor") != "next" {
			t.Fatalf("cursor = %q", r.URL.Query().Get("cursor"))
		}
		fmt.Fprint(w, `{"billing_events":[{"request_id":"req-page","endpoint_id":"fal-ai/model","timestamp":"2026-07-16T00:00:01Z","cost_estimate_nano_usd":2000000}],"next_cursor":null,"has_more":false}`)
	}))
	defer server.Close()

	summary, found, err := fetchBillingEvent(context.Background(), server.Client(), server.URL, "test-key", "req-page")
	if err != nil {
		t.Fatal(err)
	}
	if !found || summary.EventCount != 2 || summary.CostEstimateNanoUSD != 3_000_000 {
		t.Fatalf("summary = %#v, found=%v", summary, found)
	}
}

func TestFetchBillingEventDeduplicatesRepeatedRecord(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"billing_events":[
			{"request_id":"req-dup","endpoint_id":"fal-ai/model","timestamp":"2026-07-16T00:00:00Z","cost_estimate_nano_usd":1500000},
			{"request_id":"req-dup","endpoint_id":"fal-ai/model","timestamp":"2026-07-16T00:00:00Z","cost_estimate_nano_usd":1500000}
		]}`)
	}))
	defer server.Close()

	summary, found, err := fetchBillingEvent(context.Background(), server.Client(), server.URL, "test-key", "req-dup")
	if err != nil {
		t.Fatal(err)
	}
	if !found || summary.EventCount != 1 || summary.CostEstimateNanoUSD != 1_500_000 {
		t.Fatalf("summary = %#v, found=%v", summary, found)
	}
}

func TestBillingEventCostFallsBackToUnitsAndPrice(t *testing.T) {
	cost, ok := billingEventCostNanoUSD(BillingEvent{
		OutputUnits:     decimalPointer("3"),
		UnitPrice:       decimalPointer("0.2"),
		PercentDiscount: decimalPointer("10"),
	})
	if !ok || cost != 540_000_000 {
		t.Fatalf("cost = %d, ok=%v, want 540000000", cost, ok)
	}
}

func TestBillingEventCostHonorsAuthoritativeZero(t *testing.T) {
	cost, ok := billingEventCostNanoUSD(BillingEvent{
		CostEstimateNanoUSD: decimalPointer("0"),
		OutputUnits:         decimalPointer("10"),
		UnitPrice:           decimalPointer("2"),
	})
	if !ok || cost != 0 {
		t.Fatalf("cost = %d, ok=%v, want authoritative zero", cost, ok)
	}
}

func TestFetchBillingEventPreservesNanoUSDAboveFloatPrecision(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"billing_events":[{"request_id":"req-exact","endpoint_id":"fal-ai/model","timestamp":"2026-07-16T00:00:00Z","cost_estimate_nano_usd":9007199254740993}]}`)
	}))
	defer server.Close()

	summary, found, err := fetchBillingEvent(context.Background(), server.Client(), server.URL, "test-key", "req-exact")
	if err != nil {
		t.Fatal(err)
	}
	if !found || summary.CostEstimateNanoUSD != 9_007_199_254_740_993 {
		t.Fatalf("summary = %#v, found=%v", summary, found)
	}
}

func decimalPointer(value string) *decimal.Decimal {
	parsed := decimal.RequireFromString(value)
	return &parsed
}

func TestFetchBillingDefaultsReadsRequestSchema(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("endpoint_id") != "fal-ai/video" {
			t.Fatalf("endpoint_id = %q", r.URL.Query().Get("endpoint_id"))
		}
		fmt.Fprint(w, `{
			"paths":{"/fal-ai/video":{"post":{"requestBody":{"content":{"application/json":{"schema":{"$ref":"#/components/schemas/Input"}}}}}}},
			"components":{"schemas":{"Input":{"type":"object","properties":{"duration":{"type":"string","default":"5"},"num_videos":{"type":"integer","default":2},"resolution":{"type":"string","default":"1920x1080"}}}}}
		}`)
	}))
	defer server.Close()

	defaults, err := fetchBillingDefaults(context.Background(), server.Client(), server.URL, "fal-ai/video")
	if err != nil {
		t.Fatal(err)
	}
	if !defaults.Loaded || !defaults.HasDuration || defaults.DurationSeconds != 5 || !defaults.HasOutputCount || defaults.OutputCount != 2 || !defaults.HasImageSize || defaults.ImageSize != "1920x1080" {
		t.Fatalf("defaults = %#v", defaults)
	}
}
