package application

import (
	"context"
	"sync"
)

type operationLocks struct {
	mu      sync.Mutex
	entries map[string]*operationLock
}

type operationLock struct {
	token chan struct{}
	refs  int
}

func (l *operationLocks) acquire(ctx context.Context, id string) (func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	l.mu.Lock()
	if l.entries == nil {
		l.entries = make(map[string]*operationLock)
	}
	entry := l.entries[id]
	if entry == nil {
		entry = &operationLock{token: make(chan struct{}, 1)}
		entry.token <- struct{}{}
		l.entries[id] = entry
	}
	entry.refs++
	l.mu.Unlock()

	unref := func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		entry.refs--
		if entry.refs == 0 {
			delete(l.entries, id)
		}
	}
	select {
	case <-ctx.Done():
		unref()
		return nil, ctx.Err()
	case <-entry.token:
		release := func() { entry.token <- struct{}{}; unref() }
		if err := ctx.Err(); err != nil {
			release()
			return nil, err
		}
		return release, nil
	}
}
