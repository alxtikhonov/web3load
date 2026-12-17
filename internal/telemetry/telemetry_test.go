package telemetry

import (
	"context"
	"errors"
	"testing"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

// TestStartStepAndRecordOutcomeWithoutSetup is the zero-config path: no
// tracer provider is installed, so both helpers must simply do nothing.
func TestStartStepAndRecordOutcomeWithoutSetup(t *testing.T) {
	_, span := StartStep(context.Background(), "transfer", "0xabc")
	if span == nil {
		t.Fatal("StartStep returned a nil span")
	}
	RecordOutcome(span, "0xhash", 21000, nil)

	_, span = StartStep(context.Background(), "wait", "")
	if span == nil {
		t.Fatal("StartStep returned a nil span")
	}
	RecordOutcome(span, "", 0, errors.New("boom"))
}

func attrs(span sdktrace.ReadOnlySpan) map[attribute.Key]attribute.Value {
	out := make(map[attribute.Key]attribute.Value, len(span.Attributes()))
	for _, a := range span.Attributes() {
		out[a.Key] = a.Value
	}
	return out
}

func TestStartStepAndRecordOutcomeAttributes(t *testing.T) {
	recorder := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	prev := otel.GetTracerProvider()
	otel.SetTracerProvider(tp)
	defer otel.SetTracerProvider(prev)

	t.Run("tx hash and gas are recorded", func(t *testing.T) {
		_, span := StartStep(context.Background(), "transfer", "0xabc123")
		RecordOutcome(span, "0xdeadbeef", 21000, nil)

		ended := recorder.Ended()
		if len(ended) != 1 {
			t.Fatalf("ended spans = %d, want 1", len(ended))
		}
		s := ended[0]
		if got := s.Name(); got != "web3load.action.transfer" {
			t.Errorf("span name = %q, want web3load.action.transfer", got)
		}
		a := attrs(s)
		if v := a["web3load.action"]; v.AsString() != "transfer" {
			t.Errorf("web3load.action = %q, want transfer", v.AsString())
		}
		if v := a["web3load.wallet"]; v.AsString() != "0xabc123" {
			t.Errorf("web3load.wallet = %q, want 0xabc123", v.AsString())
		}
		if v := a["web3load.tx_hash"]; v.AsString() != "0xdeadbeef" {
			t.Errorf("web3load.tx_hash = %q, want 0xdeadbeef", v.AsString())
		}
		if v := a["web3load.gas_used"]; v.AsInt64() != 21000 {
			t.Errorf("web3load.gas_used = %d, want 21000", v.AsInt64())
		}
		if len(s.Events()) != 0 {
			t.Errorf("events = %d, want none for a successful step", len(s.Events()))
		}
	})

	t.Run("empty tx hash and zero gas are omitted", func(t *testing.T) {
		before := len(recorder.Ended())
		_, span := StartStep(context.Background(), "wait", "")
		RecordOutcome(span, "", 0, nil)

		ended := recorder.Ended()
		if len(ended) != before+1 {
			t.Fatalf("ended spans = %d, want %d", len(ended), before+1)
		}
		a := attrs(ended[len(ended)-1])
		if _, ok := a["web3load.tx_hash"]; ok {
			t.Error("web3load.tx_hash must be omitted when empty")
		}
		if _, ok := a["web3load.gas_used"]; ok {
			t.Error("web3load.gas_used must be omitted when zero")
		}
	})

	t.Run("error is recorded on the span", func(t *testing.T) {
		before := len(recorder.Ended())
		_, span := StartStep(context.Background(), "transfer", "0xabc")
		RecordOutcome(span, "", 0, errors.New("rpc timeout"))

		ended := recorder.Ended()
		if len(ended) != before+1 {
			t.Fatalf("ended spans = %d, want %d", len(ended), before+1)
		}
		s := ended[len(ended)-1]
		if len(s.Events()) != 1 {
			t.Fatalf("events = %d, want 1 error event", len(s.Events()))
		}
		if got := s.Events()[0].Name; got != "exception" {
			t.Errorf("event name = %q, want exception", got)
		}
	})
}
