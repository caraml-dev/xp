package monitoring

import (
	"errors"
	"testing"
	"time"

	"github.com/confluentinc/confluent-kafka-go/kafka"
	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/stretchr/testify/assert"
)

type fakeKafkaProducer struct {
	produced      []*kafka.Message
	deliveryChans []chan kafka.Event
	produceErrs   []error // returned in order, one per Produce call; nil when exhausted
	events        chan kafka.Event
}

func (f *fakeKafkaProducer) GetMetadata(*string, bool, int) (*kafka.Metadata, error) {
	return nil, nil
}

func (f *fakeKafkaProducer) Produce(msg *kafka.Message, deliveryChan chan kafka.Event) error {
	f.deliveryChans = append(f.deliveryChans, deliveryChan)
	var err error
	if len(f.produceErrs) > 0 {
		err, f.produceErrs = f.produceErrs[0], f.produceErrs[1:]
	}
	if err == nil {
		f.produced = append(f.produced, msg)
	}
	return err
}

func (f *fakeKafkaProducer) Events() chan kafka.Event {
	return f.events
}

func testLogs(n int) []*AssignedTreatmentLog {
	logs := make([]*AssignedTreatmentLog, n)
	for i := range logs {
		logs[i] = &AssignedTreatmentLog{ProjectID: 1, RequestID: "req"}
	}
	return logs
}

func TestKafkaLogPublisherPublishDoesNotWaitForDelivery(t *testing.T) {
	producer := &fakeKafkaProducer{}
	publisher := &KafkaLogPublisher{topic: "topic", producer: producer}

	// The fake never sends delivery reports, so this would hang if Publish waited for them.
	err := publisher.Publish(testLogs(3))

	assert.NoError(t, err)
	assert.Len(t, producer.produced, 3)
	for _, c := range producer.deliveryChans {
		assert.Nil(t, c, "Produce should use the producer's Events() channel, not a per-call delivery channel")
	}
}

func TestKafkaLogPublisherPublishDropsWhenProducerQueueFull(t *testing.T) {
	queueFull := droppedLogsCounter.WithLabelValues(dropReasonProducerQueueFull)
	produceFailed := droppedLogsCounter.WithLabelValues(dropReasonProduceFailed)
	queueFullBefore := testutil.ToFloat64(queueFull)
	produceFailedBefore := testutil.ToFloat64(produceFailed)

	producer := &fakeKafkaProducer{produceErrs: []error{
		kafka.NewError(kafka.ErrQueueFull, "queue full", false),
		errors.New("boom"),
	}}
	publisher := &KafkaLogPublisher{topic: "topic", producer: producer}

	err := publisher.Publish(testLogs(3))

	assert.NoError(t, err)
	assert.Len(t, producer.produced, 1, "the rest of the batch should still be sent")
	assert.Equal(t, queueFullBefore+1, testutil.ToFloat64(queueFull))
	assert.Equal(t, produceFailedBefore+1, testutil.ToFloat64(produceFailed))
}

func TestHandleDeliveryReportsCountsFailures(t *testing.T) {
	deliveryFailed := droppedLogsCounter.WithLabelValues(dropReasonDeliveryFailed)
	before := testutil.ToFloat64(deliveryFailed)

	events := make(chan kafka.Event, 3)
	events <- &kafka.Message{TopicPartition: kafka.TopicPartition{Error: errors.New("delivery failed")}}
	events <- &kafka.Message{}
	events <- kafka.NewError(kafka.ErrTransport, "broker down", false)
	close(events)

	done := make(chan struct{})
	go func() {
		handleDeliveryReports(events)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("handleDeliveryReports did not return after the channel was closed")
	}

	assert.Equal(t, before+1, testutil.ToFloat64(deliveryFailed))
}
