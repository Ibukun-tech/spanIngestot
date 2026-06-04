package controller

import (
	"encoding/json"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/Ibukun-tech/spanIngestor/internal/model"
	"github.com/Ibukun-tech/spanIngestor/internal/service"
	"github.com/Ibukun-tech/spanIngestor/internal/worker"
)

type Control struct {
	st *service.ServiceStore
	pt *worker.Pool
}

func NewControl(se *service.ServiceStore, pe *worker.Pool) *Control {
	return &Control{
		st: se,
		pt: pe,
	}
}

func (c *Control) HandleIngest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req model.IngestRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}

	if len(req.Spans) == 0 {
		http.Error(w, "empty spans", http.StatusBadRequest)
		return
	}

	if !c.pt.Submit(req.Spans) {
		log.Println("handler: channel full, rejecting batch")
		http.Error(w, "server overloaded, retry later", http.StatusServiceUnavailable)
		return
	}

	writeJSON(w, http.StatusAccepted, map[string]string{
		"status": "ok",
	})
}

func (c *Control) HandleTraces(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	q := r.URL.Query()

	limit := 20
	if l := q.Get("limit"); l != "" {
		if parsed, err := strconv.Atoi(l); err == nil && parsed > 0 {
			limit = parsed
		}
	}

	var after, before int64
	if a := q.Get("after"); a != "" {
		if parsed, err := strconv.ParseInt(a, 10, 64); err == nil {
			after = parsed
		}
	}
	if b := q.Get("before"); b != "" {
		if parsed, err := strconv.ParseInt(b, 10, 64); err == nil {
			before = parsed
		}
	}

	traces := c.st.GetAll(limit, after, before)

	resp := model.TraceListResponse{
		Total:  len(traces),
		Traces: traces,
	}

	writeJSON(w, http.StatusOK, resp)
}

// GET /traces/:id
func (c *Control) HandleTraceByID(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// extract trace ID from path
	// path is /traces/{id} so we trim the prefix
	traceID := strings.TrimPrefix(r.URL.Path, "/traces/")
	if traceID == "" {
		http.Error(w, "missing trace id", http.StatusBadRequest)
		return
	}

	summary, exists := c.st.GetOne(traceID)
	if !exists {
		http.Error(w, "trace not found", http.StatusNotFound)
		return
	}

	// for single trace response we expose the spans
	// so we need a different response shape
	type traceDetail struct {
		TraceID string       `json:"trace_id"`
		Spans   []model.Span `json:"spans"`
	}

	writeJSON(w, http.StatusOK, traceDetail{
		TraceID: summary.TraceID,
		Spans:   summary.Spans,
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("handler: failed to encode response: %v", err)
	}
}
