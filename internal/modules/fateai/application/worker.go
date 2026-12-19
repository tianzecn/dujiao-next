package application

import (
	"context"
	"sync"
	"time"

	"github.com/dujiao-next/internal/logger"
)

// Worker 负责 FateAI 购卡队列执行与核销状态增量轮询，实现 app.Service 接口，不依赖 Redis 也可稳定运行。
type Worker struct {
	service *Service
	mu      sync.Mutex
	cancel  context.CancelFunc
	done    chan struct{}
}

func NewWorker(service *Service) *Worker {
	return &Worker{service: service}
}

func (w *Worker) Name() string {
	return "fateai-worker"
}

func (w *Worker) Start(ctx context.Context) error {
	if w == nil || w.service == nil {
		return nil
	}
	runCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})

	w.mu.Lock()
	w.cancel = cancel
	w.done = done
	w.mu.Unlock()
	defer close(done)

	pollInterval := w.service.GetPollInterval()
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()

	// 启动后立即巡检一次历史待购卡与在途核销单
	w.tick(runCtx)

	for {
		select {
		case <-runCtx.Done():
			return nil
		case <-w.service.WakeChannel():
			if err := w.service.ProcessDuePurchases(runCtx); err != nil {
				logger.Warnw("fateai_worker_purchase_sweep_failed", "error", err)
			}
		case <-ticker.C:
			w.tick(runCtx)
			nextInterval := w.service.GetPollInterval()
			if nextInterval != pollInterval {
				pollInterval = nextInterval
				ticker.Reset(pollInterval)
			}
		}
	}
}

func (w *Worker) tick(ctx context.Context) {
	if err := w.service.ProcessDuePurchases(ctx); err != nil {
		logger.Warnw("fateai_worker_purchase_sweep_failed", "error", err)
	}
	if _, err := w.service.PollIncrementalRedeems(ctx, false); err != nil {
		logger.Warnw("fateai_worker_redeem_poll_failed", "error", err)
	}
}

func (w *Worker) Stop(ctx context.Context) error {
	if w == nil {
		return nil
	}
	w.mu.Lock()
	cancel := w.cancel
	done := w.done
	w.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if done == nil {
		return nil
	}
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
