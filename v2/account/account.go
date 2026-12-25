// Package account provides account creation and management for Aptos.
//
// This package provides utilities for creating and managing Aptos accounts,
// which are the primary way to interact with the Aptos blockchain.
//
// # Creating Accounts
//
// The simplest way to create an account is to generate a new random key:
//
//	// Generate a new Ed25519 account (legacy scheme, most compatible)
//	account, err := account.NewEd25519()
//	if err != nil {
//	    log.Fatal(err)
//	}
//
//	// Generate a Secp256k1 account (for Ethereum compatibility)
//	account, err := account.NewSecp256k1()
//
//	// Generate an SLH-DSA-SHA2-128s account (post-quantum, AIP-137)
//	account, err := account.NewSlhDsaSha2128s()
//
// # Importing Accounts
//
// You can import accounts from existing private keys:
//
//	// From hex-encoded private key
//	account, err := account.FromPrivateKeyHex("0x...")
//
//	// From AIP-80 formatted string
//	account, err := account.FromAIP80("ed25519-priv-...")
//
//	// From BIP-39 mnemonic (Petra-style derivation path)
//	account, err := account.FromMnemonic("word1 word2 ... word12")
//
//	// From mnemonic with a custom derivation path
//	account, err := account.FromDerivationPath(mnemonic, "m/44'/637'/1'/0'/0'")
//
// # Using Accounts
//
// Accounts implement TransactionSigner and can be used directly with the client:
//
//	client, _ := aptos.NewClient(aptos.Testnet)
//	account, _ := account.NewEd25519()
//
//	// Fund the account (testnet only)
//	client.Fund(ctx, account.Address(), 100_000_000)
//
//	// Build and submit a transaction
//	payload := &aptos.EntryFunctionPayload{...}
//	result, err := client.SignAndSubmitTransaction(ctx, account, payload)
package account

import (
	"errors"
	"fmt"
	"io"

	"github.com/aptos-labs/aptos-go-sdk/v2/internal/crypto"
	"github.com/aptos-labs/aptos-go-sdk/v2/internal/crypto/hd"
	"github.com/aptos-labs/aptos-go-sdk/v2/internal/types"
)

// AccountAddress is re-exported for convenience.
type AccountAddress = types.AccountAddress

// DefaultDerivationPath is the standard Petra-style Aptos Ed25519 BIP-44 path.
const DefaultDerivationPath = hd.DefaultDerivationPath

// ValidateMnemonic reports whether the mnemonic is a valid BIP-39 phrase.
func ValidateMnemonic(mnemonic string) bool {
	return hd.ValidateMnemonic(mnemonic)
}

// DerivationConfig configures mnemonic-based account derivation.
type DerivationConfig struct {
	// Passphrase is the optional BIP-39 passphrase (sometimes called the 25th word).
	Passphrase string
	// SingleKey uses the SingleKey authentication scheme instead of legacy Ed25519.
	SingleKey bool
}

// Account represents an on-chain account with signing capability.
// It combines an AccountAddress with a Signer to allow both
// address-based lookups and transaction signing.
//
// Implements:
//   - [aptos.TransactionSigner]
//   - [aptos.Signer] (via embedded Signer)
type Account struct {
	address types.AccountAddress
	signer  crypto.Signer
}

// Address returns the account's on-chain address.
func (a *Account) Address() types.AccountAddress {
	return a.address
}

// Sign signs a message and returns an AccountAuthenticator.
func (a *Account) Sign(msg []byte) (*crypto.AccountAuthenticator, error) {
	return a.signer.Sign(msg)
}

// SignMessage signs a message and returns the raw signature.
func (a *Account) SignMessage(msg []byte) (crypto.Signature, error) {
	return a.signer.SignMessage(msg)
}

// SimulationAuthenticator returns an authenticator for simulation.
func (a *Account) SimulationAuthenticator() *crypto.AccountAuthenticator {
	return a.signer.SimulationAuthenticator()
}

// AuthKey returns the authentication key for this account.
func (a *Account) AuthKey() *crypto.AuthenticationKey {
	return a.signer.AuthKey()
}

// PubKey returns the public key for this account.
func (a *Account) PubKey() crypto.PublicKey {
	return a.signer.PubKey()
}

// Signer returns the underlying signer.
func (a *Account) Signer() crypto.Signer {
	return a.signer
}

