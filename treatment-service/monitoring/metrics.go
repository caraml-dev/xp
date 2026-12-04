package monitoring

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// Reasons an assigned treatment log was dropped instead of published.
const (
	dropReasonQueueFull         = "queue_full"
	dropReasonProducerQueueFull = "producer_queue_full"
	dropReasonProduceFailed     = "produce_failed"
	dropReasonDeliveryFailed    = "delivery_failed"
)

// droppedLogsCounter counts assigned treatment logs that were dropped, by reason.
var droppedLogsCounter = promauto.NewCounterVec(prometheus.CounterOpts{
	Namespace: "mlp",
	Subsystem: "xp_treatment_service",
	Name:      "assigned_treatment_log_dropped_count",
	Help:      "Number of assigned treatment logs dropped instead of published",
}, []string{"reason"})
