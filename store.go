package main

import (
	"context"
	"encoding/json"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

// Общее окно в Redis, чтобы все реплики видели один поток
// если Redis нет, считаем в памяти этой реплики
type store struct {
	rdb       *redis.Client
	key       string
	cacheKey  string
	window    *window
	ttl       time.Duration
	localOnly *window
}

func newStore(addr string, w *window) *store {
	s := &store{key: "metrics:rps", cacheKey: "analyze:latest", window: w, ttl: 2 * time.Second, localOnly: newWindow(w.size, w.threshold)}
	if addr == "" {
		return s
	}
	s.rdb = redis.NewClient(&redis.Options{Addr: addr, DialTimeout: 300 * time.Millisecond, ReadTimeout: 300 * time.Millisecond, WriteTimeout: 300 * time.Millisecond})
	return s
}

func (s *store) push(ctx context.Context, v float64) (result, error) {
	if s.rdb == nil {
		return s.localOnly.add(v), nil
	}
	pipe := s.rdb.TxPipeline()
	pipe.RPush(ctx, s.key, strconv.FormatFloat(v, 'f', -1, 64))
	pipe.LTrim(ctx, s.key, int64(-s.window.size), -1)
	rangeCmd := pipe.LRange(ctx, s.key, 0, -1)
	if _, err := pipe.Exec(ctx); err != nil {
		return s.localOnly.add(v), err
	}
	values := parseList(rangeCmd.Val())
	got := score(values, s.window.threshold, s.window.size)
	raw, err := json.Marshal(got)
	if err == nil {
		_ = s.rdb.Set(ctx, s.cacheKey, raw, s.ttl).Err()
	}
	return got, nil
}

func (s *store) latest(ctx context.Context) (result, bool) {
	if s.rdb == nil {
		return result{}, false
	}
	raw, err := s.rdb.Get(ctx, s.cacheKey).Bytes()
	if err != nil || len(raw) == 0 {
		return result{}, false
	}
	var got result
	if json.Unmarshal(raw, &got) != nil {
		return result{}, false
	}
	return got, true
}

func parseList(items []string) []float64 {
	out := make([]float64, 0, len(items))
	for _, item := range items {
		v, err := strconv.ParseFloat(item, 64)
		if err != nil {
			continue
		}
		out = append(out, v)
	}
	return out
}

// Последняя точка сравнивается с предыдущими, среднее берём по всему окну
func score(values []float64, threshold float64, size int) result {
	if len(values) == 0 {
		return result{}
	}
	if len(values) > size {
		values = values[len(values)-size:]
	}
	avg := mean(values)
	out := result{Count: len(values), Average: avg}
	if len(values) < size {
		return out
	}
	prev := values[:len(values)-1]
	last := values[len(values)-1]
	out.ZScore, out.Anomaly = zscore(last, mean(prev), stddev(prev, mean(prev)), threshold)
	return out
}

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}
