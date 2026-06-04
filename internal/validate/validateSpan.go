package spans

import (
	"fmt"

	"github.com/Ibukun-tech/spanIngestor/internal/model"
)

func ValidateSpans(spans []model.Span) error {

	// still writing it plainly it can be done step by step
	for i, s := range spans {
		if s.TraceID == ""    { return fmt.Errorf("span[%d]: trace_id required", i) }
		if s.SpanID == ""     { return fmt.Errorf("span[%d]: span_id required", i) }
		if s.Service == ""    { return fmt.Errorf("span[%d]: service required", i) }
		if s.Operation == ""  { return fmt.Errorf("span[%d]: operation required", i) }
		if s.StartTime == 0   { return fmt.Errorf("span[%d]: start_time required", i) }
		if s.EndTime == 0     { return fmt.Errorf("span[%d]: end_time required", i) }
		if s.EndTime < s.StartTime { return fmt.Errorf("span[%d]: end_time before start_time", i) }
		if s.Status == ""     { return fmt.Errorf("span[%d]: status required", i) }
	}
	return nil
}