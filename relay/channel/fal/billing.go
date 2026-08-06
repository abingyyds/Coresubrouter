package fal

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/abingyyds/Coresubrouter/service"
	"github.com/shopspring/decimal"
)

type BillingEvent struct {
	RequestID           string           `json:"request_id"`
	EndpointID          string           `json:"endpoint_id"`
	Timestamp           string           `json:"timestamp"`
	OutputUnits         *decimal.Decimal `json:"output_units"`
	UnitPrice           *decimal.Decimal `json:"unit_price"`
	PercentDiscount     *decimal.Decimal `json:"percent_discount"`
	CostEstimateNanoUSD *decimal.Decimal `json:"cost_estimate_nano_usd"`
}

type BillingEventSummary struct {
	RequestID           string
	EndpointID          string
	Timestamp           string
	EventCount          int
	CostEstimateNanoUSD int64
}

type billingEventsPage struct {
	BillingEvents []BillingEvent `json:"billing_events"`
	NextCursor    string         `json:"next_cursor"`
	HasMore       bool           `json:"has_more"`
}

func FetchBillingEvent(ctx context.Context, key string, requestID string) (*BillingEventSummary, bool, error) {
	client, err := service.NewDownloadHTTPClient(30 * time.Second)
	if err != nil {
		return nil, false, err
	}
	return fetchBillingEvent(ctx, client, PlatformBillingEventsURL, key, requestID)
}

func fetchBillingEvent(ctx context.Context, client *http.Client, endpoint string, key string, requestID string) (*BillingEventSummary, bool, error) {
	requestID = strings.TrimSpace(requestID)
	if requestID == "" {
		return nil, false, errors.New("fal.ai billing event request_id is required")
	}
	key = firstKey(key)
	if key == "" {
		return nil, false, errors.New("fal.ai API key is required to fetch billing events")
	}
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return nil, false, err
	}
	query := parsed.Query()
	query.Set("request_id", requestID)
	query.Set("limit", "50")
	// Billing Events defaults to a short recent window. Tasks can remain in
	// fal's queue for a long time, so widen the lookup window to the API's
	// documented maximum instead of silently treating an old charge as absent.
	now := time.Now().UTC()
	query.Set("start", now.Add(-90*24*time.Hour).Format(time.RFC3339))
	query.Set("end", now.Format(time.RFC3339))
	parsed.RawQuery = query.Encode()

	summary := &BillingEventSummary{RequestID: requestID}
	seenEvents := make(map[string]struct{})
	for page := 0; page < 10; page++ {
		var response billingEventsPage
		if err := getPlatformJSON(ctx, client, parsed.String(), key, &response); err != nil {
			message := "fal.ai billing events lookup failed"
			if strings.Contains(err.Error(), "returned 401") || strings.Contains(err.Error(), "returned 403") {
				message += ": this endpoint requires an Admin API key"
			}
			return nil, false, fmt.Errorf("%s: %w", message, err)
		}
		for _, event := range response.BillingEvents {
			if strings.TrimSpace(event.RequestID) != requestID {
				continue
			}
			// The API is cursor paginated and has no public event id. Avoid
			// charging the same record twice if a page boundary is repeated.
			fingerprint := billingEventFingerprint(event)
			if _, duplicate := seenEvents[fingerprint]; duplicate {
				continue
			}
			seenEvents[fingerprint] = struct{}{}
			costNanoUSD, ok := billingEventCostNanoUSD(event)
			if !ok {
				continue
			}
			summary.EventCount++
			if costNanoUSD > 0 && summary.CostEstimateNanoUSD > (1<<63-1)-costNanoUSD {
				return nil, false, fmt.Errorf("fal.ai billing event cost overflow for request %s", requestID)
			}
			summary.CostEstimateNanoUSD += costNanoUSD
			if summary.EndpointID == "" {
				summary.EndpointID = strings.TrimSpace(event.EndpointID)
			} else if endpointID := strings.TrimSpace(event.EndpointID); endpointID != "" && !strings.EqualFold(summary.EndpointID, endpointID) {
				return nil, false, fmt.Errorf("fal.ai billing events returned inconsistent endpoints for request %s: %s and %s", requestID, summary.EndpointID, endpointID)
			}
			if event.Timestamp > summary.Timestamp {
				summary.Timestamp = event.Timestamp
			}
		}
		cursor := strings.TrimSpace(response.NextCursor)
		if cursor == "" || !response.HasMore {
			break
		}
		if page == 9 {
			return nil, false, fmt.Errorf("fal.ai billing events pagination exceeded safety limit for request %s", requestID)
		}
		query.Set("cursor", cursor)
		parsed.RawQuery = query.Encode()
	}
	if summary.EventCount == 0 {
		return nil, false, nil
	}
	return summary, true, nil
}

func billingEventFingerprint(event BillingEvent) string {
	outputUnits := ""
	if event.OutputUnits != nil {
		outputUnits = event.OutputUnits.String()
	}
	unitPrice := ""
	if event.UnitPrice != nil {
		unitPrice = event.UnitPrice.String()
	}
	discount := ""
	if event.PercentDiscount != nil {
		discount = event.PercentDiscount.String()
	}
	return strings.Join([]string{
		strings.TrimSpace(event.RequestID),
		strings.TrimSpace(event.EndpointID),
		event.Timestamp,
		outputUnits,
		unitPrice,
		discount,
		optionalFloatFingerprint(event.CostEstimateNanoUSD),
	}, "\x00")
}

func optionalFloatFingerprint(value *decimal.Decimal) string {
	if value == nil {
		return ""
	}
	return value.String()
}

func billingEventCostNanoUSD(event BillingEvent) (int64, bool) {
	// cost_estimate_nano_usd is fal.ai's authoritative final charge. A
	// present zero is a valid free/fully-discounted event and must not be
	// replaced with a locally reconstructed non-zero amount.
	if event.CostEstimateNanoUSD != nil {
		return roundedNanoUSD(*event.CostEstimateNanoUSD)
	}

	if event.OutputUnits == nil || event.UnitPrice == nil || event.OutputUnits.IsNegative() || event.UnitPrice.IsNegative() {
		return 0, false
	}
	discount := decimal.Zero
	if event.PercentDiscount != nil {
		discount = *event.PercentDiscount
	}
	if discount.IsNegative() || discount.GreaterThan(decimal.NewFromInt(100)) {
		return 0, false
	}
	cost := event.OutputUnits.
		Mul(*event.UnitPrice).
		Mul(decimal.NewFromInt(100).Sub(discount)).
		Div(decimal.NewFromInt(100)).
		Mul(decimal.NewFromInt(1_000_000_000))
	return roundedNanoUSD(cost)
}

func roundedNanoUSD(value decimal.Decimal) (int64, bool) {
	if value.IsNegative() {
		return 0, false
	}
	// Parse the rounded decimal string instead of converting through float64.
	// Fal's OpenAPI schema declares this as a JSON number, so fractional and
	// large values must retain their exact decimal representation until here.
	rounded := value.Round(0).StringFixed(0)
	result, err := strconv.ParseInt(rounded, 10, 64)
	if err != nil {
		return 0, false
	}
	return result, true
}
