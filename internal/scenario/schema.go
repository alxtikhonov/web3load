// Package scenario parses and validates the Web3Load DSL (docs/dsl-reference.md)
// into a typed Scenario the rest of the engine executes against.
package scenario

import (
	"fmt"
	"time"

	"gopkg.in/yaml.v3"
)

// Duration wraps time.Duration so scenario YAML can write "2m", "500ms"
// instead of nanosecond integers.
type Duration time.Duration

func (d *Duration) UnmarshalYAML(value *yaml.Node) error {
	var s string
	if err := value.Decode(&s); err != nil {
		return err
	}
	parsed, err := time.ParseDuration(s)
	if err != nil {
		return fmt.Errorf("invalid duration %q: %w", s, err)
	}
	*d = Duration(parsed)
	return nil
}

// MarshalYAML emits Duration as time.Duration's own string form (e.g.
// "2m0s"), which UnmarshalYAML above can always parse back — this is what
// makes a Scenario round-trip through YAML safely, which the distributed
// controller relies on to ship a scenario to a worker as text rather than
// requiring a shared filesystem.
func (d Duration) MarshalYAML() (interface{}, error) {
	return time.Duration(d).String(), nil
}

func (d Duration) AsTime() time.Duration { return time.Duration(d) }

type Scenario struct {
	Version string  `yaml:"version"`
	Target  Target  `yaml:"target"`
	Info    Info    `yaml:"scenario"`
	Load    Load    `yaml:"load"`
	Wallets Wallets `yaml:"wallets"`
	Vars    map[string]string `yaml:"variables"`
	Steps   []Step   `yaml:"steps"`
	Asserts []string `yaml:"assertions"`
	Safety  Safety   `yaml:"safety"`
}

type Info struct {
	Name string `yaml:"name"`
}

type Target struct {
	Chain       string `yaml:"chain,omitempty"`
	RPCURL      string `yaml:"rpc_url"`
	ChainID     int64  `yaml:"chain_id,omitempty"`
	GenesisHash string `yaml:"genesis_hash,omitempty"`
	Environment string `yaml:"environment"` // local | testnet | private | production
}

const (
	ChainEVM    = "evm"
	ChainSolana = "solana"
)

type Load struct {
	Type     string   `yaml:"type"` // constant | ramping | spike | stress | soak | arrival-rate
	VUs      int      `yaml:"vus"`
	Duration Duration `yaml:"duration"`
	Stages   []Stage  `yaml:"stages"`

	// spike: hold at Baseline, jump to Target for SpikeDuration, drop back to
	// Baseline for After. See docs/dsl-reference.md.
	Baseline      int      `yaml:"baseline"`
	Target        int      `yaml:"target"`
	Before        Duration `yaml:"before"`
	SpikeDuration Duration `yaml:"spike_duration"`
	After         Duration `yaml:"after"`

	// stress: staircase from Start up to Max in increments of Step, each
	// plateau held for StageDuration.
	Start         int      `yaml:"start"`
	Step          int      `yaml:"step"`
	StageDuration Duration `yaml:"stage_duration"`
	Max           int      `yaml:"max"`

	// arrival-rate: start Rate new iterations per TimeUnit (default 1s),
	// each run by a worker goroutine spawned on demand up to MaxVUs
	// concurrent. PreAllocatedVUs is accepted for schema compatibility with
	// other tools but isn't used to pre-warm a pool in v0.2 — see
	// docs/dsl-reference.md for why that's a deliberate, documented gap
	// rather than an oversight.
	Rate            int      `yaml:"rate"`
	TimeUnit        Duration `yaml:"time_unit"`
	PreAllocatedVUs int      `yaml:"pre_allocated_vus"`
	MaxVUs          int      `yaml:"max_vus"`
}

