package ui

import "time"

const trendSamples = 60

// Fixed storage: four one-second series, with no per-sample allocation.
type trendHistory struct {
	values      [4][trendSamples]float64
	next, count int
	lastAt      time.Time
	lastBytes   [2]uint64
	rates       [2]float64
}

func (h *trendHistory) sample(now time.Time, counts [2]uint64, totals [2]uint64) bool {
	if !h.lastAt.IsZero() && now.Sub(h.lastAt) < time.Second {
		return false
	}
	h.rates = [2]float64{}
	if !h.lastAt.IsZero() {
		seconds := now.Sub(h.lastAt).Seconds()
		for i, total := range totals {
			if total >= h.lastBytes[i] {
				h.rates[i] = float64(total-h.lastBytes[i]) / seconds
			}
		}
	}
	h.values[0][h.next], h.values[1][h.next] = float64(counts[0]), float64(counts[1])
	h.values[2][h.next], h.values[3][h.next] = h.rates[0], h.rates[1]
	h.next = (h.next + 1) % trendSamples
	h.count = min(h.count+1, trendSamples)
	h.lastAt, h.lastBytes = now, totals
	return true
}

func (h *trendHistory) value(series, index int) float64 {
	start := (h.next - h.count + trendSamples) % trendSamples
	return h.values[series][(start+index)%trendSamples]
}
