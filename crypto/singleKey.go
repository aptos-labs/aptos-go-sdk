package crypto

import (
	"errors"
	"fmt"
	"reflect"

	"github.com/aptos-labs/aptos-go-sdk/bcs"
	"github.com/aptos-labs/aptos-go-sdk/internal/util"
)

// region SingleSigner

// SingleSigner is a wrapper around different types of MessageSigners to allow for many types of keys
//
// Implements:
//   - [Signer]
//   - [MessageSigner]
type SingleSigner struct {
	Signer MessageSigner // Signer is the actual signer or private key
}

// NewSingleSigner creates a new [SingleSigner] with the given [MessageSigner]
func NewSingleSigner(input MessageSigner) *SingleSigner {
	return &SingleSigner{Signer: input}
}

// SignMessage similar, but doesn't implement [MessageSigner] so there's no circular usage
//
// Returns an error if the wrapped signer's key type is not supported by [AnySignature].
func (key *SingleSigner) SignMessage(msg []byte) (Signature, error) {
	variant, err := key.signatureVariant()
	if err != nil {
		return nil, err
	}
	signature, err := key.Signer.SignMessage(msg)
	if err != nil {
		return nil, err
	}

	return &AnySignature{
		Variant:   variant,
		Signature: signature,
	}, nil
}

// signatureVariant determines the [AnySignatureVariant] from the wrapped private key
// type or, for custom [MessageSigner] implementations, from the type of its
// [VerifyingKey]. Unknown key types are an error rather than defaulting to Ed25519.
func (key *SingleSigner) signatureVariant() (AnySignatureVariant, error) {
	if key == nil || key.Signer == nil {
		return 0, errors.New("single signer has no inner signer")
	}
	switch key.Signer.(type) {
	case *Ed25519PrivateKey:
		return AnySignatureVariantEd25519, nil
	case *Secp256k1PrivateKey:
		return AnySignatureVariantSecp256k1, nil
	case *SlhDsaSha2128sPrivateKey:
		return AnySignatureVariantSlhDsaSha2128s, nil
	case *MlDsa44PrivateKey:
		return AnySignatureVariantMlDsa44, nil
	}
	pubVariant, err := key.publicKeyVariant()
	if err != nil {
		return 0, err
	}
	switch pubVariant {
	case AnyPublicKeyVariantEd25519:
		return AnySignatureVariantEd25519, nil
	case AnyPublicKeyVariantSecp256k1:
		return AnySignatureVariantSecp256k1, nil
	case AnyPublicKeyVariantSlhDsaSha2128s:
		return AnySignatureVariantSlhDsaSha2128s, nil
	case AnyPublicKeyVariantMlDsa44:
		return AnySignatureVariantMlDsa44, nil
	default:
		return 0, fmt.Errorf("unsupported public key variant %d for single signer", pubVariant)
	}
}

// publicKeyVariant determines the [AnyPublicKeyVariant] from the wrapped private key
// type or, for custom [MessageSigner] implementations, from the type of its
// [VerifyingKey]. Unknown key types are an error rather than defaulting to Ed25519.
func (key *SingleSigner) publicKeyVariant() (AnyPublicKeyVariant, error) {
	if key == nil || key.Signer == nil {
		return 0, errors.New("single signer has no inner signer")
	}
	switch key.Signer.(type) {
	case *Ed25519PrivateKey:
		return AnyPublicKeyVariantEd25519, nil
	case *Secp256k1PrivateKey:
		return AnyPublicKeyVariantSecp256k1, nil
	case *SlhDsaSha2128sPrivateKey:
		return AnyPublicKeyVariantSlhDsaSha2128s, nil
	case *MlDsa44PrivateKey:
		return AnyPublicKeyVariantMlDsa44, nil
	}
	switch vk := key.Signer.VerifyingKey().(type) {
	case *Ed25519PublicKey:
		return AnyPublicKeyVariantEd25519, nil
	case *Secp256k1PublicKey:
		return AnyPublicKeyVariantSecp256k1, nil
	case *SlhDsaSha2128sPublicKey:
		return AnyPublicKeyVariantSlhDsaSha2128s, nil
	case *MlDsa44PublicKey:
		return AnyPublicKeyVariantMlDsa44, nil
	default:
		return 0, fmt.Errorf("unsupported key type for single signer: %T (verifying key %T)", key.Signer, vk)
	}
}

