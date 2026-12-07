# Scenario DSL reference (v0.1)

## Top-level structure

```yaml
version: "0.1"

target:
  rpc_url: "http://127.0.0.1:8545"   # required
  chain_id: 31337                    # required; run refuses to start if the RPC reports a different chain id
  environment: local                 # required: local | testnet | private | production

scenario:
  name: my_scenario                  # required

load:
  # see "Load models" below

wallets:
  count: 1000                        # required, > 0
  fund:                              # optional; documents funding intent for the
    native: "1000000000000000000"    # scenario. NOT YET consumed by the CLI in v0.1 —
    from: ${FUNDER_PRIVATE_KEY}       # `web3load wallets fund` takes --from/--native
                                      # flags directly. Wiring this block up so `run`
                                      # can fund automatically is a v0.2 item.

variables:
  usdc: "0xA0b8...eB48"               # arbitrary string variables, referenced as ${usdc}

steps:
  - action: ...

assertions:
  - transaction_success_rate > 99%

safety:
  max_gas_price_gwei: 100
  max_spend_per_wallet_native: "1000000000000000000"
  allowed_chain_ids: [31337, 11155111]
```

Unknown top-level or step fields are a parse error (strict YAML decoding) —
this is deliberate: it's also what stops an inline `private_key:` field from
being silently accepted anywhere in a scenario.

The default `target.chain` is `evm`. On Solana, set `target.chain: solana`
and provide `target.genesis_hash` instead of `target.chain_id`. Solana
supports `get_balance` and `transfer` with lamport amounts. See the
[Solana workload guide](solana.md).

## Load models

All six ship: `constant`, `ramping`, `spike`, `stress`, `soak`, and
`arrival-rate`. The first five are all parameterizations of one of two
primitives the load engine actually runs: a fixed VU count held for a
duration, or a sequence of `{duration, target}` stages (`spike` and
`stress` are expanded into stages by `scenario.Load.ResolvedStages` before
the engine ever sees them). `arrival-rate` is the one genuinely different
scheduler — see below.

```yaml
load:
  type: constant
  vus: 50
  duration: 2m
```

```yaml
load:
  type: ramping
  stages:
    - { duration: 2m, target: 10 }
    - { duration: 6m, target: 1000 }
    - { duration: 2m, target: 0 }
```

`spike`: hold at `baseline`, jump abruptly to `target`, hold, then drop back
to `baseline` — for observing behavior during and after a sudden burst
(examples/spike_test.yaml):

```yaml
load:
  type: spike
  baseline: 10
  target: 500
  before: 30s          # hold baseline before the spike
  spike_duration: 20s  # hold at target
  after: 30s           # hold baseline again, to observe recovery
```

`stress`: staircase from `start` up to `max` in `step` increments, each
plateau held for `stage_duration` — the standard way to find where success
rate or latency starts degrading (examples/stress_test.yaml):

```yaml
load:
  type: stress
  start: 20
  step: 50
  stage_duration: 1m
  max: 500
```

`soak`: mechanically identical to `constant` (fixed `vus` for `duration`);
the separate type exists so a long endurance run documents its own intent
(examples/soak_test.yaml). Pair it with `run --progress-interval` (below)
to see periodic snapshots instead of waiting hours for the final report.

```yaml
load:
  type: soak
  vus: 50
  duration: 4h
```

`arrival-rate`: start `rate` new iterations per `time_unit`, independent of
how long each one takes, using up to `max_vus` concurrent workers spawned
on demand (examples/arrival_rate_test.yaml). This is the right model when
what you're testing is "how many new sessions per second can this endpoint
absorb", which `constant`/`ramping` can't express directly — a slow
downstream RPC call there just means fewer completed iterations per VU,
silently reducing your actual arrival rate instead of holding it steady.

```yaml
load:
  type: arrival-rate
  rate: 50
  time_unit: 1s     # default 1s if omitted
  max_vus: 300      # hard concurrency cap
  duration: 2m
```

If iterations are taking longer than the arrival interval and `max_vus` is
already saturated, that tick is **dropped**, not queued — a generator that
silently fell behind and caught up later would misrepresent the rate it
actually achieved, which defeats the point of this load model. Dropped
iterations are logged (`load: arrival-rate dropped an iteration`); size
`max_vus` generously if you don't want to see them. `pre_allocated_vus` is
accepted in the schema for compatibility with the concept as it appears in
other tools, but v0.2 doesn't pre-warm a worker pool with it — Go's
goroutine spawn cost is low enough that this matters far less here than in
runtimes where it originated; documented as a real gap, not silently
ignored.

