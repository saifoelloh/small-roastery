package inventory

// BatchCost is the green cost of a batch in whole rupiah: green_g x price_per_kg_idr / 1000, rounded half up.
// Non-positive inputs cost 0. The product stays below 1e14, so int64 cannot overflow within the input limits.
func BatchCost(greenG int, pricePerKgIDR int64) int64 {
	if greenG < 1 || pricePerKgIDR < 1 {
		return 0
	}
	return divHalfUp(int64(greenG)*pricePerKgIDR, 1000)
}

// CostPerKgRoasted is the green cost of one kilogram of roasted coffee in whole rupiah:
// green_g x price_per_kg_idr / roasted_g, rounded half up once from the exact value (not from BatchCost).
// ok is false when any input is not positive.
func CostPerKgRoasted(greenG int, pricePerKgIDR int64, roastedG int) (cost int64, ok bool) {
	if greenG < 1 || pricePerKgIDR < 1 || roastedG < 1 {
		return 0, false
	}
	return divHalfUp(int64(greenG)*pricePerKgIDR, int64(roastedG)), true
}

func divHalfUp(n, d int64) int64 { return (n + d/2) / d }
