package model

import "sync"

type Store struct {
	Mu     sync.RWMutex
	Traces map[string]*TraceSummary
	Heap   MinHeap
}
