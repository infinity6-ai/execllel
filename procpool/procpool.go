package procpool

import (
	"context"
	"os"
	"runtime"
	"strconv"
	"sync"
)

// EnvMaxProcs is the environment variable used by execllel to configure default process concurrency.
const EnvMaxProcs = "EXECLLEL_MAX_PROCS"

var (
	defaultMu   sync.RWMutex
	defaultPool *Pool
)

// Pool manages process execution slots using a token-based concurrency pool.
type Pool struct {
	size int
	sem  chan struct{}
}

// New creates a new token pool with the given capacity.
// If max == 0, it defaults to runtime.GOMAXPROCS(0).
// If max < 0, concurrency is unlimited (no tokens required).
func New(max int) *Pool {
	if max == 0 {
		max = runtime.GOMAXPROCS(0)
	}

	var sem chan struct{}
	if max > 0 {
		sem = make(chan struct{}, max)
	}

	return &Pool{
		size: max,
		sem:  sem,
	}
}

// NewUnlimited creates a pool with unlimited concurrency.
func NewUnlimited() *Pool {
	return New(-1)
}

// Size returns the configured maximum concurrency (or <= 0 if unlimited).
func (p *Pool) Size() int {
	if p == nil {
		return 0
	}
	return p.size
}

// Active returns the number of currently acquired tokens.
func (p *Pool) Active() int {
	if p == nil || p.sem == nil {
		return 0
	}
	return len(p.sem)
}

// Acquire requests an execution token, blocking until one is available or ctx is cancelled.
// It returns a release function that must be called (typically via defer) when execution completes.
func (p *Pool) Acquire(ctx context.Context) (release func(), err error) {
	if p == nil || p.sem == nil {
		return func() {}, nil
	}

	if ctx == nil {
		ctx = context.Background()
	}

	select {
	case p.sem <- struct{}{}:
		var once sync.Once
		return func() {
			once.Do(func() {
				<-p.sem
			})
		}, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// TryAcquire attempts to acquire an execution token without blocking.
// Returns (release, true) if acquired, or (nil, false) if no tokens are available.
func (p *Pool) TryAcquire() (release func(), ok bool) {
	if p == nil || p.sem == nil {
		return func() {}, true
	}

	select {
	case p.sem <- struct{}{}:
		var once sync.Once
		return func() {
			once.Do(func() {
				<-p.sem
			})
		}, true
	default:
		return nil, false
	}
}

// Default returns the process-wide default token pool.
// If not explicitly set via SetDefault, it initializes with GOMAXPROCS (or EXECLLEL_MAX_PROCS if set).
func Default() *Pool {
	defaultMu.RLock()
	p := defaultPool
	defaultMu.RUnlock()
	if p != nil {
		return p
	}

	defaultMu.Lock()
	defer defaultMu.Unlock()
	if defaultPool == nil {
		max := 0
		if v := os.Getenv(EnvMaxProcs); v != "" {
			if n, err := strconv.Atoi(v); err == nil {
				max = n
			}
		}
		defaultPool = New(max)
	}
	return defaultPool
}

// SetDefault sets the process-wide default token pool.
func SetDefault(p *Pool) {
	defaultMu.Lock()
	defer defaultMu.Unlock()
	defaultPool = p
}

// ResetDefault resets the process-wide default pool to uninitialized state.
func ResetDefault() {
	defaultMu.Lock()
	defer defaultMu.Unlock()
	defaultPool = nil
}
