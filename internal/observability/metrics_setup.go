package observability

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

type MetricsDeclaration struct {
	Name string
}

func NewMetricsDeclaration(name string) *MetricsDeclaration {
	return &MetricsDeclaration{
		Name: name,
	}
}

// FIND DOCUMENTATION: https://prometheus.io/docs/guides/go-application/#how-go-exposition-works
func NewMetricsRegistry() *prometheus.Registry {
	reg := prometheus.NewRegistry()
	reg.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
	)
	return reg
}

// FIND DOCUMENTATION: https://prometheus.io/docs/guides/go-application/#adding-your-own-metrics
type Metrics struct {
	AppCount      prometheus.Counter
	AppDuration   prometheus.Histogram
	AppErrorCount prometheus.Counter
}

func (md *MetricsDeclaration) NewMetrics(reg prometheus.Registerer) *Metrics {
	f := promauto.With(reg)

	return &Metrics{
		AppCount: f.NewCounter(prometheus.CounterOpts{
			Name: md.Name + "_executions_total",
			Help: "Total " + md.Name + " request count.",
		}),
		AppDuration: f.NewHistogram(prometheus.HistogramOpts{
			Name: md.Name + "_duration_seconds",
			Help: "Duration of " + md.Name + " requests in seconds.",
		}),
		AppErrorCount: f.NewCounter(prometheus.CounterOpts{
			Name: md.Name + "_errors_total",
			Help: "Total number of errors in " + md.Name + " requests.",
		}),
	}
}
