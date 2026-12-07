package wallet

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/ethereum/go-ethereum/crypto"
	solanasdk "github.com/gagliardetto/solana-go"
)

type Keystore struct {
	Wallets []Wallet `json:"wallets"`
}

// Generate creates count distinct wallets. Addresses are checked for
// collisions as a sanity assertion, not because secp256k1 key generation is
// expected to collide in practice.
func Generate(count int) (*Keystore, error) {
	return generate(count, func() (Wallet, error) {
		key, err := crypto.GenerateKey()
		if err != nil {
			return Wallet{}, err
		}
		return fromECDSA(key), nil
	})
}

func GenerateSolana(count int) (*Keystore, error) {
	return generate(count, func() (Wallet, error) {
		key, err := solanasdk.NewRandomPrivateKey()
		if err != nil {
			return Wallet{}, err
		}
		return Wallet{SolanaAddress: key.PublicKey().String(), PrivateKey: key.String()}, nil
	})
}

func generate(count int, newWallet func() (Wallet, error)) (*Keystore, error) {
	if count <= 0 {
		return nil, fmt.Errorf("wallet: count must be positive, got %d", count)
	}
	ks := &Keystore{Wallets: make([]Wallet, 0, count)}
	seen := make(map[string]struct{}, count)
	for i := 0; i < count; i++ {
		w, err := newWallet()
		if err != nil {
			return nil, fmt.Errorf("wallet: generate key %d: %w", i, err)
		}
		address := w.PublicAddress()
		if _, dup := seen[address]; dup {
			return nil, fmt.Errorf("wallet: duplicate address generated (should never happen): %s", address)
		}
		seen[address] = struct{}{}
		ks.Wallets = append(ks.Wallets, w)
	}
	return ks, nil
}

// Save writes the keystore as plaintext JSON with owner-only permissions.
// Prefer SaveEncrypted whenever the keystore might touch a real network —
// see docs/security.md.
func (ks *Keystore) Save(path string) error {
	data, err := json.MarshalIndent(ks, "", "  ")
	if err != nil {
		return fmt.Errorf("wallet: marshal keystore: %w", err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return fmt.Errorf("wallet: write keystore %s: %w", path, err)
	}
	return nil
}

func Load(path string) (*Keystore, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("wallet: read keystore %s: %w", path, err)
	}
	var ks Keystore
	if err := json.Unmarshal(data, &ks); err != nil {
		return nil, fmt.Errorf("wallet: parse keystore %s: %w", path, err)
	}
	return &ks, nil
}

func (ks *Keystore) String() string {
	return fmt.Sprintf("<keystore: %d wallets, private keys redacted>", len(ks.Wallets))
}
