# Span Ingestion Server — Design Document

## Storage Design

My starting point was thinking about how databases solve this problem at the
storage layer. I came in thinking about hash indexes and LSM trees — the same
structures that power systems like LevelDB and Cassandra. A hash index gives
you O(1) lookup by key. An LSM tree gives you fast sequential writes and
time-ordered data that survives restarts. Those two ideas shaped the design
directly.

The primary structure is `map[traceID]*TraceSummary` — a hash index. Every span
carries a `trace_id`. Whether it is a root span or a child, whether it arrives
first or last, the trace ID is always present. The ingest path is always the
same: hash the trace ID, look up the summary, create it if it does not exist,
append the span. Out-of-order arrival is not a special case. It is just an
append to an entry that already exists.

The root span is the one with no `parent_span_id`. It could arrive before or
after its children. When it arrives we set `RootService` and `RootOperation`
on the summary. If children arrived first the summary already exists and we
fill in those two fields. No reprocessing needed.

The second structure is a min-heap of `(timestamp, traceID)` pairs — the
eviction index. This is the append log idea applied to eviction: every ingest
appends a new entry to the heap, and the heap stays sorted by time so the
eviction goroutine can always find the oldest entry in O(1) without scanning
the entire map. The heap is not the source of truth. The map is. The heap only
exists to make time-ordered eviction fast — the same reason LSM trees maintain
sorted SSTables on disk.

The `TraceSummary` keeps `MinStartTime`, `MaxEndTime`, `SpanCount`, `Status`,
`LatestTime`, and `DurationMs` current on every ingest so dashboard reads are
O(1). `DurationMs` is `(MaxEndTime - MinStartTime) / 1_000_000`. Two boundary
fields are needed because any arriving span could extend either end.

---

## Eviction and the Window Choice

Before settling on the rolling window I thought carefully about window types.
There are four canonical options from stream processing:

A **tumbling window** assigns every event to exactly one fixed bucket — clean
but harsh. A span arriving one second late falls into the wrong bucket forever.

A **hopping window** uses overlapping fixed buckets for smoothing — but a span
can appear in multiple windows, which causes double-counting problems for trace
assembly.

A **session window** groups events by inactivity gaps — the right model for
user sessions but wrong here because a trace has a defined start and end, not
an inactivity boundary.

A **sliding window** contains all events within a moving interval anchored to
the present. No fixed buckets, no overlap, no double-counting. The cutoff is
`now - WINDOW_MINUTES` and it moves forward with real time. This is the correct
model for a tracing system where you want to see everything that happened in
the last N minutes, continuously updated.

On ingest every span is checked against the cutoff using its `start_time` —
event time, not ingestion time. A span that happened 28 minutes ago and arrives
now is accepted. A span that happened 31 minutes ago is discarded. Clock skew
in the other direction — a future timestamp — is clamped to now.

In the background a single eviction goroutine runs on a 30-second ticker. Each
tick it loops the heap, popping entries older than the cutoff. Each pop is its
own lock acquire and release — not one lock held for the whole loop. Two lazy
deletion cases exist: if the trace no longer exists in the map it was already
deleted. If the trace exists but its `LatestTime` is within the window, a newer
span arrived after this heap entry was pushed — stale entry, discard and
continue. Only genuinely expired traces are deleted from the map.

---

## Concurrency

The store has one `sync.RWMutex`. Reads acquire `RLock` — multiple dashboard
requests proceed simultaneously. Writes acquire `Lock` — ingest and eviction
are exclusive.

The HTTP handler never writes to the store directly. It decodes the batch,
pushes it onto a buffered channel, and returns 202 immediately. A fixed pool of
N worker goroutines started at boot drain that channel and call `store.Ingest`.
The channel is the buffer between the HTTP layer and the storage layer. If the
channel is full the handler returns 503 — deliberate backpressure rather than
unbounded memory growth.

The tradeoff is contention on a single mutex. Every writer serialises at the
same lock. Under moderate load this is acceptable. Under heavy load it becomes
the bottleneck.

---

## What Breaks First

Under 10x load the single mutex breaks first.

Ten times the workers means ten times the concurrent writers all queuing on
`store.mu.Lock()`. The channel buffer fills faster than workers drain it. Once
full the HTTP handler blocks on submit instead of returning 202 immediately.
Ingest latency climbs from microseconds to milliseconds and the 503 rate rises.

The eviction goroutine makes this worse. It also acquires the write lock and
competes with ingest workers. If ingest workers constantly hold the lock,
eviction cannot acquire it. Eviction falls behind. Expired traces accumulate.
Memory grows unbounded until the process is killed by the OS.

The failure sequence is: lock contention → channel buffer full → 503s →
eviction starvation → memory growth → OOM.

---

## What I Would Do Differently

**Shard the store.** Instead of one map with one lock, use N shards each with
its own mutex. Route spans by `traceID % N`. Workers on different traces never
contend. Lock contention drops by factor of N. This is the highest leverage
change.

**Move to LSM-backed persistence.** Right now all data is lost on restart. The
natural evolution is a write-ahead log on ingest and an LSM tree for sorted,
time-ordered storage on disk — the same architecture as Jaeger and Zipkin under
the hood. The in-memory hash index becomes a cache in front of durable storage.

**Separate the eviction index lock from the primary map lock.** Right now both
structures share one mutex. Two locks would let ingest and eviction proceed more
independently.

**Add a metrics endpoint.** Channel depth, eviction lag, active trace count,
lock wait time. Without visibility you are guessing about where the bottleneck
is under load
