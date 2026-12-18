package crypto

import (
	"errors"
	"fmt"
	"reflect"

	"github.com/aptos-labs/aptos-go-sdk/v2/internal/bcs"
	"github.com/aptos-labs/aptos-go-sdk/v2/internal/util"
)

// SingleSigner wraps a MessageSigner to implement the Signer interface.
//
// SingleSigner uses the SingleKeyScheme for address derivation, which supports
// multiple key types including Ed25519 and Secp256k1.
//
// SingleSigner is safe for concurrent use as long as the wrapped key is. It does
// not cache the public or authentication key, so they always reflect the wrapped
// key's current state.
//
// Example:
//
//	secpKey, _ := crypto.GenerateSecp256k1Key()
//	signer := crypto.NewSingleSigner(secpKey)
//	auth, _ := signer.Sign(txnBytes)
//
// Implements [Signer].
type SingleSigner struct {
	inner MessageSigner
}

// NewSingleSigner creates a new SingleSigner from a MessageSigner.
func NewSingleSigner(signer MessageSigner) *SingleSigner {
	return &SingleSigner{inner: signer}
}

// Inner returns the underlying MessageSigner wrapped by this SingleSigner.
// This is useful for accessing key-type-specific behavior such as AIP-80
// export that is not exposed through the Signer interface.
func (s *SingleSigner) Inner() MessageSigner {
	return s.inner
}

// Sign signs a message and returns an AccountAuthenticator.
//
// Implements [Signer].
func (s *SingleSigner) Sign(msg []byte) (*AccountAuthenticator, error) {
	sig, err := s.SignMessage(msg)
	if err != nil {
		return nil, err
	}

	pubKey, ok := s.PubKey().(*AnyPublicKey)
	if !ok {
		return nil, errors.New("expected AnyPublicKey")
	}
	anySig, ok := sig.(*AnySignature)
	if !ok {
		return nil, errors.New("expected AnySignature")
	}

	auth := &SingleKeyAuthenticator{
		PubKey: pubKey,
		Sig:    anySig,
	}
	return &AccountAuthenticator{
		Variant: AccountAuthenticatorSingleSender,
		Auth:    auth,
	}, nil
}

// SignMessage signs a message and returns an AnySignature.
//
// Note: Secp256r1 keys cannot be used for direct signing through SingleSigner.
// Secp256r1 is only supported on Aptos through WebAuthn authentication.
// Use WebAuthn-specific signing flows for Secp256r1 keys.
//
// Implements [Signer].
func (s *SingleSigner) SignMessage(msg []byte) (Signature, error) {
	// Secp256r1 is not supported for direct signing - must use WebAuthn
	if _, ok := s.inner.(*Secp256r1PrivateKey); ok {
		return nil, errors.New("secp256r1 keys cannot be used for direct signing; use WebAuthn authentication instead")
	}

	sig, err := s.inner.SignMessage(msg)
	if err != nil {
		return nil, err
	}
	return &AnySignature{
		Variant:   s.signatureVariant(),
		Signature: sig,
	}, nil
}

// SimulationAuthenticator creates an authenticator with an empty signature for simulation.
//
// Implements [Signer].
func (s *SingleSigner) SimulationAuthenticator() *AccountAuthenticator {
	pubKey, ok := s.PubKey().(*AnyPublicKey)
	if !ok {
		return nil
	}
	return &AccountAuthenticator{
		Variant: AccountAuthenticatorSingleSender,
		Auth: &SingleKeyAuthenticator{
			PubKey: pubKey,
			Sig:    s.EmptySignature(),
		},
	}
}

// AuthKey returns the AuthenticationKey derived from this signer.
//
// It is derived from the wrapped key on every call (not cached), so it stays
// correct if the key is later loaded with FromBytes or wiped with Clear; an
// uninitialized key yields the all-zero authentication key.
//
// Implements [Signer].
func (s *SingleSigner) AuthKey() *AuthenticationKey {
	out := &AuthenticationKey{}
	out.FromPublicKey(s.anyPublicKey())
	return out
}

// PubKey returns the AnyPublicKey for this signer.
//
// It is derived from the wrapped key on every call (not cached): the wrapped
// SDK key types cache or embed their own public key, so this is cheap, and it
// cannot go stale when the key is loaded with FromBytes or wiped with Clear.
//
// Implements [Signer].
func (s *SingleSigner) PubKey() PublicKey {
	return s.anyPublicKey()
}

// anyPublicKey wraps the inner signer's verifying key as an AnyPublicKey.
func (s *SingleSigner) anyPublicKey() *AnyPublicKey {
	return &AnyPublicKey{
		Variant: s.publicKeyVariant(),
		PubKey:  s.inner.VerifyingKey(),
	}
}

