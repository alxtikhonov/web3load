package wallet

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestSolanaWalletsRoundTrip(t *testing.T) {
	keystore, err := GenerateSolana(2)
	if err != nil {
		t.Fatal(err)
	}
	first, second := keystore.Wallets[0], keystore.Wallets[1]
	if first.PublicAddress() == second.PublicAddress() {
		t.Fatal("expected distinct public addresses")
	}
	keystorePath := filepath.Join(t.TempDir(), "solana-wallets.json")
	if err := keystore.SaveEncrypted(keystorePath, "test-password"); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadAny(keystorePath, "test-password")
	if err != nil {
		t.Fatal(err)
	}
	w := loaded.Wallets[0]
	key, err := w.SolanaKey()
	if err != nil {
		t.Fatal(err)
	}
	if got := key.PublicKey().String(); got != first.PublicAddress() {
		t.Fatalf("public address = %s, want %s", got, first.PublicAddress())
	}
	if strings.Contains(w.String(), first.PrivateKey) {
		t.Fatal("wallet String must redact the signing key")
	}
	if _, err := w.ECDSA(); err == nil {
		t.Fatal("accepted Solana wallet as EVM")
	}
	w.SolanaAddress = second.SolanaAddress
	if _, err := w.SolanaKey(); err == nil {
		t.Fatal("accepted mismatched address and private key")
	}
}
