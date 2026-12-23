package ui

import (
	"testing"
	"time"
)

func TestTrendSamplingUsesElapsedTimeAndIgnoresFastTicks(t *testing.T) {
	var h trendHistory
	now := time.Unix(100, 0)
	h.sample(now, [2]uint64{4, 2}, [2]uint64{100, 200})
	if h.sample(now.Add(250*time.Millisecond), [2]uint64{99, 99}, [2]uint64{999, 999}) {
		t.Fatal("sampled faster than one second")
	}
	h.sample(now.Add(2*time.Second), [2]uint64{5, 3}, [2]uint64{1100, 4200})
	if h.count != 2 || h.rates != [2]float64{500, 2000} || h.value(0, 1) != 5 {
		t.Fatalf("incorrect timing or rates: count=%d rates=%v", h.count, h.rates)
	}
	h.sample(now.Add(3*time.Second), [2]uint64{}, [2]uint64{1, 2})
	if h.rates != [2]float64{} {
		t.Fatalf("counter reset produced invalid rates: %v", h.rates)
	}
}

func TestTrendRingKeepsOnlyLatestSixtySamples(t *testing.T) {
	var h trendHistory
	for i := 0; i < 75; i++ {
		h.sample(time.Unix(int64(100+i), 0), [2]uint64{uint64(i), 0}, [2]uint64{})
	}
	if h.count != 60 || h.value(0, 0) != 15 || h.value(0, 59) != 74 {
		t.Fatal("history order or size is incorrect")
	}
}
