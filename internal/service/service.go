package service

import (
	"container/heap"
	"time"

	"github.com/Ibukun-tech/spanIngestor/internal/model"
)

type ServiceStore struct {
	store  *model.Store
	window time.Duration
}

func NewServiceStore(window time.Duration) *ServiceStore {
	s := &model.Store{
		Traces: make(map[string]*model.TraceSummary),
		Heap:   model.MinHeap{},
	}
	heap.Init(&s.Heap)
	return &ServiceStore{
		store:  s,
		window: window,
	}
}

func (s *ServiceStore) IngestSingleSpan(span model.Span) {
	// now := time.Now().UnixNano()
	// cutoff := now - s.window.Nanoseconds()
	s.store.Mu.Lock()
	defer s.store.Mu.Unlock()
	summary, exists := s.store.Traces[span.TraceID]

	if !exists {
		summary = &model.TraceSummary{
			TraceID:      span.TraceID,
			Status:       "ok",
			MinStartTime: span.StartTime,
			MaxEndTime:   span.EndTime,
		}
		s.store.Traces[span.TraceID] = summary
	}
	if span.ParentSpanID == "" {
		summary.RootService = span.Service
		summary.RootOperation = span.Operation
	}

	if span.Status == "error" {
		summary.Status = "error"
	}

	summary.Spans = append(summary.Spans, span)
	summary.SpanCount++

	if span.StartTime < summary.MinStartTime {
		summary.MinStartTime = span.StartTime
	}
	if span.EndTime > summary.MaxEndTime {
		summary.MaxEndTime = span.EndTime
	}

	summary.DurationMs = float64(summary.MaxEndTime-summary.MinStartTime) / 1_000_000
	summary.StartTime = summary.MinStartTime

	// update latest time for eviction index
	if span.StartTime > summary.LatestTime {
		summary.LatestTime = span.StartTime
	}

	// STEP 7: push to eviction index
	// we push on every span, old entries become stale
	// eviction goroutine handles lazy deletion
	heap.Push(&s.store.Heap, model.HeapEntry{
		Timestamp: span.StartTime,
		TraceID:   span.TraceID,
	})
}

func (s *ServiceStore) EvictOldTraces() {
	now := time.Now().UnixNano()
	cutoff := now - s.window.Nanoseconds()
	for {
		s.store.Mu.Lock()
		if s.store.Heap.Len() == 0 {
			s.store.Mu.Unlock()
		}
		oldest := s.store.Heap[0]

		if oldest.Timestamp >= cutoff {
			s.store.Mu.Unlock()
			break
		}
		heap.Pop(&s.store.Heap)
		summary, exists := s.store.Traces[oldest.TraceID]
		if !exists {
			s.store.Mu.Unlock()
			continue
		}
		if summary.LatestTime >= cutoff {
			s.store.Mu.Unlock()
			continue
		}
		delete(s.store.Traces, oldest.TraceID)
		s.store.Mu.Unlock()
	}
}

func (s *ServiceStore) GetAll(limit int, after, before int64) []model.TraceSummary {
	s.store.Mu.RLock()
	defer s.store.Mu.RUnlock()

	result := make([]model.TraceSummary, 0, len(s.store.Traces))
	for _, summary := range s.store.Traces {

		// apply after/before filters if provided
		if after > 0 && summary.StartTime <= after {
			continue
		}
		if before > 0 && summary.StartTime >= before {
			continue
		}

		result = append(result, *summary)

		if limit > 0 && len(result) >= limit {
			break
		}
	}
	return result
}

func (s *ServiceStore) GetOne(traceID string) (*model.TraceSummary, bool) {
	s.store.Mu.RLock()
	defer s.store.Mu.RUnlock()

	summary, exists := s.store.Traces[traceID]
	if !exists {
		return nil, false
	}

	// return a copy so the caller cannot mutate store state
	copy := *summary
	return &copy, true
}
