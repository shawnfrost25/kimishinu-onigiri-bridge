package normalize

import (
	"context"
	"kimishinu/internal/observability"
	"time"
)

type Prom struct {
	metrics *observability.Metrics
}

func NewProm(metrics *observability.Metrics) *Prom {
	if metrics == nil {
		return nil
	}
	return &Prom{
		metrics: metrics,
	}
}

func (p *Prom) Observe(start time.Time, failed bool) {
	p.metrics.AppCount.Inc()
	p.metrics.AppDuration.Observe(time.Since(start).Seconds())
	if failed {
		p.metrics.AppErrorCount.Inc()
	}
}

type Worker[T any] interface {
	work(context.Context, T) (bool, error)
}

type WorkFunc[T any] struct {
	F func(context.Context, T) (bool, error)
	P *Prom
}

func (w WorkFunc[T]) Run(ctx context.Context, arg T) error {
	start := time.Now()
	failed, err := w.F(ctx, arg)
	if w.P != nil {
		w.P.Observe(start, failed)
	}
	return err
}
