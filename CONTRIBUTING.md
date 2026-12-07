# Contributing to Web3Load

## Setup

```bash
go mod tidy
make build
make test
```

## Adding a new action

Actions are the extension point for smart-contract operations (mint, bridge,
stake, ...). You do **not** need to touch the core engine:

1. Implement the `action.Action` interface (`internal/action/action.go`).
2. Register it in `init()`, e.g. `action.Register("my_action", func() action.Action { return &myAction{} })`.
3. Add it to the allow-list in `scenario.builtinActions` (`internal/scenario/validate.go`)
   so scenarios referencing it pass validation.
4. Add an example scenario under `examples/`.

If your operation doesn't need a bespoke Go type at all, prefer documenting
it as a `contract_call` example instead — that's the generic path and keeps
the action registry small. If it needs custom logic but not a Go build of
Web3Load itself (a separate team's protocol quirk, something better
maintained outside this repo, something not written in Go at all), write
it as a **plugin** instead — see [docs/plugins.md](docs/plugins.md); no
core change, no PR to this repo required at all.

## Adding a new chain

Keep protocol-specific RPC and transaction handling in
`internal/chain/<name>`. Register the target and its supported actions at
the scenario and action boundaries. See [Chain adapters](docs/adapters.md).

## Pull requests

- Keep PRs scoped to one component where possible (easier to review against
  the architecture doc).
- Add a test for new logic in `internal/*`; CLI wiring in `cmd/web3load` can
  be covered by an example scenario + manual run against Anvil.
- `go vet ./...` and `go test ./... -race` must pass.
