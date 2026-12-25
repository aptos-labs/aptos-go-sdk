// crypto.go re-exports cryptographic types from internal/crypto for public use.
package aptos

import (
	"github.com/aptos-labs/aptos-go-sdk/v2/internal/crypto"
)

// TransactionSigner combines Signer with an account address for transaction building.
// Use this interface when you need both signing capability and an address.
//
// Most account types implement this interface. If you have just a Signer,
// you can create an Account to get an address.
type TransactionSigner interface {
	Signer

	// Address returns the account address for this signer.
	Address() AccountAddress
}

// Re-export crypto types for public API.
type (
	// Signer signs transactions and produces AccountAuthenticators.
	// This is the primary interface for transaction signing.
	//
	// Implementations:
	//   - [Ed25519PrivateKey]: Direct Ed25519 signing (legacy scheme)
	//   - [SingleSigner]: Wraps any MessageSigner for SingleKey scheme
	Signer = crypto.Signer

	// MessageSigner signs raw messages without producing an authenticator.
	// Used by underlying key types and wrapped by SingleSigner.
	MessageSigner = crypto.MessageSigner

	// PublicKey is a public key that can verify signatures and derive addresses.
	PublicKey = crypto.PublicKey

	// VerifyingKey can verify signatures but may not derive addresses directly.
	VerifyingKey = crypto.VerifyingKey

	// Signature is a cryptographic signature.
	Signature = crypto.Signature

	// CryptoMaterial provides common serialization methods for crypto objects.
	CryptoMaterial = crypto.CryptoMaterial

	// AuthenticationKey is a 32-byte key derived from a public key.
	// It identifies how an account is authenticated.
	AuthenticationKey = crypto.AuthenticationKey

	// AccountAuthenticator wraps different authenticator types for transactions.
	AccountAuthenticator = crypto.AccountAuthenticator

	// AccountAuthenticatorType identifies the type of authenticator.
	AccountAuthenticatorType = crypto.AccountAuthenticatorType
)

// Re-export Ed25519 types.
type (
	// Ed25519PrivateKey is an Ed25519 private key.
	// It implements Signer directly using the legacy Ed25519Scheme.
	Ed25519PrivateKey = crypto.Ed25519PrivateKey

	// Ed25519PublicKey is an Ed25519 public key for signature verification.
	Ed25519PublicKey = crypto.Ed25519PublicKey

	// Ed25519Signature is an Ed25519 signature.
	Ed25519Signature = crypto.Ed25519Signature

	// Ed25519Authenticator combines an Ed25519 public key and signature.
	Ed25519Authenticator = crypto.Ed25519Authenticator
)

// Re-export Secp256k1 types.
type (
	// Secp256k1PrivateKey is a Secp256k1 private key.
	// Must be wrapped with SingleSigner for transaction signing.
	Secp256k1PrivateKey = crypto.Secp256k1PrivateKey

	// Secp256k1PublicKey is a Secp256k1 public key.
	Secp256k1PublicKey = crypto.Secp256k1PublicKey

	// Secp256k1Signature is a Secp256k1 signature.
	Secp256k1Signature = crypto.Secp256k1Signature
)

// Re-export SLH-DSA-SHA2-128s (post-quantum, AIP-137) types.
type (
	// SlhDsaPrivateKey is an SLH-DSA-SHA2-128s private key (48-byte seed triple).
	// Must be wrapped with SingleSigner for transaction signing.
	SlhDsaPrivateKey = crypto.SlhDsaPrivateKey

	// SlhDsaPublicKey is an SLH-DSA-SHA2-128s public key (32 bytes).
	SlhDsaPublicKey = crypto.SlhDsaPublicKey

	// SlhDsaSignature is an SLH-DSA-SHA2-128s signature (7,856 bytes).
	SlhDsaSignature = crypto.SlhDsaSignature

	// SlhDsaAuthenticator combines an SLH-DSA-SHA2-128s public key and signature.
	SlhDsaAuthenticator = crypto.SlhDsaAuthenticator

	// SlhDsaSha2128sPrivateKey is an alias for SlhDsaPrivateKey matching the v1 and TypeScript SDK names.
	SlhDsaSha2128sPrivateKey = crypto.SlhDsaPrivateKey

	// SlhDsaSha2128sPublicKey is an alias for SlhDsaPublicKey matching the v1 and TypeScript SDK names.
	SlhDsaSha2128sPublicKey = crypto.SlhDsaPublicKey

	// SlhDsaSha2128sSignature is an alias for SlhDsaSignature matching the v1 and TypeScript SDK names.
	SlhDsaSha2128sSignature = crypto.SlhDsaSignature

	// SlhDsaSha2128sAuthenticator is an alias for SlhDsaAuthenticator matching the v1 and TypeScript SDK names.
	SlhDsaSha2128sAuthenticator = crypto.SlhDsaAuthenticator
)

