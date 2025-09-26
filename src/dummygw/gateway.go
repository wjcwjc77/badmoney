package dummygw

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"time"
)

// WorkRequest represents a work request
type WorkRequest struct {
	Data string `json:"data"`
}

// WorkResponse represents a work response
type WorkResponse struct {
	Status    string `json:"status"`
	Message   string `json:"message"`
	Timestamp int64  `json:"timestamp"`
}

// Gateway represents the HTTP gateway
type Gateway struct {
	config        *Config
	workerManager *WorkerManager
	client        *http.Client
}

// NewGateway creates a new gateway instance
func NewGateway(config *Config) *Gateway {
	return &Gateway{
		config:        config,
		workerManager: NewWorkerManager(config.Workers),
		client: &http.Client{
			Timeout: 30 * time.Second, // 30 second timeout for worker requests
		},
	}
}

// Start starts the HTTP gateway server
func (g *Gateway) Start() error {
	mux := http.NewServeMux()

	// Register only the work handler
	mux.HandleFunc("/work", g.handleWork)

	addr := fmt.Sprintf(":%d", g.config.Port)
	log.Printf("Starting gateway on port %d", g.config.Port)
	log.Printf("Configured workers: %d", len(g.config.Workers))

	return http.ListenAndServe(addr, mux)
}

// handleWork handles work requests and forwards them to the least loaded worker
func (g *Gateway) handleWork(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Parse request body
	var workReq WorkRequest
	if err := json.NewDecoder(r.Body).Decode(&workReq); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

    // Strategy: default to best; allow override via query param algo=least
    algo := r.URL.Query().Get("algo")
    var worker *Worker
    if algo == "least" {
        worker = g.workerManager.GetLeastLoadedWorker()
    } else {
        worker = g.workerManager.GetBestWorker()
    }
	if worker == nil {
		http.Error(w, "No available workers", http.StatusServiceUnavailable)
		return
	}

	// Increment concurrency counter
	g.workerManager.IncrementConcurrency(worker)
	defer g.workerManager.DecrementConcurrency(worker)

    // Forward request to worker
	workerURL := fmt.Sprintf("%s/work", worker.Address)
	log.Printf("Forwarding request to worker %s at %s", worker.Name, workerURL)

	// Marshal request to JSON
	reqBody, err := json.Marshal(workReq)
	if err != nil {
		http.Error(w, "Failed to marshal request", http.StatusInternalServerError)
		return
	}

	// Create request to worker
	req, err := http.NewRequest(http.MethodPost, workerURL, bytes.NewReader(reqBody))
	if err != nil {
		http.Error(w, "Failed to create worker request", http.StatusInternalServerError)
		return
	}
	req.Header.Set("Content-Type", "application/json")

    // Forward request to worker and measure latency
    start := time.Now()
    resp, err := g.client.Do(req)
	if err != nil {
		log.Printf("Failed to forward request to worker %s: %v", worker.Name, err)
        worker.RecordFailure()
		http.Error(w, "Worker unavailable", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	// Read worker response
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		http.Error(w, "Failed to read worker response", http.StatusInternalServerError)
		return
	}

    // Check if worker returned an error
    if resp.StatusCode != http.StatusOK {
		log.Printf("Worker %s returned error: %d %s", worker.Name, resp.StatusCode, string(respBody))
        worker.RecordFailure()
		http.Error(w, fmt.Sprintf("Worker error: %d %s", resp.StatusCode, string(respBody)), http.StatusBadGateway)
		return
	}

	// Parse and validate worker response
	var workResp WorkResponse
	if err := json.Unmarshal(respBody, &workResp); err != nil {
		log.Printf("Failed to parse worker response: %v", err)
		http.Error(w, "Invalid worker response", http.StatusBadGateway)
		return
	}

    // Update success metrics
    worker.RecordSuccess(time.Since(start))

    // Return successful response to client
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	if err := json.NewEncoder(w).Encode(workResp); err != nil {
		log.Printf("Failed to encode response: %v", err)
	}
}