// NewEd25519 creates a new account with a randomly generated Ed25519 key.
// This uses the legacy Ed25519Scheme and is the most widely compatible.
//
// An optional io.Reader can be provided for deterministic key generation
// (useful for testing). The reader must provide exactly 32 bytes.
func NewEd25519(rand ...io.Reader) (*Account, error) {
	key, err := crypto.GenerateEd25519PrivateKey(rand...)
	if err != nil {
		return nil, fmt.Errorf("failed to generate Ed25519 key: %w", err)
	}
	return FromSigner(key)
}

// NewSecp256k1 creates a new account with a randomly generated Secp256k1 key.
// This uses the SingleKeyScheme and is compatible with Ethereum keys.
func NewSecp256k1() (*Account, error) {
	key, err := crypto.GenerateSecp256k1Key()
	if err != nil {
		return nil, fmt.Errorf("failed to generate Secp256k1 key: %w", err)
	}
	signer := crypto.NewSingleSigner(key)
	return FromSigner(signer)
}

// NewEd25519SingleKey creates a new account with an Ed25519 key using
// the SingleKeyScheme instead of the legacy Ed25519Scheme.
// This is useful for unified key handling.
//
// An optional io.Reader can be provided for deterministic key generation.
func NewEd25519SingleKey(rand ...io.Reader) (*Account, error) {
	key, err := crypto.GenerateEd25519PrivateKey(rand...)
	if err != nil {
		return nil, fmt.Errorf("failed to generate Ed25519 key: %w", err)
	}
	signer := crypto.NewSingleSigner(key)
	return FromSigner(signer)
}

// NewSlhDsaSha2128s creates a new account with a randomly generated
// SLH-DSA-SHA2-128s (post-quantum, AIP-137) key using the SingleKeyScheme.
//
// An optional io.Reader can be provided for deterministic key generation.
//
// SLH-DSA-SHA2-128s signing is slow (roughly hundreds of milliseconds to seconds
// per signature) and is only accepted on networks with on-chain feature flag 107
// (SLH_DSA_SHA2_128S_SIGNATURE) enabled.
func NewSlhDsaSha2128s(rand ...io.Reader) (*Account, error) {
	key, err := crypto.GenerateSlhDsaPrivateKey(rand...)
	if err != nil {
		return nil, fmt.Errorf("failed to generate SLH-DSA-SHA2-128s key: %w", err)
	}
	signer := crypto.NewSingleSigner(key)
	return FromSigner(signer)
}

// NewMlDsa44 creates a new account with a randomly generated ML-DSA-44
// (post-quantum, FIPS 204) key using the SingleKeyScheme.
//
// An optional io.Reader can be provided for deterministic key generation.
func NewMlDsa44(rand ...io.Reader) (*Account, error) {
	key, err := crypto.GenerateMlDsa44PrivateKey(rand...)
	if err != nil {
		return nil, fmt.Errorf("failed to generate ML-DSA-44 key: %w", err)
	}
	signer := crypto.NewSingleSigner(key)
	return FromSigner(signer)
}

// FromSigner creates an account from any Signer implementation.
// The account address is derived from the signer's authentication key.
//
// Returns an error if the signer is nil or, for the SDK's own signers
// (SingleSigner, Ed25519PrivateKey, MultiKeySigner), if its public key is nil or uninitialized
// (for example, a zero-value private key), instead of deriving an address that
// no private key controls.
//
// Trust model: for the SDK's own signers (SingleSigner, Ed25519PrivateKey,
// MultiKeySigner) the authentication key is re-derived from the public key and
// nil / uninitialized keys are rejected. Any other (custom) Signer implementation is trusted to
// return its own correct authentication key: only a nil AuthKey() is rejected,
// and the value is not checked against PubKey(). This keeps HSM / remote
// signers and test stubs that only implement AuthKey() working.
func FromSigner(signer crypto.Signer) (*Account, error) {
	if signer == nil {
		return nil, errors.New("signer is nil")
	}
	authKey, err := deriveSignerAuthKey(signer)
	if err != nil {
		return nil, err
	}
	var address types.AccountAddress
	copy(address[:], authKey[:])
	return &Account{
		address: address,
		signer:  signer,
	}, nil
}