// EmptySignature returns an empty AnySignature for simulation.
func (s *SingleSigner) EmptySignature() *AnySignature {
	return &AnySignature{
		Variant:   s.signatureVariant(),
		Signature: s.inner.EmptySignature(),
	}
}

func (s *SingleSigner) signatureVariant() AnySignatureVariant {
	switch s.inner.(type) {
	case *Ed25519PrivateKey:
		return AnySignatureVariantEd25519
	case *Secp256k1PrivateKey:
		return AnySignatureVariantSecp256k1
	case *Secp256r1PrivateKey:
		// Secp256r1 is not supported for direct signing - must use WebAuthn.
		// This case should not be reached as SignMessage returns an error early.
		panic("secp256r1 keys cannot be used for direct signing; use WebAuthn authentication instead")
	case *SlhDsaPrivateKey:
		return AnySignatureVariantSlhDsaSha2_128s
	case *MlDsa44PrivateKey:
		return AnySignatureVariantMlDsa44
	default:
		// Panic on unknown types to catch programming errors early
		// rather than silently producing invalid signatures
		panic(fmt.Sprintf("unknown private key type for signature variant: %T", s.inner))
	}
}

func (s *SingleSigner) publicKeyVariant() AnyPublicKeyVariant {
	switch s.inner.(type) {
	case *Ed25519PrivateKey:
		return AnyPublicKeyVariantEd25519
	case *Secp256k1PrivateKey:
		return AnyPublicKeyVariantSecp256k1
	case *Secp256r1PrivateKey:
		return AnyPublicKeyVariantSecp256r1
	case *SlhDsaPrivateKey:
		return AnyPublicKeyVariantSlhDsaSha2_128s
	case *MlDsa44PrivateKey:
		return AnyPublicKeyVariantMlDsa44
	default:
		// Panic on unknown types to catch programming errors early
		// rather than silently producing invalid public keys
		panic(fmt.Sprintf("unknown private key type for public key variant: %T", s.inner))
	}
}

// AnyPublicKeyVariant identifies the type of public key in AnyPublicKey.
type AnyPublicKeyVariant uint32

const (
	AnyPublicKeyVariantEd25519          AnyPublicKeyVariant = 0
	AnyPublicKeyVariantSecp256k1        AnyPublicKeyVariant = 1
	AnyPublicKeyVariantSecp256r1        AnyPublicKeyVariant = 2
	AnyPublicKeyVariantKeyless          AnyPublicKeyVariant = 3
	AnyPublicKeyVariantFederatedKeyless AnyPublicKeyVariant = 4
	AnyPublicKeyVariantSlhDsaSha2_128s  AnyPublicKeyVariant = 5
	AnyPublicKeyVariantMlDsa44          AnyPublicKeyVariant = 6
)

// AnyPublicKey wraps different public key types for use with SingleSigner.
//
// Implements:
//   - [VerifyingKey]
//   - [PublicKey]
//   - [CryptoMaterial]
//   - [bcs.Struct]
type AnyPublicKey struct {
	Variant AnyPublicKeyVariant
	PubKey  VerifyingKey
}

// ToAnyPublicKey converts a VerifyingKey to an AnyPublicKey.
func ToAnyPublicKey(key VerifyingKey) (*AnyPublicKey, error) {
	switch k := key.(type) {
	case *Ed25519PublicKey:
		return &AnyPublicKey{Variant: AnyPublicKeyVariantEd25519, PubKey: k}, nil
	case *Secp256k1PublicKey:
		return &AnyPublicKey{Variant: AnyPublicKeyVariantSecp256k1, PubKey: k}, nil
	case *Secp256r1PublicKey:
		return &AnyPublicKey{Variant: AnyPublicKeyVariantSecp256r1, PubKey: k}, nil
	case *SlhDsaPublicKey:
		return &AnyPublicKey{Variant: AnyPublicKeyVariantSlhDsaSha2_128s, PubKey: k}, nil
	case *MlDsa44PublicKey:
		return &AnyPublicKey{Variant: AnyPublicKeyVariantMlDsa44, PubKey: k}, nil
	case *AnyPublicKey:
		return k, nil
	default:
		return nil, fmt.Errorf("unknown public key type: %T", key)
	}
}

