package constant

import "testing"

func TestDefaultSubrouterRoutePreferenceSelectsAllPreferences(t *testing.T) {
	if DefaultSubrouterRoutePreference != AllSubrouterRoutePreferences {
		t.Fatalf("default = %q, want %q", DefaultSubrouterRoutePreference, AllSubrouterRoutePreferences)
	}
	for _, preference := range []SubrouterRoutePreference{
		SubrouterRoutePreferencePriceFirst,
		SubrouterRoutePreferenceStabilityFirst,
		SubrouterRoutePreferenceAuthenticityFirst,
	} {
		if !HasSubrouterRoutePreference(DefaultSubrouterRoutePreference, preference) {
			t.Fatalf("default route preference is missing %q", preference)
		}
	}
}

func TestValidateAndNormalizeSubrouterRoutePreferenceCombination(t *testing.T) {
	got, ok := ValidateAndNormalizeSubrouterRoutePreference(" authenticity_first,price_first,stability_first,price_first ")
	if !ok {
		t.Fatal("expected combination to be valid")
	}
	want := SubrouterRoutePreference("price_first,stability_first,authenticity_first")
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	for _, preference := range []SubrouterRoutePreference{
		SubrouterRoutePreferencePriceFirst,
		SubrouterRoutePreferenceStabilityFirst,
		SubrouterRoutePreferenceAuthenticityFirst,
	} {
		if !HasSubrouterRoutePreference(got, preference) {
			t.Fatalf("expected %q to be selected in %q", preference, got)
		}
	}
}

func TestValidateAndNormalizeSubrouterRoutePreferenceRejectsEmptyOrUnknown(t *testing.T) {
	for _, value := range []string{"", "price_first,fastest_first", ","} {
		if normalized, ok := ValidateAndNormalizeSubrouterRoutePreference(value); ok {
			t.Fatalf("expected %q to be invalid, got %q", value, normalized)
		}
	}
}
