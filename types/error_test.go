package types

import (
	"errors"
	"net/http"
	"strings"
	"testing"
)

func TestIsProviderAvailabilityFailureIgnoresUserRequestError(t *testing.T) {
	err := WithOpenAIError(OpenAIError{
		Message: "unsupported request format",
		Type:    "invalid_request_error",
		Code:    "invalid_request_error",
	}, http.StatusBadRequest)

	if IsProviderAvailabilityFailure(err) {
		t.Fatalf("expected invalid request error not to count as provider availability failure")
	}
}

func TestIsProviderAvailabilityFailureCountsProviderSideError(t *testing.T) {
	err := WithOpenAIError(OpenAIError{
		Message: "invalid api key",
		Type:    "authentication_error",
		Code:    "authentication_error",
	}, http.StatusUnauthorized)

	if !IsProviderAvailabilityFailure(err) {
		t.Fatalf("expected authentication error to count as provider availability failure")
	}
}

func TestIsProviderAvailabilityFailureIgnoresSyntheticEmptyResponse(t *testing.T) {
	err := NewOpenAIError(errors.New("empty response from upstream (no usable output)"), ErrorCodeEmptyResponse, http.StatusBadGateway)

	if IsProviderAvailabilityFailure(err) {
		t.Fatalf("expected synthetic empty response not to count as provider availability failure")
	}
}

func TestIsProviderAvailabilityFailureCountsSynthetic524EmptyResponse(t *testing.T) {
	err := NewOpenAIError(errors.New("empty response from upstream (no usable output)"), ErrorCodeEmptyResponse, 524)

	if !IsProviderAvailabilityFailure(err) {
		t.Fatalf("expected synthetic 524 empty response to count as provider availability failure")
	}
}

func TestIsProviderFailureReviewCandidateIgnoresInvalidRequestAttack(t *testing.T) {
	err := WithOpenAIError(OpenAIError{
		Message: "unsupported request schema from upstream",
		Type:    "invalid_request_error",
		Code:    "invalid_request_error",
	}, http.StatusBadRequest)

	if IsProviderFailureReviewCandidate(err) {
		t.Fatalf("expected invalid request errors to stay out of provider risk samples")
	}
}

func TestIsProviderFailureReviewCandidateIgnoresExplicitUserOnlyErrors(t *testing.T) {
	cases := []*NewAPIError{
		WithOpenAIError(OpenAIError{
			Message: "maximum context length exceeded",
			Type:    "context_length_exceeded",
			Code:    "context_length_exceeded",
		}, http.StatusBadRequest),
		WithOpenAIError(OpenAIError{
			Message: "request rejected by the content moderation system",
			Type:    "upstream_error",
			Code:    "content_moderation_failed",
		}, http.StatusBadGateway),
	}
	for _, err := range cases {
		if IsProviderFailureReviewCandidate(err) {
			t.Fatalf("expected explicit user-only error not to be sampled: %v", err)
		}
	}
}

func TestIsProviderFailureReviewCandidateIgnoresLocalSettlementAndDatabaseErrors(t *testing.T) {
	cases := []*NewAPIError{
		NewErrorWithStatusCode(errors.New("provider earning settlement failed"), ErrorCodeUpdateDataError, http.StatusInternalServerError),
		NewErrorWithStatusCode(errors.New("database query failed"), ErrorCodeQueryDataError, http.StatusInternalServerError),
		NewErrorWithStatusCode(errors.New("pricing lookup failed"), ErrorCodeModelPriceError, http.StatusInternalServerError),
	}
	for _, err := range cases {
		if IsProviderFailureReviewCandidate(err) {
			t.Fatalf("expected local platform error not to be sampled: %v", err)
		}
	}
}

func TestProviderRiskIgnoresDoRequestFailedButPreserves524(t *testing.T) {
	cases := []*NewAPIError{
		NewOpenAIError(errors.New("upstream error: do request failed"), ErrorCodeDoRequestFailed, http.StatusInternalServerError),
		NewErrorWithStatusCode(errors.New("status_code=500, upstream error: do request failed"), ErrorCodeBadResponseStatusCode, http.StatusInternalServerError),
	}
	for _, err := range cases {
		if IsProviderFailureReviewCandidate(err) {
			t.Fatalf("expected do_request_failed not to become an intelligent-review sample: %v", err)
		}
		if IsProviderAvailabilityFailure(err) {
			t.Fatalf("expected do_request_failed not to affect merchant availability: %v", err)
		}
	}

	timeout := NewOpenAIError(errors.New("upstream timeout: do request failed"), ErrorCodeDoRequestFailed, 524)
	if !IsProviderFailureReviewCandidate(timeout) {
		t.Fatalf("expected HTTP 524 to remain an intelligent-review candidate")
	}
	if !IsProviderAvailabilityFailure(timeout) {
		t.Fatalf("expected HTTP 524 to remain an availability failure")
	}
}

func TestIsProviderAvailabilityFailureIgnoresImageContentModeration502(t *testing.T) {
	err := WithOpenAIError(OpenAIError{
		Message: "Your request was rejected by the content moderation system",
		Type:    "upstream_error",
		Code:    "content_moderation_failed",
	}, http.StatusBadGateway)

	if !IsUserRequestError(err) {
		t.Fatalf("expected image content moderation refusal to be a user request error")
	}
	if IsProviderAvailabilityFailure(err) {
		t.Fatalf("expected image content moderation 502 not to count as provider availability failure")
	}
}

func TestIsProviderAvailabilityFailureIgnoresSafetyPolicy502WithoutKnownCode(t *testing.T) {
	err := NewErrorWithStatusCode(
		errors.New("bad response status code 502: request rejected as a result of our safety system"),
		ErrorCodeBadResponseStatusCode,
		http.StatusBadGateway,
	)

	if IsProviderAvailabilityFailure(err) {
		t.Fatalf("expected safety-policy 502 not to count as provider availability failure")
	}
}

func TestIsProviderAvailabilityFailureStillCountsGeneric502(t *testing.T) {
	err := NewErrorWithStatusCode(
		errors.New("upstream service unavailable"),
		ErrorCodeBadResponseStatusCode,
		http.StatusBadGateway,
	)

	if !IsProviderAvailabilityFailure(err) {
		t.Fatalf("expected generic 502 to count as provider availability failure")
	}
}

func TestMaskSensitiveErrorWithStatusCodeStripsRailwayHost(t *testing.T) {
	err := WithOpenAIError(OpenAIError{
		Message: "HTTP 524 Cloudflare timeout: subrouter-production.up.railway.app origin 120s did not respond",
		Type:    "upstream_error",
		Code:    "bad_response_status_code",
	}, 524)

	got := err.MaskSensitiveErrorWithStatusCode()
	if !strings.Contains(got, "status_code=524") {
		t.Fatalf("expected status code in masked error, got %q", got)
	}
	if strings.Contains(got, "subrouter-production") || strings.Contains(got, "railway.app") {
		t.Fatalf("masked error leaked host: %q", got)
	}
}
