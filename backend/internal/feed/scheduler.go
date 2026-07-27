package feed

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"voidrss/internal/config"
	"voidrss/internal/store"
)

type Scheduler struct {
	cfg     config.Config
	store   *store.Store
	fetcher *Fetcher
	logger  *slog.Logger
}

func NewScheduler(
	cfg config.Config,
	repository *store.Store,
	fetcher *Fetcher,
	logger *slog.Logger,
) *Scheduler {
	return &Scheduler{cfg: cfg, store: repository, fetcher: fetcher, logger: logger}
}

func (s *Scheduler) Run(ctx context.Context) {
	ticker := time.NewTicker(20 * time.Second)
	defer ticker.Stop()
	s.runDue(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.runDue(ctx)
		}
	}
}

func (s *Scheduler) runDue(ctx context.Context) {
	subscriptions, err := s.store.DueFeeds(ctx, s.cfg.FetchWorkers*2)
	if err != nil {
		s.logger.Error("load due feeds", "error", err)
		return
	}
	var group sync.WaitGroup
	workers := make(chan struct{}, s.cfg.FetchWorkers)
	for _, subscription := range subscriptions {
		claimed, claimErr := s.store.ClaimFeed(ctx, subscription.ID)
		if claimErr != nil {
			s.logger.Error("claim feed", "feed_id", subscription.ID, "error", claimErr)
			continue
		}
		if !claimed {
			continue
		}
		group.Add(1)
		workers <- struct{}{}
		go func(item store.Feed) {
			defer group.Done()
			defer func() { <-workers }()
			if fetchErr := s.fetcher.FetchFeed(ctx, item); fetchErr != nil {
				s.logger.Warn("feed fetch failed", "feed_id", item.ID, "error", fetchErr)
			}
		}(subscription)
	}
	group.Wait()
}
