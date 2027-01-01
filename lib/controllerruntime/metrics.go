package controllerruntime

import (
	"log/slog"

	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"
	"google.golang.org/protobuf/proto"
)

type gathererCollector struct {
	logger   *slog.Logger
	gatherer prometheus.Gatherer
}

// Describe implements prometheus.Collector.
func (c *gathererCollector) Describe(ch chan<- *prometheus.Desc) {}

// Collect implements prometheus.Collector.
func (c *gathererCollector) Collect(ch chan<- prometheus.Metric) {
	families, err := c.gatherer.Gather()
	if err != nil {
		c.logger.Warn("error while gathering controller runtime metrics", "err", err)
	}

	for _, family := range families {
		desc := prometheus.NewDesc(family.GetName(), family.GetHelp(), nil, nil)

		for _, metric := range family.GetMetric() {
			ch <- gatheredMetric{desc: desc, metric: metric}
		}
	}
}

type gatheredMetric struct {
	desc   *prometheus.Desc
	metric *dto.Metric
}

// Desc implements prometheus.Metric.
func (m gatheredMetric) Desc() *prometheus.Desc {
	return m.desc
}

// Write implements prometheus.Metric.
func (m gatheredMetric) Write(out *dto.Metric) error {
	proto.Merge(out, m.metric)

	return nil
}

// Ensure *gathererCollector implements prometheus.Collector.
var _ prometheus.Collector = (*gathererCollector)(nil)

// Ensure gatheredMetric implements prometheus.Metric.
var _ prometheus.Metric = gatheredMetric{}
