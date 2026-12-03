package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"net/http/pprof"
	"sync"
	"time"
)

type metric struct {
	Timestamp string  `json:"timestamp"`
	CPU       float64 `json:"cpu"`
	RPS       float64 `json:"rps"`
}

type server struct {
	store *store
	in    chan metric
	mu    sync.RWMutex
	last  result
	seen  []time.Time
}

func newServer(st *store) *server {
	s := &server{store: st, in: make(chan metric, 8192)}
	go s.loop()
	return s
}

// Канал забирает метрики из запросов, расчёт и Redis живут в этой горутине
func (s *server) loop() {
	for m := range s.in {
		ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
		got, err := s.store.push(ctx, m.RPS)
		cancel()
		if err != nil {
			log.Printf("redis: %v", err)
		}
		now := time.Now()
		s.mu.Lock()
		s.last = got
		if got.Anomaly {
			s.seen = append(s.seen, now)
		}
		cut := now.Add(-time.Minute)
		i := 0
		for _, ts := range s.seen {
			if ts.After(cut) {
				s.seen[i] = ts
				i++
			}
		}
		s.seen = s.seen[:i]
		rate := float64(len(s.seen))
		s.mu.Unlock()
		if got.Anomaly {
			anomalyTotal.Inc()
			log.Printf("anomaly z=%.2f rps=%.2f cpu=%.2f", got.ZScore, m.RPS, m.CPU)
		}
		anomalyRate.Set(rate)
	}
}

func (s *server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/metrics", s.ingest)
	mux.HandleFunc("GET /analyze", s.analyze)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	mux.Handle("GET /metrics", metricsHandler())
	mux.HandleFunc("GET /debug/pprof/", pprof.Index)
	mux.HandleFunc("GET /debug/pprof/profile", pprof.Profile)
	mux.HandleFunc("GET /debug/pprof/heap", pprof.Handler("heap").ServeHTTP)
	return observe(mux)
}

func (s *server) ingest(w http.ResponseWriter, r *http.Request) {
	var m metric
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&m); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	if m.RPS < 0 || m.CPU < 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "cpu and rps must be >= 0"})
		return
	}
	if m.Timestamp == "" {
		m.Timestamp = time.Now().UTC().Format(time.RFC3339)
	}
	select {
	case s.in <- m:
	case <-time.After(20 * time.Millisecond):
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "overloaded"})
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"status": "accepted"})
}

func (s *server) analyze(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 150*time.Millisecond)
	defer cancel()
	if r.URL.Query().Get("fresh") != "1" {
		if got, ok := s.store.latest(ctx); ok {
			cacheHits.Inc()
			gotCached := map[string]any{
				"count": got.Count, "rolling_average": got.Average, "z_score": got.ZScore,
				"anomaly": got.Anomaly, "cached": true,
			}
			writeJSON(w, http.StatusOK, gotCached)
			return
		}
	}
	s.mu.RLock()
	got := s.last
	s.mu.RUnlock()
	writeJSON(w, http.StatusOK, map[string]any{
		"count": got.Count, "rolling_average": got.Average, "z_score": got.ZScore,
		"anomaly": got.Anomaly, "cached": false,
	})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