// Verify verifies a signature against a message.
//
// Implements [VerifyingKey].
func (key *AnyPublicKey) Verify(msg []byte, sig Signature) bool {
	if key == nil || key.PubKey == nil {
		return false
	}
	anySig, ok := sig.(*AnySignature)
	if !ok || anySig == nil || anySig.Signature == nil {
		return false
	}

	// WebAuthn signatures require special handling
	if anySig.Variant == AnySignatureVariantWebAuthn {
		webAuthnSig, ok := anySig.Signature.(*PartialAuthenticatorAssertionResponse)
		if !ok {
			return false
		}
		return webAuthnSig.Verify(msg, key)
	}

	return key.PubKey.Verify(msg, anySig.Signature)
}

// AuthKey returns the AuthenticationKey for this public key.
//
// Implements [PublicKey].
func (key *AnyPublicKey) AuthKey() *AuthenticationKey {
	out := &AuthenticationKey{}
	out.FromPublicKey(key)
	return out
}

// Scheme returns SingleKeyScheme.
//
// Implements [PublicKey].
func (key *AnyPublicKey) Scheme() uint8 {
	return SingleKeyScheme
}

// Bytes returns the BCS-serialized public key.
//
// Implements [CryptoMaterial].
//
// Returns nil if the key cannot be serialized (for example, if its inner public
// key is nil or uninitialized).
func (key *AnyPublicKey) Bytes() []byte {
	val, err := bcs.Serialize(key)
	if err != nil {
		return nil
	}
	return val
}

// FromBytes deserializes from BCS bytes.
//
// Implements [CryptoMaterial].
func (key *AnyPublicKey) FromBytes(bytes []byte) error {
	return bcs.Deserialize(key, bytes)
}

// ToHex returns the hex representation with "0x" prefix.
//
// Implements [CryptoMaterial].
func (key *AnyPublicKey) ToHex() string {
	return util.BytesToHex(key.Bytes())
}

// FromHex parses a hex string into the public key.
//
// Implements [CryptoMaterial].
func (key *AnyPublicKey) FromHex(hexStr string) error {
	bytes, err := util.ParseHex(hexStr)
	if err != nil {
		return err
	}
	return key.FromBytes(bytes)
}

// MarshalBCS serializes the public key to BCS.
//
// Implements [bcs.Marshaler].
func (key *AnyPublicKey) MarshalBCS(ser *bcs.Serializer) {
	if key == nil || isNilValue(key.PubKey) {
		ser.SetError(errors.New("AnyPublicKey is not initialized"))
		return
	}
	ser.Uleb128(uint32(key.Variant))
	ser.Struct(key.PubKey)
}

// UnmarshalBCS deserializes the public key from BCS.
//
// Implements [bcs.Unmarshaler].
func (key *AnyPublicKey) UnmarshalBCS(des *bcs.Deserializer) {
	key.Variant = AnyPublicKeyVariant(des.Uleb128())
	if des.Error() != nil {
		return
	}
	switch key.Variant {
	case AnyPublicKeyVariantEd25519:
		key.PubKey = &Ed25519PublicKey{}
	case AnyPublicKeyVariantSecp256k1:
		key.PubKey = &Secp256k1PublicKey{}
	case AnyPublicKeyVariantSecp256r1:
		key.PubKey = &Secp256r1PublicKey{}
	case AnyPublicKeyVariantKeyless:
		key.PubKey = &KeylessPublicKey{}
	case AnyPublicKeyVariantFederatedKeyless:
		key.PubKey = &FederatedKeylessPublicKey{}
	case AnyPublicKeyVariantSlhDsaSha2_128s:
		key.PubKey = &SlhDsaPublicKey{}
	case AnyPublicKeyVariantMlDsa44:
		key.PubKey = &MlDsa44PublicKey{}
	default:
		des.SetError(fmt.Errorf("unknown public key variant: %d", key.Variant))
		return
	}
	des.Struct(key.PubKey)
}

// AnySignatureVariant identifies the type of signature in AnySignature.
type AnySignatureVariant uint32

const (
	AnySignatureVariantEd25519         AnySignatureVariant = 0
	AnySignatureVariantSecp256k1       AnySignatureVariant = 1
	AnySignatureVariantWebAuthn        AnySignatureVariant = 2
	AnySignatureVariantKeyless         AnySignatureVariant = 3
	AnySignatureVariantSlhDsaSha2_128s AnySignatureVariant = 4
	AnySignatureVariantMlDsa44         AnySignatureVariant = 5
)

// AnySignature wraps different signature types for use with SingleSigner.
//
// Implements:
//   - [Signature]
//   - [CryptoMaterial]
//   - [bcs.Struct]
type AnySignature struct {
	Variant   AnySignatureVariant
	Signature Signature
}

// Bytes returns the BCS-serialized signature.
//
// Implements [CryptoMaterial].
func (e *AnySignature) Bytes() []byte {
	val, _ := bcs.Serialize(e)
	return val
}