// deriveSignerAuthKey returns the signer's authentication key. For the SDK's own
// signers it rejects nil / uninitialized keys instead of deriving a bogus address
// that no private key controls. Custom Signer implementations are trusted to
// return their own authentication key.
func deriveSignerAuthKey(signer crypto.Signer) (*crypto.AuthenticationKey, error) {
	switch signer.(type) {
	case *crypto.SingleSigner, *crypto.Ed25519PrivateKey, *crypto.MultiKeySigner:
		if _, err := crypto.DeriveAuthenticationKey(signer.PubKey()); err != nil {
			return nil, fmt.Errorf("invalid signer: %w", err)
		}
		authKey := signer.AuthKey()
		if authKey == nil || *authKey == (crypto.AuthenticationKey{}) {
			return nil, errors.New("invalid signer: authentication key is empty")
		}
		return authKey, nil
	default:
		authKey := signer.AuthKey()
		if authKey == nil {
			return nil, errors.New("invalid signer: authentication key is nil")
		}
		return authKey, nil
	}
}

// FromSignerWithAddress creates an account from a Signer with a specific address.
// Use this when the account address differs from the derived auth key
// (e.g., after auth key rotation).
func FromSignerWithAddress(signer crypto.Signer, address types.AccountAddress) *Account {
	return &Account{
		address: address,
		signer:  signer,
	}
}

// FromEd25519PrivateKey creates an account from Ed25519 private key bytes.
// The bytes should be 32 bytes (seed) or 64 bytes (full key).
func FromEd25519PrivateKey(privateKeyBytes []byte) (*Account, error) {
	key := &crypto.Ed25519PrivateKey{}
	if err := key.FromBytes(privateKeyBytes); err != nil {
		return nil, fmt.Errorf("invalid Ed25519 private key: %w", err)
	}
	return FromSigner(key)
}

// FromSecp256k1PrivateKey creates an account from Secp256k1 private key bytes.
// The bytes should be 32 bytes.
func FromSecp256k1PrivateKey(privateKeyBytes []byte) (*Account, error) {
	key := &crypto.Secp256k1PrivateKey{}
	if err := key.FromBytes(privateKeyBytes); err != nil {
		return nil, fmt.Errorf("invalid Secp256k1 private key: %w", err)
	}
	signer := crypto.NewSingleSigner(key)
	return FromSigner(signer)
}

// FromSlhDsaSha2128sPrivateKey creates an account from SLH-DSA-SHA2-128s private key bytes.
// The bytes should be 48 bytes (the three FIPS 205 seeds) or 64 bytes (full FIPS 205 secret key).
func FromSlhDsaSha2128sPrivateKey(privateKeyBytes []byte) (*Account, error) {
	key := &crypto.SlhDsaPrivateKey{}
	if err := key.FromBytes(privateKeyBytes); err != nil {
		return nil, fmt.Errorf("invalid SLH-DSA-SHA2-128s private key: %w", err)
	}
	signer := crypto.NewSingleSigner(key)
	return FromSigner(signer)
}

// FromMlDsa44PrivateKey creates an account from ML-DSA-44 private key bytes.
// The bytes must be the 32-byte FIPS 204 key generation seed ξ.
func FromMlDsa44PrivateKey(privateKeyBytes []byte) (*Account, error) {
	key := &crypto.MlDsa44PrivateKey{}
	if err := key.FromBytes(privateKeyBytes); err != nil {
		return nil, fmt.Errorf("invalid ML-DSA-44 private key: %w", err)
	}
	signer := crypto.NewSingleSigner(key)
	return FromSigner(signer)
}

// FromPrivateKeyHex creates an account from a hex-encoded private key.
// The key type is automatically detected based on length or AIP-80 prefix.
func FromPrivateKeyHex(hexKey string) (*Account, error) {
	// Try Ed25519 first (32 bytes seed)
	ed25519Key := &crypto.Ed25519PrivateKey{}
	if err := ed25519Key.FromHex(hexKey); err == nil {
		return FromSigner(ed25519Key)
	}

	// Try Secp256k1 (32 bytes)
	secp256k1Key := &crypto.Secp256k1PrivateKey{}
	if err := secp256k1Key.FromHex(hexKey); err == nil {
		signer := crypto.NewSingleSigner(secp256k1Key)
		return FromSigner(signer)
	}

	// Try SLH-DSA-SHA2-128s (48-byte seed triple or 64-byte full secret key)
	slhDsaKey := &crypto.SlhDsaPrivateKey{}
	if err := slhDsaKey.FromHex(hexKey); err == nil {
		signer := crypto.NewSingleSigner(slhDsaKey)
		return FromSigner(signer)
	}

	// Try ML-DSA-44 (AIP-80 "ml-dsa-44-priv-..." 32-byte seed)
	mlDsa44Key := &crypto.MlDsa44PrivateKey{}
	if err := mlDsa44Key.FromHex(hexKey); err == nil {
		signer := crypto.NewSingleSigner(mlDsa44Key)
		return FromSigner(signer)
	}

	return nil, errors.New("failed to parse private key: unsupported format")
}

