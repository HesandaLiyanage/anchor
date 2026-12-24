package observability

import (
	"net/http"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Metrics holds Prometheus collectors for the Anchor HTTP server.
type Metrics struct {
	registry        *prometheus.Registry
	httpRequests    *prometheus.CounterVec
	httpReqDuration *prometheus.HistogramVec
}

// NewMetrics creates an isolated Prometheus registry with Anchor HTTP metrics.
func NewMetrics() *Metrics {
	reg := prometheus.NewRegistry()

	reqs := prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "anchor_http_requests_total",
		Help: "Total HTTP requests processed by anchor-server.",
	}, []string{"method", "status"})

	dur := prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "anchor_http_request_duration_seconds",
		Help:    "HTTP request latency distribution in seconds.",
		Buckets: prometheus.DefBuckets,
	}, []string{"method"})

	reg.MustRegister(reqs, dur)
	return &Metrics{
		registry:        reg,
		httpRequests:    reqs,
		httpReqDuration: dur,
	}
}

// ObserveHTTP records a single completed HTTP request.
func (m *Metrics) ObserveHTTP(method string, status int, elapsed time.Duration) {
	if m == nil {
		return
	}
	m.httpRequests.WithLabelValues(method, strconv.Itoa(status)).Inc()
	m.httpReqDuration.WithLabelValues(method).Observe(elapsed.Seconds())
}

// Handler returns the Prometheus scrape HTTP handler.
func (m *Metrics) Handler() http.Handler {
	return promhttp.HandlerFor(m.registry, promhttp.HandlerOpts{})
}