// SignatureVariant returns the [AnySignatureVariant] for the wrapped signer.
//
// Panics if the wrapped signer's key type is unsupported (previously this silently
// returned [AnySignatureVariantEd25519]); [SingleSigner.SignMessage] and
// [SingleSigner.Sign] return an error in that case instead.
func (key *SingleSigner) SignatureVariant() AnySignatureVariant {
	variant, err := key.signatureVariant()
	if err != nil {
		panic(err.Error())
	}
	return variant
}

// EmptySignature returns an [AnySignature] with an empty inner signature for simulation.
//
// Panics if the wrapped signer's key type is unsupported; see [SingleSigner.SignatureVariant].
func (key *SingleSigner) EmptySignature() *AnySignature {
	return &AnySignature{
		Variant:   key.SignatureVariant(),
		Signature: key.Signer.EmptySignature(),
	}
}

// region SingleSigner Signer implementation

// Sign signs a transaction and returns an associated [AccountAuthenticator]
//
// Implements:
//   - [Signer]
func (key *SingleSigner) Sign(msg []byte) (*AccountAuthenticator, error) {
	signature, err := key.SignMessage(msg)
	if err != nil {
		return nil, err
	}

	pubkey, ok := key.PubKey().(*AnyPublicKey)
	if !ok {
		return nil, errors.New("invalid public key")
	}
	sig, ok := signature.(*AnySignature)
	if !ok {
		return nil, errors.New("invalid signature")
	}
	auth := &SingleKeyAuthenticator{
		PubKey: pubkey,
		Sig:    sig,
	}
	return &AccountAuthenticator{Variant: AccountAuthenticatorSingleSender, Auth: auth}, nil
}

// SimulationAuthenticator creates a new [AccountAuthenticator] for simulation purposes
//
// Returns nil if the wrapped signer's key type is unsupported.
//
// Implements:
//   - [Signer]
func (key *SingleSigner) SimulationAuthenticator() *AccountAuthenticator {
	pubKey, ok := key.PubKey().(*AnyPublicKey)
	if !ok {
		return nil
	}
	return &AccountAuthenticator{
		Variant: AccountAuthenticatorSingleSender,
		Auth: &SingleKeyAuthenticator{
			PubKey: pubKey,
			Sig:    key.EmptySignature(),
		},
	}
}

// AuthKey gives the [AuthenticationKey] associated with the [Signer]
//
// Implements:
//   - [Signer]
func (key *SingleSigner) AuthKey() *AuthenticationKey {
	out := &AuthenticationKey{}
	out.FromPublicKey(key.PubKey())
	return out
}

// PubKey Retrieve the [PublicKey] for [Signature] verification
//
// Returns nil if the wrapped signer's key type is unsupported (previously it was
// silently labeled as Ed25519).
//
// Implements:
//   - [Signer]
func (key *SingleSigner) PubKey() PublicKey {
	keyType, err := key.publicKeyVariant()
	if err != nil {
		return nil
	}
	return &AnyPublicKey{
		Variant: keyType,
		PubKey:  key.Signer.VerifyingKey(),
	}
}

// endregion
// endregion

// region AnyPublicKey

// AnyPublicKeyVariant is an enum ID for the public key used in AnyPublicKey
type AnyPublicKeyVariant uint32

