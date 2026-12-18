package crypto

import (
	"fmt"

	"github.com/aptos-labs/aptos-go-sdk/v2/internal/crypto/hd"
)

// DefaultDerivationPath is the standard Petra-style Aptos Ed25519 BIP-44 path.
const DefaultDerivationPath = hd.DefaultDerivationPath

// ValidateMnemonic reports whether the mnemonic is a valid BIP-39 phrase.
func ValidateMnemonic(mnemonic string) bool {
	return hd.ValidateMnemonic(mnemonic)
}

// SlhDsaPrivateKeyFromDerivationPath derives an SLH-DSA-SHA2-128s private key
// from a BIP-39 mnemonic and a strict Aptos BIP-44 hardened derivation path
// (m/44'/637'/a'/c'/i'), matching the TypeScript SDK: SLIP-0010 with the custom
// "SLH-DSA-SHA2-128s seed" HMAC key, then threeSeeds = derivedKey || derivedChainCode[0:16].
// Only fully hardened paths are supported, as SLH-DSA has no key homomorphism.
func SlhDsaPrivateKeyFromDerivationPath(mnemonic, path, passphrase string) (*SlhDsaPrivateKey, error) {
	seed, err := hd.MnemonicToSeed(mnemonic, passphrase)
	if err != nil {
		return nil, err
	}
	defer clear(seed)

	privateKeyBytes, err := hd.DeriveSlhDsaSha2128sPrivateKey(path, seed)
	if err != nil {
		return nil, err
	}
	defer clear(privateKeyBytes)

	key := &SlhDsaPrivateKey{}
	if err := key.FromBytes(privateKeyBytes); err != nil {
		return nil, fmt.Errorf("failed to load derived SLH-DSA-SHA2-128s key: %w", err)
	}
	return key, nil
}

// MlDsa44PrivateKeyFromDerivationPath derives an ML-DSA-44 private key from a
// BIP-39 mnemonic and a strict Aptos BIP-44 hardened derivation path
// (m/44'/637'/a'/c'/i'): SLIP-0010 with the custom "ML-DSA-44 seed" HMAC key,
// outputting ξ = k_d (32 bytes). Only fully hardened paths are supported, as
// ML-DSA has no key homomorphism.
func MlDsa44PrivateKeyFromDerivationPath(mnemonic, path, passphrase string) (*MlDsa44PrivateKey, error) {
	seed, err := hd.MnemonicToSeed(mnemonic, passphrase)
	if err != nil {
		return nil, err
	}
	defer clear(seed)

	privateKeyBytes, err := hd.DeriveMlDsa44PrivateKey(path, seed)
	if err != nil {
		return nil, err
	}
	defer clear(privateKeyBytes)

	key := &MlDsa44PrivateKey{}
	if err := key.FromBytes(privateKeyBytes); err != nil {
		return nil, fmt.Errorf("failed to load derived ML-DSA-44 key: %w", err)
	}
	return key, nil
}

// Ed25519PrivateKeyFromDerivationPath derives a legacy Ed25519 private key from a
// BIP-39 mnemonic and Aptos BIP-44 hardened path (e.g. m/44'/637'/0'/0'/0').
func Ed25519PrivateKeyFromDerivationPath(mnemonic, path, passphrase string) (*Ed25519PrivateKey, error) {
	seed, err := hd.MnemonicToSeed(mnemonic, passphrase)
	if err != nil {
		return nil, err
	}

	privateKeyBytes, err := hd.DeriveEd25519PrivateKey(path, seed)
	if err != nil {
		return nil, err
	}

	key := &Ed25519PrivateKey{}
	if err := key.FromBytes(privateKeyBytes); err != nil {
		return nil, fmt.Errorf("failed to load derived Ed25519 key: %w", err)
	}
	return key, nil
}
