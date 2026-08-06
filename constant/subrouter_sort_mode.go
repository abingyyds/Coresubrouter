package constant

type SubrouterSortMode string

const (
	SubrouterSortModeTokenPriceFirst   SubrouterSortMode = "token_price_first"
	SubrouterSortModePerCallPriceFirst SubrouterSortMode = "per_call_price_first"
)

func NormalizeSubrouterSortMode(mode string) SubrouterSortMode {
	switch SubrouterSortMode(mode) {
	case SubrouterSortModePerCallPriceFirst:
		return SubrouterSortModePerCallPriceFirst
	default:
		return SubrouterSortModeTokenPriceFirst
	}
}
