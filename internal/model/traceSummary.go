package model

type TraceSummary struct {
	TraceID       string  `json:"trace_id"`
	RootService   string  `json:"root_service"`
	RootOperation string  `json:"root_operation"`
	SpanCount     int     `json:"span_count"`
	DurationMs    float64 `json:"duration_ms"`
	StartTime     int64   `json:"start_time"`
	Status        string  `json:"status"`
	Spans         []Span  `json:"-"` // full spans for GET /traces/:id
	LatestTime    int64   `json:"-"` // drives eviction index

	MinStartTime int64 `json:"-"`
	MaxEndTime   int64 `json:"-"`
}
