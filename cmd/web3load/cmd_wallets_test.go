package main

import "testing"

func TestParseNativeAmount(t *testing.T) {
	amount, err := parseNativeAmount("1000000000000000000")
	if err != nil {
		t.Fatalf("expected positive amount to parse, got %v", err)
	}
	if amount.String() != "1000000000000000000" {
		t.Fatalf("unexpected amount %s", amount.String())
	}

	for _, raw := range []string{"", "abc", "1.5", "0", "-1"} {
		if _, err := parseNativeAmount(raw); err == nil {
			t.Errorf("expected %q to be rejected", raw)
		}
	}
}
