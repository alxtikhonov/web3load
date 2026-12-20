package load

import (
	"context"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/common"

	"github.com/web3load/web3load/internal/action"
	"github.com/web3load/web3load/internal/metrics"
	"github.com/web3load/web3load/internal/scenario"
	"github.com/web3load/web3load/internal/wallet"
)

type blockUntilCancelledAction struct{}

func (blockUntilCancelledAction) Execute(ctx context.Context, _ action.Deps, _ scenario.Step, _ *action.VUState) (action.Result, error) {
	<-ctx.Done()
	return action.Result{}, ctx.Err()
}

func init() {
	action.Register("test_block_until_cancelled", func() action.Action { return blockUntilCancelledAction{} })
}

func TestRunIteration_StepCancelledByRunDeadlineIsNotRecorded(t *testing.T) {
	s := &scenario.Scenario{
		Info:  scenario.Info{Name: "cancellation_tail"},
		Steps: []scenario.Step{{Action: "test_noop"}, {Action: "test_block_until_cancelled"}},
	}
	m := metrics.New()
	w := wallet.Wallet{Address: common.HexToAddress("0x5")}
	e := New(s, []wallet.Wallet{w}, action.Deps{}, m)

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	e.runIteration(ctx, w)

	snap := m.Snapshot("cancellation_tail")
	if snap.TotalTransactions != 1 {
		t.Fatalf("cancelled step should not be counted; got %d transactions", snap.TotalTransactions)
	}
	if snap.SuccessRate != 100 {
		t.Fatalf("success rate = %v, want 100 (the completed step was successful)", snap.SuccessRate)
	}
	if snap.RPCErrors != 0 {
		t.Fatalf("RPC errors = %d, want 0 (the cancellation is not an RPC failure)", snap.RPCErrors)
	}
}