// Re-export ML-DSA-44 (post-quantum, FIPS 204) types.
type (
	// MlDsa44PrivateKey is an ML-DSA-44 private key (32-byte FIPS 204 seed ξ).
	// Must be wrapped with SingleSigner for transaction signing.
	MlDsa44PrivateKey = crypto.MlDsa44PrivateKey

	// MlDsa44PublicKey is an ML-DSA-44 public key (1,312 bytes).
	MlDsa44PublicKey = crypto.MlDsa44PublicKey

	// MlDsa44Signature is an ML-DSA-44 signature (2,420 bytes).
	MlDsa44Signature = crypto.MlDsa44Signature

	// MlDsa44Authenticator combines an ML-DSA-44 public key and signature.
	MlDsa44Authenticator = crypto.MlDsa44Authenticator
)

// Re-export SingleKey types for unified key handling.
type (
	// SingleSigner wraps a MessageSigner for transaction signing.
	// Use this to wrap Secp256k1, ML-DSA-44, SLH-DSA-SHA2-128s, or any other MessageSigner.
	SingleSigner = crypto.SingleSigner

	// AnyPublicKey wraps different public key types for SingleKey scheme.
	AnyPublicKey = crypto.AnyPublicKey

	// AnyPublicKeyVariant identifies the public key variant inside AnyPublicKey.
	AnyPublicKeyVariant = crypto.AnyPublicKeyVariant

	// AnySignature wraps different signature types for SingleKey scheme.
	AnySignature = crypto.AnySignature

	// AnySignatureVariant identifies the signature variant inside AnySignature.
	AnySignatureVariant = crypto.AnySignatureVariant

	// SingleKeyAuthenticator combines an AnyPublicKey and AnySignature.
	SingleKeyAuthenticator = crypto.SingleKeyAuthenticator

	// PrivateKeyVariant identifies the private key type for AIP-80 formatting.
	PrivateKeyVariant = crypto.PrivateKeyVariant
)

// Re-export MultiEd25519 types.
type (
	// MultiEd25519PublicKey is a multi-sig Ed25519 public key.
	MultiEd25519PublicKey = crypto.MultiEd25519PublicKey

	// MultiEd25519Signature is a multi-sig Ed25519 signature.
	MultiEd25519Signature = crypto.MultiEd25519Signature

	// MultiEd25519Authenticator combines a MultiEd25519 key and signature.
	MultiEd25519Authenticator = crypto.MultiEd25519Authenticator
)

// Re-export MultiKey types.
type (
	// MultiKey is a multi-sig key that can contain mixed key types.
	MultiKey = crypto.MultiKey

	// MultiKeySignature is a signature for MultiKey.
	MultiKeySignature = crypto.MultiKeySignature

	// MultiKeyAuthenticator combines a MultiKey and signature.
	MultiKeyAuthenticator = crypto.MultiKeyAuthenticator

	// MultiKeySigner signs for a MultiKey account with the private keys it holds.
	MultiKeySigner = crypto.MultiKeySigner

	// IndexedAnySignature is an AnySignature tagged with its key index in a MultiKey.
	IndexedAnySignature = crypto.IndexedAnySignature
)

// Authenticator type constants.
const (
	AccountAuthenticatorEd25519      = crypto.AccountAuthenticatorEd25519
	AccountAuthenticatorMultiEd25519 = crypto.AccountAuthenticatorMultiEd25519
	AccountAuthenticatorSingleSender = crypto.AccountAuthenticatorSingleSender
	AccountAuthenticatorMultiKey     = crypto.AccountAuthenticatorMultiKey
)

