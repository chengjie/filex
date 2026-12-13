package orgsync

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"time"
)

type Service struct {
	repo    *Repository
	source  Source
	lock    sync.Mutex
	running atomic.Bool
}

func New(repo *Repository, source Source) *Service { return &Service{repo: repo, source: source} }
func (s *Service) Status(ctx context.Context) (Status, error) {
	st, err := s.repo.Status(ctx)
	st.Running = s.running.Load()
	return st, err
}
func (s *Service) Run(ctx context.Context, actor int64) (Status, error) {
	if !s.lock.TryLock() {
		return Status{}, ErrBusy
	}
	defer s.lock.Unlock()
	s.running.Store(true)
	defer s.running.Store(false)
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	if err := s.repo.Init(ctx); err != nil {
		return Status{}, ErrConflict
	}
	snap, err := s.source.Fetch(ctx)
	var st Status
	if err == nil {
		st, err = s.repo.Apply(ctx, snap, actor)
	}
	if err != nil {
		code := "apply_failed"
		if errors.Is(err, ErrSnapshot) {
			code = "invalid_snapshot"
		} else if errors.Is(err, ErrUpstream) {
			code = "upstream_unavailable"
		} else if errors.Is(err, ErrConflict) {
			code = "identity_or_group_conflict"
		}
		// Even a cancelled request must leave a durable, sanitized failure record.
		recordCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if e := s.repo.Failure(recordCtx, code); e != nil {
			return Status{}, errors.New("status_write_failed")
		}
		st, _ = s.Status(recordCtx)
		return st, errors.New(code)
	}
	return st, nil
}

// Start is called only after bootstrap; disabled configurations never fetch.
func (s *Service) Start(ctx context.Context) {
	_, _ = s.Run(ctx, 0)
	ticker := time.NewTicker(time.Duration(s.repo.cfg.IntervalSeconds) * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			_, _ = s.Run(ctx, 0)
		}
	}
}
