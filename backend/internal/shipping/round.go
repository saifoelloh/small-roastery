package shipping

// RoundUpToMultiple rounds cost up to the next multiple of step (SHP-14).
// A non-positive step or cost leaves the value unchanged.
func RoundUpToMultiple(cost, step int64) int64 {
	if step <= 1 || cost <= 0 {
		return cost
	}
	return (cost + step - 1) / step * step
}