// Derive scheme constants.
const (
	Ed25519Scheme         = crypto.Ed25519Scheme
	MultiEd25519Scheme    = crypto.MultiEd25519Scheme
	SingleKeyScheme       = crypto.SingleKeyScheme
	MultiKeyScheme        = crypto.MultiKeyScheme
	DeriveObjectScheme    = crypto.DeriveObjectScheme
	NamedObjectScheme     = crypto.NamedObjectScheme
	ResourceAccountScheme = crypto.ResourceAccountScheme
)

// AnyPublicKey variant constants.
const (
	AnyPublicKeyVariantEd25519          = crypto.AnyPublicKeyVariantEd25519
	AnyPublicKeyVariantSecp256k1        = crypto.AnyPublicKeyVariantSecp256k1
	AnyPublicKeyVariantSecp256r1        = crypto.AnyPublicKeyVariantSecp256r1
	AnyPublicKeyVariantKeyless          = crypto.AnyPublicKeyVariantKeyless
	AnyPublicKeyVariantFederatedKeyless = crypto.AnyPublicKeyVariantFederatedKeyless
	AnyPublicKeyVariantSlhDsaSha2_128s  = crypto.AnyPublicKeyVariantSlhDsaSha2_128s
	AnyPublicKeyVariantMlDsa44          = crypto.AnyPublicKeyVariantMlDsa44
)

// AnySignature variant constants.
const (
	AnySignatureVariantEd25519         = crypto.AnySignatureVariantEd25519
	AnySignatureVariantSecp256k1       = crypto.AnySignatureVariantSecp256k1
	AnySignatureVariantWebAuthn        = crypto.AnySignatureVariantWebAuthn
	AnySignatureVariantKeyless         = crypto.AnySignatureVariantKeyless
	AnySignatureVariantSlhDsaSha2_128s = crypto.AnySignatureVariantSlhDsaSha2_128s
	AnySignatureVariantMlDsa44         = crypto.AnySignatureVariantMlDsa44
)

// AIP-80 private key variant constants.
const (
	PrivateKeyVariantEd25519   = crypto.PrivateKeyVariantEd25519
	PrivateKeyVariantSecp256k1 = crypto.PrivateKeyVariantSecp256k1
	PrivateKeyVariantSecp256r1 = crypto.PrivateKeyVariantSecp256r1
	PrivateKeyVariantSlhDsa    = crypto.PrivateKeyVariantSlhDsa
	PrivateKeyVariantMlDsa44   = crypto.PrivateKeyVariantMlDsa44
)

// SLH-DSA-SHA2-128s size constants.
const (
	SlhDsaPublicKeySize  = crypto.SlhDsaPublicKeySize
	SlhDsaPrivateKeySize = crypto.SlhDsaPrivateKeySize
	SlhDsaSecretKeySize  = crypto.SlhDsaSecretKeySize
	SlhDsaSignatureSize  = crypto.SlhDsaSignatureSize
)

// ML-DSA-44 (FIPS 204) size and AIP-80 prefix constants.
const (
	MlDsa44PublicKeySize        = crypto.MlDsa44PublicKeySize
	MlDsa44PrivateKeySize       = crypto.MlDsa44PrivateKeySize
	MlDsa44SignatureSize        = crypto.MlDsa44SignatureSize
	MlDsa44PublicKeyAIP80Prefix = crypto.MlDsa44PublicKeyAIP80Prefix
	MlDsa44SignatureAIP80Prefix = crypto.MlDsa44SignatureAIP80Prefix
)

// Key generation functions.

// GenerateEd25519PrivateKey generates a new random Ed25519 private key.
var GenerateEd25519PrivateKey = crypto.GenerateEd25519PrivateKey

// GenerateSecp256k1Key generates a new random Secp256k1 private key.
var GenerateSecp256k1Key = crypto.GenerateSecp256k1Key

// GenerateSlhDsaPrivateKey generates a new random SLH-DSA-SHA2-128s private key.
var GenerateSlhDsaPrivateKey = crypto.GenerateSlhDsaPrivateKey

// GenerateSlhDsaSha2128sPrivateKey is an alias for GenerateSlhDsaPrivateKey.
var GenerateSlhDsaSha2128sPrivateKey = crypto.GenerateSlhDsaPrivateKey

