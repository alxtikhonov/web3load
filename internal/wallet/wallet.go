// Package wallet manages virtual-user identities: key generation, the
// on-disk keystore, per-address nonce sequencing under concurrency, and
// bootstrapping wallets with funds before a scenario can run.
package wallet

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"fmt"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
	solanasdk "github.com/gagliardetto/solana-go"
)

type Wallet struct {
	Address       common.Address `json:"address"`
	SolanaAddress string         `json:"solana_address,omitempty"`
	PrivateKey    string         `json:"private_key"`
}

// String redacts the private key so an accidental fmt.Println(wallet) or a
// %+v in a log line never leaks it. This covers %v, %s, and %+v — anything
// that respects fmt.Stringer — but not %#v, which callers must not use on
// wallet values.
func (w Wallet) String() string {
	return fmt.Sprintf("Wallet{%s}", w.PublicAddress())
}

func (w Wallet) PublicAddress() string {
	if w.SolanaAddress != "" {
		return w.SolanaAddress
	}
	return w.Address.Hex()
}

func (w Wallet) ECDSA() (*ecdsa.PrivateKey, error) {
	if w.SolanaAddress != "" {
		return nil, fmt.Errorf("wallet: %s is a Solana wallet", w.SolanaAddress)
	}
	if len(w.PrivateKey) < 2 {
		return nil, fmt.Errorf("wallet: empty private key for %s", w.Address.Hex())
	}
	hexKey := w.PrivateKey
	if hexKey[0:2] == "0x" {
		hexKey = hexKey[2:]
	}
	return crypto.HexToECDSA(hexKey)
}

// SolanaKey checks that the stored public address matches the signing key.
func (w Wallet) SolanaKey() (solanasdk.PrivateKey, error) {
	address, err := solanasdk.PublicKeyFromBase58(w.SolanaAddress)
	if err != nil {
		return nil, fmt.Errorf("wallet: invalid or missing Solana address")
	}
	key, err := solanasdk.PrivateKeyFromBase58(w.PrivateKey)
	if err != nil {
		return nil, fmt.Errorf("wallet: invalid Solana signing key for %s", address)
	}
	privateKey := ed25519.PrivateKey(key)
	if !ed25519.NewKeyFromSeed(privateKey.Seed()).Equal(privateKey) || !key.PublicKey().Equals(address) {
		return nil, fmt.Errorf("wallet: Solana signing key does not match %s", address)
	}
	return key, nil
}

func fromECDSA(key *ecdsa.PrivateKey) Wallet {
	return Wallet{
		Address:    crypto.PubkeyToAddress(key.PublicKey),
		PrivateKey: "0x" + fmt.Sprintf("%x", crypto.FromECDSA(key)),
	}
}