// FromMnemonic creates a legacy Ed25519 account from a BIP-39 mnemonic using
// the default Aptos derivation path (m/44'/637'/0'/0'/0').
func FromMnemonic(mnemonic string, cfg ...*DerivationConfig) (*Account, error) {
	return FromDerivationPath(mnemonic, DefaultDerivationPath, cfg...)
}

// FromDerivationPath creates an account from a BIP-39 mnemonic and Aptos BIP-44 path.
// Paths must use hardened segments, e.g. m/44'/637'/0'/0'/0'.
func FromDerivationPath(mnemonic, path string, cfg ...*DerivationConfig) (*Account, error) {
	if len(cfg) > 1 {
		return nil, errors.New("only one DerivationConfig may be provided")
	}

	var config DerivationConfig
	if len(cfg) > 0 && cfg[0] != nil {
		config = *cfg[0]
	}

	key, err := crypto.Ed25519PrivateKeyFromDerivationPath(mnemonic, path, config.Passphrase)
	if err != nil {
		return nil, fmt.Errorf("failed to derive account from mnemonic: %w", err)
	}

	if config.SingleKey {
		signer := crypto.NewSingleSigner(key)
		return FromSigner(signer)
	}
	return FromSigner(key)
}

// FromSlhDsaSha2128sMnemonic creates an SLH-DSA-SHA2-128s (post-quantum, AIP-137)
// SingleKey account from a BIP-39 mnemonic using the default Aptos derivation path
// (m/44'/637'/0'/0'/0').
func FromSlhDsaSha2128sMnemonic(mnemonic string, cfg ...*DerivationConfig) (*Account, error) {
	return FromSlhDsaSha2128sDerivationPath(mnemonic, DefaultDerivationPath, cfg...)
}

// FromSlhDsaSha2128sDerivationPath creates an SLH-DSA-SHA2-128s (post-quantum, AIP-137)
// SingleKey account from a BIP-39 mnemonic and a strict Aptos BIP-44 hardened path
// (m/44'/637'/a'/c'/i'). SLH-DSA-SHA2-128s accounts always use the SingleKey
// authentication scheme; only DerivationConfig.Passphrase applies.
func FromSlhDsaSha2128sDerivationPath(mnemonic, path string, cfg ...*DerivationConfig) (*Account, error) {
	if len(cfg) > 1 {
		return nil, errors.New("only one DerivationConfig may be provided")
	}

	var config DerivationConfig
	if len(cfg) > 0 && cfg[0] != nil {
		config = *cfg[0]
	}

	key, err := crypto.SlhDsaPrivateKeyFromDerivationPath(mnemonic, path, config.Passphrase)
	if err != nil {
		return nil, fmt.Errorf("failed to derive SLH-DSA-SHA2-128s account from mnemonic: %w", err)
	}
	return FromSigner(crypto.NewSingleSigner(key))
}

// FromMlDsa44Mnemonic creates an ML-DSA-44 (post-quantum, FIPS 204) SingleKey
// account from a BIP-39 mnemonic using the default Aptos derivation path
// (m/44'/637'/0'/0'/0').
func FromMlDsa44Mnemonic(mnemonic string, cfg ...*DerivationConfig) (*Account, error) {
	return FromMlDsa44DerivationPath(mnemonic, DefaultDerivationPath, cfg...)
}

// FromMlDsa44DerivationPath creates an ML-DSA-44 (post-quantum, FIPS 204)
// SingleKey account from a BIP-39 mnemonic and a strict Aptos BIP-44 hardened
// path (m/44'/637'/a'/c'/i'). ML-DSA-44 accounts always use the SingleKey
// authentication scheme; only DerivationConfig.Passphrase applies.
func FromMlDsa44DerivationPath(mnemonic, path string, cfg ...*DerivationConfig) (*Account, error) {
	if len(cfg) > 1 {
		return nil, errors.New("only one DerivationConfig may be provided")
	}

	var config DerivationConfig
	if len(cfg) > 0 && cfg[0] != nil {
		config = *cfg[0]
	}

	key, err := crypto.MlDsa44PrivateKeyFromDerivationPath(mnemonic, path, config.Passphrase)
	if err != nil {
		return nil, fmt.Errorf("failed to derive ML-DSA-44 account from mnemonic: %w", err)
	}
	return FromSigner(crypto.NewSingleSigner(key))
}

