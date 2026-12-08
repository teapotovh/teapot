package web

import (
	"errors"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/teapotovh/teapot/lib/httphandler"
)

const (
	metricsNamespace = "files"
	metricsSubsystem = "web"

	metricsStatusSuccess = "success"
	metricsStatusError   = "error"

	metricsOperationBrowse    = "browse"
	metricsOperationDownload  = "download"
	metricsOperationUpload    = "upload"
	metricsOperationRename    = "rename"
	metricsOperationDelete    = "delete"
	metricsOperationNewFolder = "newfolder"
)

type metrics struct {
	uploadBytes       prometheus.Counter
	downloadBytes     prometheus.Counter
	operationDuration *prometheus.HistogramVec
}

func (m *metrics) initMetrics() {
	m.uploadBytes = prometheus.NewCounter(prometheus.CounterOpts{
		Namespace: metricsNamespace,
		Subsystem: metricsSubsystem,
		Name:      "upload_bytes_total",
		Help:      "Total number of bytes uploaded through the web interface",
	})

	m.downloadBytes = prometheus.NewCounter(prometheus.CounterOpts{
		Namespace: metricsNamespace,
		Subsystem: metricsSubsystem,
		Name:      "download_bytes_total",
		Help:      "Total number of bytes downloaded through the web interface",
	})

	m.operationDuration = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Namespace: metricsNamespace,
			Subsystem: metricsSubsystem,
			Name:      "operation_duration_seconds",
			Help:      "Duration of web operations in seconds",
			Buckets:   prometheus.DefBuckets,
		},
		[]string{"operation", "status"},
	)
}

func (m *metrics) addUploadBytes(size int64) {
	m.uploadBytes.Add(float64(size))
}

func (m *metrics) addDownloadBytes(size int64) {
	m.downloadBytes.Add(float64(size))
}

func (m *metrics) observeOperation(operation string, start time.Time, err error) {
	status := metricsStatusSuccess

	if err != nil {
		if _, ok := errors.AsType[httphandler.RedirectError](err); !ok {
			status = metricsStatusError
		}
	}

	m.operationDuration.WithLabelValues(operation, status).Observe(time.Since(start).Seconds())
}

// Metrics implements observability.Metrics.
func (web *Web) Metrics() []prometheus.Collector {
	collectors := []prometheus.Collector{
		web.metrics.uploadBytes,
		web.metrics.downloadBytes,
		web.metrics.operationDuration,
	}

	return append(collectors, web.webAuth.Metrics()...)
}