// ResolvedStages expands spike/stress into an explicit []Stage sequence so
// the load engine only ever has to execute two primitives: a fixed VU count
// (constant/soak) or a sequence of stages (ramping/spike/stress). It returns
// an error for load types that aren't stage-based.
func (l Load) ResolvedStages() ([]Stage, error) {
	switch l.Type {
	case "ramping":
		return l.Stages, nil
	case "spike":
		return []Stage{
			{Duration: l.Before, Target: l.Baseline},
			{Duration: l.SpikeDuration, Target: l.Target},
			{Duration: l.After, Target: l.Baseline},
		}, nil
	case "stress":
		var stages []Stage
		for target := l.Start; target < l.Max; target += l.Step {
			stages = append(stages, Stage{Duration: l.StageDuration, Target: target})
		}
		stages = append(stages, Stage{Duration: l.StageDuration, Target: l.Max})
		return stages, nil
	default:
		return nil, fmt.Errorf("load type %q is not stage-based", l.Type)
	}
}

// Shard returns the portion of l assigned to worker shardIndex out of
// shardCount total workers in distributed mode, dividing VU/rate targets
// as evenly as possible — any remainder goes to the earliest-indexed
// shards, so per-worker targets always sum back to the original. Stage-
// based types (ramping/spike/stress) are first resolved via
// ResolvedStages, then each stage's target is divided; the returned Load
// is always type "ramping" in that case, since the sharded stage list no
// longer matches the original spike/stress parameters.
func (l Load) Shard(shardIndex, shardCount int) (Load, error) {
	if shardCount <= 1 {
		return l, nil
	}
	divide := func(total int) int {
		base := total / shardCount
		if shardIndex < total%shardCount {
			base++
		}
		return base
	}

	switch l.Type {
	case "constant", "soak":
		out := l
		out.VUs = divide(l.VUs)
		return out, nil
	case "arrival-rate":
		out := l
		out.Rate = divide(l.Rate)
		out.MaxVUs = divide(l.MaxVUs)
		if out.PreAllocatedVUs > out.MaxVUs {
			out.PreAllocatedVUs = out.MaxVUs
		}
		return out, nil
	case "ramping", "spike", "stress":
		stages, err := l.ResolvedStages()
		if err != nil {
			return Load{}, err
		}
		sharded := make([]Stage, len(stages))
		for i, st := range stages {
			sharded[i] = Stage{Duration: st.Duration, Target: divide(st.Target)}
		}
		return Load{Type: "ramping", Stages: sharded}, nil
	default:
		return Load{}, fmt.Errorf("load type %q cannot be sharded across workers", l.Type)
	}
}

type Stage struct {
	Duration Duration `yaml:"duration"`
	Target   int      `yaml:"target"`
}

type Wallets struct {
	Count int       `yaml:"count"`
	Fund  *FundSpec `yaml:"fund"`
}

type FundSpec struct {
	Native string `yaml:"native"`
	From   string `yaml:"from"`
}

type Step struct {
	Action               string        `yaml:"action"`
	SaveAs               string        `yaml:"save_as"`
	Token                string        `yaml:"token"`
	Spender              string        `yaml:"spender"`
	To                   string        `yaml:"to"`
	Amount               string        `yaml:"amount"`
	Contract             string        `yaml:"contract"`
	ABIFile              string        `yaml:"abi_file"`
	Method               string        `yaml:"method"`
	Args                 []interface{} `yaml:"args"`
	WaitForConfirmation  bool          `yaml:"wait_for_confirmation"`
	Think                Duration      `yaml:"think"`
	Retry                *RetryPolicy  `yaml:"retry"`
}

// RetryPolicy re-runs a failed step up to MaxAttempts times with
// exponentially increasing delay starting at BaseDelay. The load engine
// only retries a failure that happened before a transaction was ever
// broadcast (nonce/fee/gas-estimation/signing errors, or the RPC rejecting
// the submission outright) — once a transaction is known to be in the
// mempool, retrying could double-send, so that class of failure is never
// retried regardless of this policy. See internal/load's executeWithRetry.
type RetryPolicy struct {
	MaxAttempts int      `yaml:"max_attempts"`
	BaseDelay   Duration `yaml:"base_delay"`
}

type Safety struct {
	MaxGasPriceGwei         float64 `yaml:"max_gas_price_gwei"`
	MaxSpendPerWalletNative string  `yaml:"max_spend_per_wallet_native"`
	AllowedChainIDs         []int64 `yaml:"allowed_chain_ids"`
}