const (
	AnyPublicKeyVariantEd25519          AnyPublicKeyVariant = 0 // AnyPublicKeyVariantEd25519 is the variant for [Ed25519PublicKey]
	AnyPublicKeyVariantSecp256k1        AnyPublicKeyVariant = 1 // AnyPublicKeyVariantSecp256k1 is the variant for [Secp256k1PublicKey]
	AnyPublicKeyVariantSecp256r1        AnyPublicKeyVariant = 2 // AnyPublicKeyVariantSecp256r1 is reserved; no Secp256r1 key type in the v1 module
	AnyPublicKeyVariantKeyless          AnyPublicKeyVariant = 3 // AnyPublicKeyVariantKeyless is reserved; no keyless key type in the v1 module
	AnyPublicKeyVariantFederatedKeyless AnyPublicKeyVariant = 4 // AnyPublicKeyVariantFederatedKeyless is reserved; no federated keyless type in the v1 module
	AnyPublicKeyVariantSlhDsaSha2128s   AnyPublicKeyVariant = 5 // AnyPublicKeyVariantSlhDsaSha2128s is the variant for [SlhDsaSha2128sPublicKey]
	AnyPublicKeyVariantMlDsa44          AnyPublicKeyVariant = 6 // AnyPublicKeyVariantMlDsa44 is the variant for [MlDsa44PublicKey]

	// AnyPublicKeyVariantSlhDsaSha2_128s is an alias matching the on-chain / TS naming.
	AnyPublicKeyVariantSlhDsaSha2_128s = AnyPublicKeyVariantSlhDsaSha2128s
)

// AnyPublicKey is used by SingleSigner and MultiKey to allow for using different keys with the same structs
// Implements [VerifyingKey], [PublicKey], [CryptoMaterial], [bcs.Marshaler], [bcs.Unmarshaler], [bcs.Struct]
type AnyPublicKey struct {
	Variant AnyPublicKeyVariant // Variant is the type of public key
	PubKey  VerifyingKey        // PubKey is the actual public key
}

// ToAnyPublicKey converts a [VerifyingKey] to an [AnyPublicKey]
func ToAnyPublicKey(key VerifyingKey) (*AnyPublicKey, error) {
	out := &AnyPublicKey{}
	switch key := key.(type) {
	case *Ed25519PublicKey:
		out.Variant = AnyPublicKeyVariantEd25519
	case *Secp256k1PublicKey:
		out.Variant = AnyPublicKeyVariantSecp256k1
	case *SlhDsaSha2128sPublicKey:
		out.Variant = AnyPublicKeyVariantSlhDsaSha2128s
	case *MlDsa44PublicKey:
		out.Variant = AnyPublicKeyVariantMlDsa44
	case *AnyPublicKey:
		// Passthrough for conversion
		return key, nil
	default:
		return nil, fmt.Errorf("unknown public key type: %T", key)
	}
	out.PubKey = key
	return out, nil
}

// region AnyPublicKey VerifyingKey implementation

// Verify verifies the signature against the message
//
// Implements:
//   - [VerifyingKey]
func (key *AnyPublicKey) Verify(msg []byte, sig Signature) bool {
	if key == nil || key.PubKey == nil {
		return false
	}
	switch sig := sig.(type) {
	case *AnySignature:
		if sig == nil || sig.Signature == nil {
			return false
		}
		return key.PubKey.Verify(msg, sig.Signature)
	default:
		return false
	}
}

// endregion

// region AnyPublicKey PublicKey implementation

// AuthKey converts the public key to an authentication key
//
// Implements:
//   - [PublicKey]
func (key *AnyPublicKey) AuthKey() *AuthenticationKey {
	out := &AuthenticationKey{}
	out.FromPublicKey(key)
	return out
}

// Scheme returns the scheme for the public key
//
// Implements:
//   - [PublicKey]
func (key *AnyPublicKey) Scheme() uint8 {
	return SingleKeyScheme
}

// endregion

// region AnyPublicKey CryptoMaterial implementation

// Bytes returns the raw bytes of the [AnyPublicKey]
//
// Implements:
//   - [CryptoMaterial]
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

// FromBytes sets the [AnyPublicKey] to the given bytes
//
// Implements:
//   - [CryptoMaterial]
func (key *AnyPublicKey) FromBytes(bytes []byte) error {
	return bcs.Deserialize(key, bytes)
}

