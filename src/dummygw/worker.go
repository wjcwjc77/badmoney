package dummygw

import (
	"fmt"
	"math"
	"math/rand"
	"sync"
	"sync/atomic"
	"time"
)

func init() {
	rand.Seed(time.Now().UnixNano())
}

// Worker represents a worker instance with concurrency tracking
type Worker struct {
	Name        string
	Address     string
	concurrency int64 // atomic counter for current requests
    // circuit breaker and quality metrics
    failureCount         int64 // total failures
    consecutiveFailures  int64 // consecutive failures
    circuitOpenUntilNano int64 // unix nano until which the circuit is open
    ewmaLatencyMicros    int64 // smoothed latency in microseconds
}

// WorkerManager manages multiple workers and tracks their concurrency
type WorkerManager struct {
	workers []*Worker
	mu      sync.RWMutex
}

// NewWorkerManager creates a new worker manager
func NewWorkerManager(configs []WorkerConfig) *WorkerManager {
	workers := make([]*Worker, len(configs))
	for i, config := range configs {
		workers[i] = &Worker{
			Name:        config.Name,
			Address:     config.Address,
			concurrency: 0,
		}
	}
	return &WorkerManager{
		workers: workers,
	}
}

// GetLeastLoadedWorker returns the worker with the lowest concurrency.
// When multiple workers have the same concurrency, randomly select among them.
func (wm *WorkerManager) GetLeastLoadedWorker() *Worker {
	wm.mu.RLock()
	defer wm.mu.RUnlock()

	if len(wm.workers) == 0 {
		return nil
	}

	var candidates []*Worker
	var minConcurrency int64 = -1

	// Find all workers with the minimum concurrency
	for _, worker := range wm.workers {
		concurrency := atomic.LoadInt64(&worker.concurrency)
		if minConcurrency == -1 || concurrency < minConcurrency {
			candidates = []*Worker{worker}
			minConcurrency = concurrency
		} else if concurrency == minConcurrency {
			candidates = append(candidates, worker)
		}
	}

	if len(candidates) == 0 {
		return nil
	}

	// For least strategy, always pick first candidate to show "bad money drives out good" effect
	return candidates[0]
}

// GetBestWorker selects a worker by combining current concurrency with
// latency EWMA and recent failure penalties while avoiding open circuits.
// When multiple workers have the same score, randomly select among them.
func (wm *WorkerManager) GetBestWorker() *Worker {
	wm.mu.RLock()
	defer wm.mu.RUnlock()

	if len(wm.workers) == 0 {
		return nil
	}

	now := time.Now()

	var bestCandidates []*Worker
	var bestScore float64 = math.MaxFloat64

	// Find all workers with the best (lowest) score
	for _, worker := range wm.workers {
		score := worker.currentScore(now)
		if score < bestScore {
			bestCandidates = []*Worker{worker}
			bestScore = score
		} else if score == bestScore {
			bestCandidates = append(bestCandidates, worker)
		}
	}

	if len(bestCandidates) == 0 {
		return nil
	}

	// Randomly select among candidates with the same best score
	if len(bestCandidates) == 1 {
		return bestCandidates[0]
	}
	
	// Use random selection among candidates
	selected := bestCandidates[rand.Intn(len(bestCandidates))]
	
	
	return selected
}

// currentScore computes a selection score. Lower is better.
// Components:
// - base: current concurrency
// - latency penalty: EWMA latency (us) scaled to roughly seconds
// - failure penalty: consecutive failures
// - circuit penalty: large constant if circuit open
func (w *Worker) currentScore(now time.Time) float64 {
	base := float64(atomic.LoadInt64(&w.concurrency))
	ewmaMicros := float64(atomic.LoadInt64(&w.ewmaLatencyMicros))
	latencyPenalty := ewmaMicros / 100000.0 // ~ add 1 per ~0.1s smoothed latency (more aggressive)
	if latencyPenalty < 0 {
		latencyPenalty = 0
	}
	cf := float64(atomic.LoadInt64(&w.consecutiveFailures))

	score := base + latencyPenalty + cf

	if w.isCircuitOpen(now) {
		score += 1e6 // effectively avoid selection while open
	}

	return score
}

func (w *Worker) isCircuitOpen(now time.Time) bool {
    until := atomic.LoadInt64(&w.circuitOpenUntilNano)
    return now.UnixNano() < until
}

// RecordSuccess updates metrics on successful request and closes circuit.
func (w *Worker) RecordSuccess(latency time.Duration) {
    // reset consecutive failures
    atomic.StoreInt64(&w.consecutiveFailures, 0)
    // update EWMA latency
    current := latency.Microseconds()
    prev := atomic.LoadInt64(&w.ewmaLatencyMicros)
    var next int64
    if prev <= 0 {
        next = current
    } else {
        // alpha = 0.2
        next = int64(0.8*float64(prev) + 0.2*float64(current))
    }
    atomic.StoreInt64(&w.ewmaLatencyMicros, next)
}

// RecordFailure updates metrics on failed request and may open circuit.
func (w *Worker) RecordFailure() {
    atomic.AddInt64(&w.failureCount, 1)
    cf := atomic.AddInt64(&w.consecutiveFailures, 1)
	if cf >= 2 { // threshold (more sensitive)
        // backoff 5s
        until := time.Now().Add(5 * time.Second).UnixNano()
        atomic.StoreInt64(&w.circuitOpenUntilNano, until)
    }
}

// IncrementConcurrency increments the concurrency counter for a worker
func (wm *WorkerManager) IncrementConcurrency(worker *Worker) {
	if worker != nil {
		atomic.AddInt64(&worker.concurrency, 1)
	}
}

// DecrementConcurrency decrements the concurrency counter for a worker
func (wm *WorkerManager) DecrementConcurrency(worker *Worker) {
	if worker != nil {
		atomic.AddInt64(&worker.concurrency, -1)
	}
}

// GetWorkerStats returns statistics for all workers
func (wm *WorkerManager) GetWorkerStats() []WorkerStats {
	wm.mu.RLock()
	defer wm.mu.RUnlock()

	stats := make([]WorkerStats, len(wm.workers))
	for i, worker := range wm.workers {
		stats[i] = WorkerStats{
			Name:        worker.Name,
			Address:     worker.Address,
			Concurrency: atomic.LoadInt64(&worker.concurrency),
		}
	}
	return stats
}

// WorkerStats contains statistics for a worker
type WorkerStats struct {
	Name        string
	Address     string
	Concurrency int64
}

// String returns a string representation of worker stats
func (ws WorkerStats) String() string {
	return fmt.Sprintf("%s (%s): %d concurrent requests", ws.Name, ws.Address, ws.Concurrency)
}