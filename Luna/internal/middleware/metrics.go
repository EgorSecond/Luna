package middleware

import (
	"regexp"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus"
)

// ── Metric definitions ────────────────────────────────────────────────────────

var (
	httpRequestsTotal = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "http_requests_total",
			Help: "Total number of HTTP requests processed, partitioned by method, path, and status code.",
		},
		[]string{"method", "path", "status_code"},
	)

	httpRequestDuration = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "http_request_duration_seconds",
			Help:    "HTTP request latency distributions, partitioned by method and path.",
			Buckets: []float64{.005, .01, .025, .05, .1, .25, .5, 1, 2.5},
		},
		[]string{"method", "path"},
	)

	httpRequestsInFlight = prometheus.NewGauge(
		prometheus.GaugeOpts{
			Name: "http_requests_in_flight",
			Help: "Current number of in-flight HTTP requests.",
		},
	)
)

func init() {
	prometheus.MustRegister(
		httpRequestsTotal,
		httpRequestDuration,
		httpRequestsInFlight,
	)
}

// ── Path normalisation ────────────────────────────────────────────────────────

// numericSegment matches path segments that are pure integers, e.g. /tasks/123.
var numericSegment = regexp.MustCompile(`/\d+`)

// normalizePath replaces every numeric path segment with the :id placeholder so
// that Prometheus does not create a new label value for every resource ID.
//
//	/api/v1/tasks/123/comments  →  /api/v1/tasks/:id/comments
//
// This is only the fallback for unmatched (404) routes; matched routes already
// carry the parameterised template via gin's c.FullPath().
func normalizePath(raw string) string {
	return numericSegment.ReplaceAllString(raw, "/:id")
}

// ── Middleware ─────────────────────────────────────────────────────────────────

// PrometheusMiddleware is a Gin middleware that records three metrics per request:
//
//   - http_requests_in_flight       (gauge)     — active concurrent requests
//   - http_requests_total           (counter)   — total requests by method/path/status
//   - http_request_duration_seconds (histogram) — latency by method/path
//
// It MUST be placed before the rate-limiter in the middleware chain so that
// rejected (429) requests are still measured.
func PrometheusMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		httpRequestsInFlight.Inc()
		start := time.Now()

		c.Next()

		httpRequestsInFlight.Dec()

		// c.FullPath() returns the registered route template, e.g.
		// "/api/v1/tasks/:id" — already normalised by Gin.
		// For unmatched routes it returns ""; apply regex fallback to avoid
		// unbounded cardinality from arbitrary client-supplied URLs.
		path := c.FullPath()
		if path == "" {
			path = normalizePath(c.Request.URL.Path)
		}

		method := c.Request.Method
		status := strconv.Itoa(c.Writer.Status())
		elapsed := time.Since(start).Seconds()

		httpRequestsTotal.WithLabelValues(method, path, status).Inc()
		httpRequestDuration.WithLabelValues(method, path).Observe(elapsed)
	}
}
