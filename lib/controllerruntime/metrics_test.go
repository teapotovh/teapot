package controllerruntime

import (
	"errors"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"
	"github.com/stretchr/testify/require"
)

var errGatherFailed = errors.New("gather failed")

func TestGathererCollector(t *testing.T) {
	t.Parallel()

	input := prometheus.NewRegistry()

	gauge := prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "test_gauge",
		Help: "Test gauge.",
	})
	input.MustRegister(gauge)
	gauge.Set(3)

	histogram := prometheus.NewHistogram(prometheus.HistogramOpts{
		Name:    "test_histogram",
		Help:    "Test histogram.",
		Buckets: []float64{1, 2},
	})
	input.MustRegister(histogram)
	histogram.Observe(0.5)
	histogram.Observe(1.5)

	labeled := prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "test_labeled_gauge",
		Help: "Test labeled gauge.",
	}, []string{"a", "b"})
	input.MustRegister(labeled)
	labeled.WithLabelValues("x", "y").Set(2)

	output := prometheus.NewRegistry()
	output.MustRegister(&gathererCollector{
		logger:   testLogger(),
		gatherer: input,
	})

	families, err := output.Gather()
	require.NoError(t, err)

	family := func(name string) *dto.MetricFamily {
		for _, family := range families {
			if family.GetName() == name {
				return family
			}
		}

		t.Fatalf("metric family %q not found", name)

		return nil
	}

	require.Equal(t, 3.0, family("test_gauge").GetMetric()[0].GetGauge().GetValue())

	histogramMetric := family("test_histogram").GetMetric()[0].GetHistogram()
	require.Equal(t, uint64(2), histogramMetric.GetSampleCount())
	require.Equal(t, 2.0, histogramMetric.GetSampleSum())
	require.Len(t, histogramMetric.GetBucket(), 2)
	require.Equal(t, 1.0, histogramMetric.GetBucket()[0].GetUpperBound())
	require.Equal(t, uint64(1), histogramMetric.GetBucket()[0].GetCumulativeCount())
	require.Equal(t, 2.0, histogramMetric.GetBucket()[1].GetUpperBound())
	require.Equal(t, uint64(2), histogramMetric.GetBucket()[1].GetCumulativeCount())

	labeledMetric := family("test_labeled_gauge").GetMetric()[0]
	require.Equal(t, 2.0, labeledMetric.GetGauge().GetValue())
	require.Equal(t, []*dto.LabelPair{
		{Name: new("a"), Value: new("x")},
		{Name: new("b"), Value: new("y")},
	}, labeledMetric.GetLabel())
}

func TestGathererCollectorError(t *testing.T) {
	t.Parallel()

	output := prometheus.NewRegistry()
	output.MustRegister(&gathererCollector{
		logger: testLogger(),
		gatherer: prometheus.GathererFunc(func() ([]*dto.MetricFamily, error) {
			return nil, errGatherFailed
		}),
	})

	families, err := output.Gather()
	require.NoError(t, err)
	require.Empty(t, families)
}