// FromBytes deserializes from BCS bytes.
//
// Implements [CryptoMaterial].
func (e *AnySignature) FromBytes(bytes []byte) error {
	return bcs.Deserialize(e, bytes)
}

// ToHex returns the hex representation with "0x" prefix.
//
// Implements [CryptoMaterial].
func (e *AnySignature) ToHex() string {
	return util.BytesToHex(e.Bytes())
}

// FromHex parses a hex string into the signature.
//
// Implements [CryptoMaterial].
func (e *AnySignature) FromHex(hexStr string) error {
	bytes, err := util.ParseHex(hexStr)
	if err != nil {
		return err
	}
	return e.FromBytes(bytes)
}

// MarshalBCS serializes the signature to BCS.
//
// Implements [bcs.Marshaler].
func (e *AnySignature) MarshalBCS(ser *bcs.Serializer) {
	if e == nil || isNilValue(e.Signature) {
		ser.SetError(errors.New("AnySignature is not initialized"))
		return
	}
	ser.Uleb128(uint32(e.Variant))
	ser.Struct(e.Signature)
}

// UnmarshalBCS deserializes the signature from BCS.
//
// Implements [bcs.Unmarshaler].
func (e *AnySignature) UnmarshalBCS(des *bcs.Deserializer) {
	e.Variant = AnySignatureVariant(des.Uleb128())
	if des.Error() != nil {
		return
	}
	switch e.Variant {
	case AnySignatureVariantEd25519:
		e.Signature = &Ed25519Signature{}
	case AnySignatureVariantSecp256k1:
		e.Signature = &Secp256k1Signature{}
	case AnySignatureVariantWebAuthn:
		e.Signature = &PartialAuthenticatorAssertionResponse{}
	case AnySignatureVariantKeyless:
		e.Signature = &KeylessSignature{}
	case AnySignatureVariantSlhDsaSha2_128s:
		e.Signature = &SlhDsaSignature{}
	case AnySignatureVariantMlDsa44:
		e.Signature = &MlDsa44Signature{}
	default:
		des.SetError(fmt.Errorf("unknown signature variant: %d", e.Variant))
		return
	}
	des.Struct(e.Signature)
}

// SingleKeyAuthenticator is the authenticator for SingleSigner.
//
// Implements:
//   - [AccountAuthenticatorImpl]
//   - [bcs.Struct]
type SingleKeyAuthenticator struct {
	PubKey *AnyPublicKey
	Sig    *AnySignature
}

// PublicKey returns the public key.
//
// Implements [AccountAuthenticatorImpl].
func (ea *SingleKeyAuthenticator) PublicKey() PublicKey {
	return ea.PubKey
}

// Signature returns the signature.
//
// Implements [AccountAuthenticatorImpl].
func (ea *SingleKeyAuthenticator) Signature() Signature {
	return ea.Sig
}

// Verify returns true if the signature is valid for the message.
//
// Implements [AccountAuthenticatorImpl].
func (ea *SingleKeyAuthenticator) Verify(msg []byte) bool {
	if ea == nil || ea.PubKey == nil || ea.Sig == nil {
		return false
	}
	return ea.PubKey.Verify(msg, ea.Sig)
}

// MarshalBCS serializes the authenticator to BCS.
//
// Implements [bcs.Marshaler].
func (ea *SingleKeyAuthenticator) MarshalBCS(ser *bcs.Serializer) {
	if ea == nil || ea.PubKey == nil || ea.Sig == nil {
		ser.SetError(errors.New("SingleKeyAuthenticator is not initialized"))
		return
	}
	ser.Struct(ea.PubKey)
	ser.Struct(ea.Sig)
}

// UnmarshalBCS deserializes the authenticator from BCS.
//
// Implements [bcs.Unmarshaler].
func (ea *SingleKeyAuthenticator) UnmarshalBCS(des *bcs.Deserializer) {
	ea.PubKey = &AnyPublicKey{}
	des.Struct(ea.PubKey)
	if des.Error() != nil {
		return
	}
	ea.Sig = &AnySignature{}
	des.Struct(ea.Sig)
}

// isNilValue reports whether v is nil or an interface holding a typed nil
// pointer (e.g. a VerifyingKey holding a nil *Ed25519PublicKey), which would
// otherwise panic when serialized.
func isNilValue(v any) bool {
	if v == nil {
		return true
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Pointer, reflect.Interface, reflect.Map, reflect.Slice, reflect.Func, reflect.Chan:
		return rv.IsNil()
	default:
		return false
	}
}
