package main

import (
	"math/rand"
	"testing"
)

// Синтетика: ровный поток и редкие всплески
// точность считаем после того, как окно уже полное
func TestSyntheticAccuracy(t *testing.T) {
	const (
		window    = 50
		threshold = 2.0
		base      = 100.0
		noise     = 2.0
		spike     = 80.0
	)
	w := newWindow(window, threshold)
	rng := rand.New(rand.NewSource(7))

	var tp, spikes, fp, normals int
	for i := 0; i < 800; i++ {
		isSpike := i > window && i%25 == 0
		v := base + rng.NormFloat64()*noise
		if isSpike {
			v += spike
		}
		got := w.add(v)
		if got.Count < window {
			continue
		}
		if isSpike {
			spikes++
			if got.Anomaly {
				tp++
			}
			continue
		}
		normals++
		if got.Anomaly {
			fp++
		}
	}

	recall := float64(tp) / float64(spikes)
	fpr := float64(fp) / float64(normals)
	accuracy := float64(tp+(normals-fp)) / float64(spikes+normals)
	t.Logf("spikes=%d detected=%d recall=%.3f false_positive=%.3f accuracy=%.3f", spikes, tp, recall, fpr, accuracy)
	if recall < 0.70 {
		t.Fatalf("recall %.3f < 0.70", recall)
	}
	if fpr > 0.10 {
		t.Fatalf("false positive %.3f > 0.10", fpr)
	}
	if accuracy < 0.70 {
		t.Fatalf("accuracy %.3f < 0.70", accuracy)
	}
}
