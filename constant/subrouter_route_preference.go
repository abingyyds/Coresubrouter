package constant

import "strings"

type SubrouterRoutePreference string

const (
	SubrouterRoutePreferencePriceFirst        SubrouterRoutePreference = "price_first"
	SubrouterRoutePreferenceStabilityFirst    SubrouterRoutePreference = "stability_first"
	SubrouterRoutePreferenceAuthenticityFirst SubrouterRoutePreference = "authenticity_first"
	AllSubrouterRoutePreferences              SubrouterRoutePreference = "price_first,stability_first,authenticity_first"
	DefaultSubrouterRoutePreference           SubrouterRoutePreference = AllSubrouterRoutePreferences
)

func NormalizeSubrouterRoutePreference(preference string) SubrouterRoutePreference {
	normalized, ok := ValidateAndNormalizeSubrouterRoutePreference(preference)
	if !ok {
		return DefaultSubrouterRoutePreference
	}
	return normalized
}

func ValidateAndNormalizeSubrouterRoutePreference(preference string) (SubrouterRoutePreference, bool) {
	parts := strings.Split(strings.ReplaceAll(strings.TrimSpace(preference), "|", ","), ",")
	selected := make(map[SubrouterRoutePreference]bool, len(parts))
	for _, part := range parts {
		value := SubrouterRoutePreference(strings.TrimSpace(part))
		switch value {
		case SubrouterRoutePreferencePriceFirst,
			SubrouterRoutePreferenceStabilityFirst,
			SubrouterRoutePreferenceAuthenticityFirst:
			selected[value] = true
		default:
			return "", false
		}
	}
	if len(selected) == 0 {
		return "", false
	}

	ordered := make([]string, 0, len(selected))
	for _, value := range []SubrouterRoutePreference{
		SubrouterRoutePreferencePriceFirst,
		SubrouterRoutePreferenceStabilityFirst,
		SubrouterRoutePreferenceAuthenticityFirst,
	} {
		if selected[value] {
			ordered = append(ordered, string(value))
		}
	}
	return SubrouterRoutePreference(strings.Join(ordered, ",")), true
}

func HasSubrouterRoutePreference(preferences SubrouterRoutePreference, preference SubrouterRoutePreference) bool {
	normalized, ok := ValidateAndNormalizeSubrouterRoutePreference(string(preferences))
	if !ok {
		return false
	}
	for _, value := range strings.Split(string(normalized), ",") {
		if SubrouterRoutePreference(value) == preference {
			return true
		}
	}
	return false
}