// NewSlhDsaSingleSigner wraps an SLH-DSA-SHA2-128s private key in a SingleSigner.
var NewSlhDsaSingleSigner = crypto.NewSlhDsaSingleSigner

// GenerateMlDsa44PrivateKey generates a new random ML-DSA-44 private key.
var GenerateMlDsa44PrivateKey = crypto.GenerateMlDsa44PrivateKey

// NewMlDsa44PrivateKeyFromSeed creates an ML-DSA-44 private key from its 32-byte FIPS 204 seed ξ.
var NewMlDsa44PrivateKeyFromSeed = crypto.NewMlDsa44PrivateKeyFromSeed

// NewMlDsa44SingleSigner wraps an ML-DSA-44 private key in a SingleSigner.
var NewMlDsa44SingleSigner = crypto.NewMlDsa44SingleSigner

// DeriveAuthenticationKey derives the AuthenticationKey for a PublicKey, returning
// an error for nil or uninitialized keys instead of a meaningless key.
var DeriveAuthenticationKey = crypto.DeriveAuthenticationKey

// ValidateMnemonic reports whether the mnemonic is a valid BIP-39 phrase.
var ValidateMnemonic = crypto.ValidateMnemonic

// DefaultDerivationPath is the standard Petra-style Aptos Ed25519 BIP-44 path.
const DefaultDerivationPath = crypto.DefaultDerivationPath

// Ed25519PrivateKeyFromDerivationPath derives a legacy Ed25519 private key from a
// BIP-39 mnemonic and Aptos BIP-44 hardened path.
var Ed25519PrivateKeyFromDerivationPath = crypto.Ed25519PrivateKeyFromDerivationPath

// SlhDsaPrivateKeyFromDerivationPath derives an SLH-DSA-SHA2-128s private key from a
// BIP-39 mnemonic and a strict Aptos BIP-44 hardened path (m/44'/637'/a'/c'/i').
var SlhDsaPrivateKeyFromDerivationPath = crypto.SlhDsaPrivateKeyFromDerivationPath

// SlhDsaSha2128sPrivateKeyFromDerivationPath is an alias for SlhDsaPrivateKeyFromDerivationPath.
var SlhDsaSha2128sPrivateKeyFromDerivationPath = crypto.SlhDsaPrivateKeyFromDerivationPath

// MlDsa44PrivateKeyFromDerivationPath derives an ML-DSA-44 private key from a
// BIP-39 mnemonic and a strict Aptos BIP-44 hardened path (m/44'/637'/a'/c'/i').
var MlDsa44PrivateKeyFromDerivationPath = crypto.MlDsa44PrivateKeyFromDerivationPath

// ErrPrivateKeyNotSerializable is returned by MarshalJSON and GobEncode on every private
// key type: private keys refuse encoding/json and encoding/gob so they are never
// serialized by accident. Export a key deliberately with ToAIP80, ToHex or Bytes.
var ErrPrivateKeyNotSerializable = crypto.ErrPrivateKeyNotSerializable

// NewSingleSigner wraps a MessageSigner for transaction signing.
// Use this for Secp256k1 keys or when you want to use SingleKeyScheme.
var NewSingleSigner = crypto.NewSingleSigner

// NewMultiKeySigner creates a MultiKeySigner for a MultiKey from private keys keyed
// by their index in the MultiKey.
var NewMultiKeySigner = crypto.NewMultiKeySigner

// NewMultiKeySignature assembles a MultiKeySignature from indexed signatures.
var NewMultiKeySignature = crypto.NewMultiKeySignature

// ToAnyPublicKey wraps a public key (Ed25519, Secp256k1, Secp256r1,
// SLH-DSA-SHA2-128s) in an AnyPublicKey, e.g. to build a MultiKey.
var ToAnyPublicKey = crypto.ToAnyPublicKey

// NoAccountAuthenticator creates an authenticator for simulation.
var NoAccountAuthenticator = crypto.NoAccountAuthenticator

// AIP-80 private key formatting.
var (
	// FormatPrivateKey formats a private key as an AIP-80 compliant string.
	FormatPrivateKey = crypto.FormatPrivateKey

	// ParsePrivateKey parses an AIP-80 formatted private key string.
	ParsePrivateKey = crypto.ParsePrivateKey
)
