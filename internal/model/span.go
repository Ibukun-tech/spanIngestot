package model
type Span struct {
    TraceID      string            `json:"trace_id"`
    SpanID       string            `json:"span_id"`
    ParentSpanID string            `json:"parent_span_id,omitempty"`
    Service      string            `json:"service"`
    Operation    string            `json:"operation"`
    StartTime    int64             `json:"start_time"`
    EndTime      int64             `json:"end_time"`
    Status       string            `json:"status"`
    Tags         map[string]string `json:"tags,omitempty"`
}

type IngestRequest struct {
    Spans []Span `json:"spans"`
}
type TraceListResponse struct {
    Total  int            `json:"total"`
    Traces []TraceSummary `json:"traces"`
}