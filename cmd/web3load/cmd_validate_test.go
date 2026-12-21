package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

const exampleScenario = "../../examples/mock_evm_transfer.yaml"

func TestValidateCommandJSON(t *testing.T) {
	cmd := newValidateCmd()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetArgs([]string{"--json", exampleScenario})

	if err := cmd.Execute(); err != nil {
		t.Fatalf("validate --json failed: %v", err)
	}

	var got validateSummary
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("output is not valid JSON: %v\n%s", err, out.String())
	}
	if !got.Valid {
		t.Fatal("expected valid=true")
	}
	if got.Name != "mock_evm_transfer" {
		t.Fatalf("unexpected name %q", got.Name)
	}
	if got.LoadType != "constant" {
		t.Fatalf("unexpected load_type %q", got.LoadType)
	}
	if got.Wallets != 16 || got.Steps != 1 {
		t.Fatalf("unexpected wallets/steps: %+v", got)
	}
}

func TestValidateCommandText(t *testing.T) {
	cmd := newValidateCmd()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetArgs([]string{exampleScenario})

	if err := cmd.Execute(); err != nil {
		t.Fatalf("validate failed: %v", err)
	}
	if !strings.Contains(out.String(), "OK:") || !strings.Contains(out.String(), "constant load") {
		t.Fatalf("unexpected text output: %s", out.String())
	}
}