// FromAIP80 creates an account from an AIP-80 formatted private key string.
// AIP-80 format: "ed25519-priv-...", "secp256k1-priv-...", "slh-dsa-sha2-128s-priv-...", or "ml-dsa-44-priv-..."
func FromAIP80(aip80Key string) (*Account, error) {
	// Detect key type from prefix
	var keyType crypto.PrivateKeyVariant
	switch {
	case len(aip80Key) > 13 && aip80Key[:13] == "ed25519-priv-":
		keyType = crypto.PrivateKeyVariantEd25519
	case len(aip80Key) > 15 && aip80Key[:15] == "secp256k1-priv-":
		keyType = crypto.PrivateKeyVariantSecp256k1
	case len(aip80Key) > 23 && aip80Key[:23] == "slh-dsa-sha2-128s-priv-":
		keyType = crypto.PrivateKeyVariantSlhDsa
	case len(aip80Key) > 15 && aip80Key[:15] == "ml-dsa-44-priv-":
		keyType = crypto.PrivateKeyVariantMlDsa44
	default:
		return nil, errors.New("invalid AIP-80 key: unrecognized prefix")
	}

	keyBytes, err := crypto.ParsePrivateKey(aip80Key, keyType, true)
	defer clear(keyBytes)
	if err != nil {
		return nil, fmt.Errorf("invalid AIP-80 key: %w", err)
	}

	switch keyType {
	case crypto.PrivateKeyVariantEd25519:
		ed25519Key := &crypto.Ed25519PrivateKey{}
		if err := ed25519Key.FromBytes(keyBytes); err != nil {
			return nil, fmt.Errorf("invalid Ed25519 key bytes: %w", err)
		}
		return FromSigner(ed25519Key)

	case crypto.PrivateKeyVariantSecp256k1:
		secp256k1Key := &crypto.Secp256k1PrivateKey{}
		if err := secp256k1Key.FromBytes(keyBytes); err != nil {
			return nil, fmt.Errorf("invalid Secp256k1 key bytes: %w", err)
		}
		signer := crypto.NewSingleSigner(secp256k1Key)
		return FromSigner(signer)

	case crypto.PrivateKeyVariantSlhDsa:
		slhDsaKey := &crypto.SlhDsaPrivateKey{}
		if err := slhDsaKey.FromBytes(keyBytes); err != nil {
			return nil, fmt.Errorf("invalid SLH-DSA-SHA2-128s key bytes: %w", err)
		}
		signer := crypto.NewSingleSigner(slhDsaKey)
		return FromSigner(signer)

	case crypto.PrivateKeyVariantMlDsa44:
		mlDsa44Key := &crypto.MlDsa44PrivateKey{}
		if err := mlDsa44Key.FromBytes(keyBytes); err != nil {
			return nil, fmt.Errorf("invalid ML-DSA-44 key bytes: %w", err)
		}
		signer := crypto.NewSingleSigner(mlDsa44Key)
		return FromSigner(signer)

	default:
		return nil, fmt.Errorf("unsupported key type: %s", keyType)
	}
}

// aip80Exporter is implemented by private key types that can serialize
// themselves to an AIP-80 formatted string (e.g. Ed25519PrivateKey,
// Secp256k1PrivateKey).
type aip80Exporter interface {
	ToAIP80() (string, error)
}

// ToAIP80 returns the account's private key as an AIP-80 formatted string.
// Returns an error if the underlying key type doesn't support AIP-80 format
// (for example, keyless or multi-key signers that have no single private key).
func (a *Account) ToAIP80() (string, error) {
	// Private keys used directly as the signer (e.g. legacy Ed25519).
	if exporter, ok := a.signer.(aip80Exporter); ok {
		return exporter.ToAIP80()
	}

	// Keys wrapped in a SingleSigner (e.g. Secp256k1, or Ed25519 created via
	// NewEd25519SingleKey). Unwrap to reach the underlying private key.
	if single, ok := a.signer.(*crypto.SingleSigner); ok {
		if exporter, ok := single.Inner().(aip80Exporter); ok {
			return exporter.ToAIP80()
		}
	}

	return "", errors.New("signer does not support AIP-80 format export")
}

// String returns a human-readable representation of the account.
func (a *Account) String() string {
	return fmt.Sprintf("Account{address: %s}", a.address.String())
}