// ToHex returns the hex string representation of the [AnyPublicKey], with a leading 0x
//
// Implements:
//   - [CryptoMaterial]
func (key *AnyPublicKey) ToHex() string {
	return util.BytesToHex(key.Bytes())
}

// FromHex sets the [AnyPublicKey] to the bytes represented by the hex string, with or without a leading 0x
//
// Implements:
//   - [CryptoMaterial]
func (key *AnyPublicKey) FromHex(hexStr string) error {
	bytes, err := util.ParseHex(hexStr)
	if err != nil {
		return err
	}
	return key.FromBytes(bytes)
}

// endregion

// region AnyPublicKey bcs.Struct implementation

// MarshalBCS serializes the [AnyPublicKey] to bytes
//
// Implements:
//   - [bcs.Marshaler]
func (key *AnyPublicKey) MarshalBCS(ser *bcs.Serializer) {
	if key == nil || isNilValue(key.PubKey) {
		ser.SetError(errors.New("AnyPublicKey is not initialized"))
		return
	}
	ser.Uleb128(uint32(key.Variant))
	ser.Struct(key.PubKey)
}

// UnmarshalBCS deserializes the [AnyPublicKey] from bytes
//
// Implements:
//   - [bcs.Unmarshaler]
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
	case AnyPublicKeyVariantSlhDsaSha2128s:
		key.PubKey = &SlhDsaSha2128sPublicKey{}
	case AnyPublicKeyVariantMlDsa44:
		key.PubKey = &MlDsa44PublicKey{}
	default:
		des.SetError(fmt.Errorf("unknown public key variant: %d", key.Variant))
		return
	}
	des.Struct(key.PubKey)
}

// endregion
// endregion

// region AnySignature

// AnySignatureVariant is an enum ID for the signature used in AnySignature
type AnySignatureVariant uint32

const (
	AnySignatureVariantEd25519        AnySignatureVariant = 0 // AnySignatureVariantEd25519 is the variant for [Ed25519Signature]
	AnySignatureVariantSecp256k1      AnySignatureVariant = 1 // AnySignatureVariantSecp256k1 is the variant for [Secp256k1Signature]
	AnySignatureVariantWebAuthn       AnySignatureVariant = 2 // AnySignatureVariantWebAuthn is reserved; no WebAuthn type in the v1 module
	AnySignatureVariantKeyless        AnySignatureVariant = 3 // AnySignatureVariantKeyless is reserved; no keyless type in the v1 module
	AnySignatureVariantSlhDsaSha2128s AnySignatureVariant = 4 // AnySignatureVariantSlhDsaSha2128s is the variant for [SlhDsaSha2128sSignature]
	AnySignatureVariantMlDsa44        AnySignatureVariant = 5 // AnySignatureVariantMlDsa44 is the variant for [MlDsa44Signature]

	// AnySignatureVariantSlhDsaSha2_128s is an alias matching the on-chain / TS naming.
	AnySignatureVariantSlhDsaSha2_128s = AnySignatureVariantSlhDsaSha2128s
)

// AnySignature is a wrapper around signatures signed with SingleSigner and verified with AnyPublicKey
//
// Implements:
//   - [Signature]
//   - [CryptoMaterial]
//   - [bcs.Marshaler]
//   - [bcs.Unmarshaler]
//   - [bcs.Struct]
type AnySignature struct {
	Variant   AnySignatureVariant
	Signature Signature
}

// region AnySignature CryptoMaterial implementation

// Bytes returns the raw bytes of the [AnySignature]
//
// Implements:
//   - [CryptoMaterial]
func (e *AnySignature) Bytes() []byte {
	val, _ := bcs.Serialize(e)
	return val
}

// FromBytes sets the [AnySignature] to the given bytes
//
// Implements:
//   - [CryptoMaterial]
func (e *AnySignature) FromBytes(bytes []byte) error {
	return bcs.Deserialize(e, bytes)
}