Each virtual user is assigned a wallet round-robin from the keystore and
repeats `steps` in a loop for as long as it's kept alive (`arrival-rate`
iterations run once, not in a loop). `wallets.count` should generally be >=
the peak concurrent VU target (or `max_vus`, for arrival-rate) so no two
concurrently active VUs ever share a wallet's in-flight nonce.

## Variable substitution

`${name}` is replaced by, in order:

- `wallet.address` — the acting VU's own address
- a key from `variables:`
- a name previously written via a step's `save_as:`

An unresolved `${...}` is left verbatim (so a typo fails loudly downstream
rather than silently sending to the zero address).

Relative-time expressions like `${now + 300}` (useful for swap deadlines)
are **not** supported directly — use a literal future unix timestamp, or
compute one via the `examples/plugins/deadline` example plugin
(`action: plugin:deadline`, see [docs/plugins.md](plugins.md)), which
exists specifically to fill this gap through the extension mechanism
instead of a core change.

## Steps

Every step is either an `action` or a `think` pause:

```yaml
- think: 500ms
```

### `get_balance`

```yaml
- action: get_balance
  save_as: balance_before   # optional; makes the value available as ${balance_before}
```

### `transfer` (native currency)

```yaml
- action: transfer
  to: ${recipient}
  amount: "1000000000000000"   # wei, as a decimal string (avoid float precision loss)
  wait_for_confirmation: true  # default false: fire-and-forget, only submission is measured
```

### `erc20_transfer`

```yaml
- action: erc20_transfer
  token: ${usdc}
  to: ${recipient}
  amount: "1000000"
  wait_for_confirmation: true
```

### `approve`

```yaml
- action: approve
  token: ${usdc}
  spender: ${router}
  amount: "1000000000"
  wait_for_confirmation: true
```

### `contract_call` — the generic escape hatch

Any ABI method on any contract, without a core code change:

```yaml
- action: contract_call
  contract: ${router}
  abi_file: examples/abis/UniswapV2Router.json
  method: swapExactTokensForTokens
  args: [100000000, 0, ["${usdc}", "${weth}"], "${wallet.address}", 1893456000]
  wait_for_confirmation: true
```

Argument coercion follows the ABI's declared types: `uint*/int*` accept a
YAML number or a quoted decimal string (prefer quoted strings for anything
that might exceed 2^63), `address` expects a hex string, `bool` a YAML
boolean, `bytes`/`bytesN` a `0x`-prefixed hex string, and arrays/slices a
YAML list of the element type. Tuples/structs are not supported in v0.1.

## `retry`

Any step can be retried on failure:

```yaml
- action: get_balance
  retry:
    max_attempts: 3
    base_delay: 200ms   # doubles each attempt: 200ms, 400ms, ...
```

Retries only happen for a failure that occurred **before anything was
broadcast** — a nonce/fee/gas-estimation/signing error, or the RPC
rejecting the submission outright. Once a transaction is confirmed to have
been accepted (it has a `tx_hash`), the step is never retried even if
`wait_for_confirmation` later times out waiting for a receipt: resubmitting
at that point could double-send. This isn't configurable — it's a
correctness rule, not a policy default. Omitting `retry` (the common case)
means exactly one attempt, identical to earlier versions of the DSL.

## `wait_for_confirmation`

- `false` (default): the step is measured as submission latency only
  (`rpc_p*` assertions). Fast, but you learn nothing about whether the
  transaction actually landed.
- `true`: the engine also polls for the receipt, giving you confirmation
  latency (`confirmation_p*`), gas used, and revert detection — at the cost
  of holding the VU's goroutine open until it's mined or times out (60s
  default).

## Assertions

```yaml
assertions:
  - transaction_success_rate > 99%
  - rpc_p95 < 500ms
  - confirmation_p95 < 30s
  - gas_used_p95 < 250000
  - reverted_transactions < 10
  - nonce_errors == 0
  - rpc_errors < 5
```

Grammar: `<metric> <op> <value><unit?>`, `op` in `> < >= <= ==`, `unit` in
`% ms s` (omit for gas/counts). `web3load run` exits non-zero if any
assertion fails, after printing PASS/FAIL for each.

## Safety block

See [docs/security.md](docs/security.md).
