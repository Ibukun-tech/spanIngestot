package worker

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/Ibukun-tech/spanIngestor/internal/model"
	"github.com/Ibukun-tech/spanIngestor/internal/service"
)

// Got this inspiration from connection pool for http connections in networking
type Pool struct {
	store      *service.ServiceStore
	spanCh     chan []model.Span
	numWorkers int
	evictTime  time.Duration
}

func NewPool(s *service.ServiceStore, numWorkers int, bufferSize int, evictEvery time.Duration) *Pool {
	return &Pool{
		store:      s,
		spanCh:     make(chan []model.Span, bufferSize),
		numWorkers: numWorkers,
		evictTime:  evictEvery,
	}
}

// Start launches the worker pool and eviction goroutine
// it blocks until ctx is cancelled, then drains and shuts down cleanly
func (p *Pool) Start(ctx context.Context) {
	// start N workers
	for i := 0; i < p.numWorkers; i++ {
		go p.runWorker(ctx, i)
	}

	// start single eviction goroutine
	go p.runEviction(ctx)

	// block until context cancelled
	<-ctx.Done()
	log.Println("pool: context cancelled, shutting down")
}

// Submit pushes a batch onto the channel
// called by the HTTP handler
// returns false if the channel is full — caller should 503
func (p *Pool) Submit(spans []model.Span) bool {
	select {
	case p.spanCh <- spans:
		return true
	default:
		// channel full, apply backpressure
		return false
	}
}

func (p *Pool) runWorker(ctx context.Context, id int) {
	log.Printf("worker %d: started", id)
	for {
		select {
		case spans, ok := <-p.spanCh:
			if !ok {
				// channel closed, exit
				log.Printf("worker %d: channel closed, exiting", id)
				return
			}
			// process each span in the batch
			// fmt.Println(spans)
			for _, span := range spans {
				fmt.Println(span.TraceID, "in the run worker")
				p.store.IngestSingleSpan(span)
			}
		case <-ctx.Done():

			for {
				select {
				case spans := <-p.spanCh:
					for _, span := range spans {
						p.store.IngestSingleSpan(span)
					}
				default:
					log.Printf("worker %d: drained, exiting", id)
					return
				}
			}
		}
	}
}

func (p *Pool) runEviction(ctx context.Context) {
	ticker := time.NewTicker(p.evictTime)
	defer ticker.Stop()

	log.Println("eviction: started")
	for {
		select {
		case <-ticker.C:
			p.store.EvictOldTraces()
		case <-ctx.Done():

			p.store.EvictOldTraces()
			log.Println("eviction: final evict done, exiting")
			return
		}
	}
}
