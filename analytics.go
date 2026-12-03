package main

import "math"

// Окно событий и порог в сигмах
// аномалия, если новая точка уехала от прошлых сильнее чем threshold
type window struct {
	size      int
	threshold float64
	data      []float64
}

type result struct {
	Count   int     `json:"count"`
	Average float64 `json:"rolling_average"`
	ZScore  float64 `json:"z_score"`
	Anomaly bool    `json:"anomaly"`
}

func newWindow(size int, threshold float64) *window {
	if size < 2 {
		size = 50
	}
	if threshold <= 0 {
		threshold = 2
	}
	return &window{size: size, threshold: threshold}
}

// Считаем среднее по окну и z-score новой точки относительно предыдущих
// пока окно не заполнено, аномалию не ставим: статистики ещё нет
func (w *window) add(v float64) result {
	prev := append([]float64(nil), w.data...)
	w.data = append(w.data, v)
	if len(w.data) > w.size {
		w.data = w.data[len(w.data)-w.size:]
	}

	avg := mean(w.data)
	out := result{Count: len(w.data), Average: avg}
	if len(prev) < w.size {
		return out
	}

	m := mean(prev)
	s := stddev(prev, m)
	out.ZScore, out.Anomaly = zscore(v, m, s, w.threshold)
	return out
}

func mean(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	var s float64
	for _, v := range xs {
		s += v
	}
	return s / float64(len(xs))
}

// Если ряд до этой точки ровный, любое отличие уже аномалия
func zscore(v, m, s, threshold float64) (float64, bool) {
	if s == 0 {
		if v == m {
			return 0, false
		}
		if v > m {
			return 99, true
		}
		return -99, true
	}
	z := (v - m) / s
	return z, math.Abs(z) > threshold
}

func stddev(xs []float64, m float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	var s float64
	for _, v := range xs {
		d := v - m
		s += d * d
	}
	return math.Sqrt(s / float64(len(xs)))
}