// ToHex returns the hex string representation of the [AnySignature], with a leading 0x
//
// Implements:
//   - [CryptoMaterial]
func (e *AnySignature) ToHex() string {
	return util.BytesToHex(e.Bytes())
}

// FromHex sets the [AnySignature] to the bytes represented by the hex string, with or without a leading 0x
//
// Implements:
//   - [CryptoMaterial]
func (e *AnySignature) FromHex(hexStr string) error {
	bytes, err := util.ParseHex(hexStr)
	if err != nil {
		return err
	}
	return e.FromBytes(bytes)
}

// endregion

// region AnySignature bcs.Struct implementation

// MarshalBCS serializes the [AnySignature] to bytes
//
// Implements:
//   - [bcs.Marshaler]
func (e *AnySignature) MarshalBCS(ser *bcs.Serializer) {
	if e == nil || isNilValue(e.Signature) {
		ser.SetError(errors.New("AnySignature is not initialized"))
		return
	}
	ser.Uleb128(uint32(e.Variant))
	ser.Struct(e.Signature)
}

// UnmarshalBCS deserializes the [AnySignature] from bytes
//
// Implements:
//   - [bcs.Unmarshaler]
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
	case AnySignatureVariantSlhDsaSha2128s:
		e.Signature = &SlhDsaSha2128sSignature{}
	case AnySignatureVariantMlDsa44:
		e.Signature = &MlDsa44Signature{}
	default:
		des.SetError(fmt.Errorf("unknown signature variant: %d", e.Variant))
		return
	}
	des.Struct(e.Signature)
}

// endregion
// endregion

// region SingleKeyAuthenticator

// SingleKeyAuthenticator is an authenticator for a [SingleSigner]
//
// Implements:
//   - [AccountAuthenticatorImpl]
//   - [bcs.Marshaler]
//   - [bcs.Unmarshaler]
//   - [bcs.Struct]
type SingleKeyAuthenticator struct {
	PubKey *AnyPublicKey
	Sig    *AnySignature
}

// region SingleKeyAuthenticator AccountAuthenticatorImpl implementation

// PublicKey returns the public key of the authenticator
//
// Implements:
//   - [AccountAuthenticatorImpl]
func (ea *SingleKeyAuthenticator) PublicKey() PublicKey {
	return ea.PubKey
}

// Signature returns the signature of the authenticator
//
// Implements:
//   - [AccountAuthenticatorImpl]
func (ea *SingleKeyAuthenticator) Signature() Signature {
	return ea.Sig
}

// Verify verifies the signature against the message
//
// Implements:
//   - [AccountAuthenticatorImpl]
func (ea *SingleKeyAuthenticator) Verify(msg []byte) bool {
	if ea == nil || ea.PubKey == nil || ea.Sig == nil {
		return false
	}
	return ea.PubKey.Verify(msg, ea.Sig)
}

// endregion

// region SingleKeyAuthenticator bcs.Struct implementation

// MarshalBCS serializes the authenticator to bytes
//
// Implements:
//   - [bcs.Marshaler]
func (ea *SingleKeyAuthenticator) MarshalBCS(ser *bcs.Serializer) {
	if ea == nil || ea.PubKey == nil || ea.Sig == nil {
		ser.SetError(errors.New("SingleKeyAuthenticator is not initialized"))
		return
	}
	ser.Struct(ea.PubKey)
	ser.Struct(ea.Sig)
}

// UnmarshalBCS deserializes the authenticator from bytes
//
// Implements:
//   - [bcs.Unmarshaler]
func (ea *SingleKeyAuthenticator) UnmarshalBCS(des *bcs.Deserializer) {
	ea.PubKey = &AnyPublicKey{}
	des.Struct(ea.PubKey)
	err := des.Error()
	if err != nil {
		return
	}
	ea.Sig = &AnySignature{}
	des.Struct(ea.Sig)
}

// endregion
// endregion

// isNilValue reports whether v is nil or an interface holding a typed nil
// pointer (e.g. a PublicKey holding a nil *Ed25519PublicKey), which would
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
