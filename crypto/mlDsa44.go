package crypto

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strings"
	"sync"

	"github.com/aptos-labs/aptos-go-sdk/bcs"
	"github.com/aptos-labs/aptos-go-sdk/internal/util"
	"github.com/cloudflare/circl/sign/mldsa/mldsa44"
)

// ML-DSA-44 (FIPS 204) sizes.
const (
	// MlDsa44PublicKeyLength is the FIPS 204 pkEncode length in bytes (1,312).
	MlDsa44PublicKeyLength = mldsa44.PublicKeySize
	// MlDsa44PrivateKeyLength is the serialized private key length in bytes:
	// the 32-byte FIPS 204 key generation seed ξ. Expanded 2,560-byte secret
	// keys are never serialized.
	MlDsa44PrivateKeyLength = mldsa44.SeedSize
	// MlDsa44SignatureLength is the FIPS 204 sigEncode length in bytes (2,420).
	MlDsa44SignatureLength = mldsa44.SignatureSize
)

// Aliases using the shorter names used by the v2 module.
const (
	MlDsa44PublicKeySize  = MlDsa44PublicKeyLength
	MlDsa44PrivateKeySize = MlDsa44PrivateKeyLength
	MlDsa44SignatureSize  = MlDsa44SignatureLength
)

// AIP-80 prefixes for ML-DSA-44 public keys and signatures. The private key
// prefix is registered in [AIP80Prefixes] under [PrivateKeyVariantMlDsa44].
const (
	MlDsa44PublicKeyAIP80Prefix = "ml-dsa-44-pub-"
	MlDsa44SignatureAIP80Prefix = "ml-dsa-44-sig-"
)

// region MlDsa44PrivateKey

// MlDsa44PrivateKey is an ML-DSA-44 (FIPS 204) post-quantum private key. Like
// [Secp256k1PrivateKey] and [SlhDsaSha2128sPrivateKey], it cannot stand on its
// own: wrap it with [NewSingleSigner] to sign transactions.
//
// Its serialized form ([MlDsa44PrivateKey.Bytes]) is the 32-byte FIPS 204 key
// generation seed ξ; the expanded 2,560-byte secret key is derived on load and
// never serialized.
//
// Implements:
//   - [MessageSigner]
//   - [CryptoMaterial]
//
// The SDK's methods guard Inner with a mutex, so Clear / FromBytes are race-free
// against SignMessage / Bytes / PublicKey. Do not read or write Inner directly
// while the key is in concurrent use, and do not copy the key by value.
type MlDsa44PrivateKey struct {
	Inner *mldsa44.PrivateKey // Inner is the underlying FIPS 204 private key

	// pub caches an unpacked public key whose matrix A does not alias Inner.A,
	// so Clear() zeroing Inner cannot corrupt or race with returned public keys.
	pub *mldsa44.PublicKey

	// mu guards Inner and pub against concurrent Clear/FromBytes while signing or reading.
	mu sync.RWMutex
}

// GenerateMlDsa44PrivateKey generates a random [MlDsa44PrivateKey].
// An optional [io.Reader] may be supplied as the randomness source; it must
// provide at least 32 bytes for the FIPS 204 seed ξ.
func GenerateMlDsa44PrivateKey(randomness ...io.Reader) (*MlDsa44PrivateKey, error) {
	r := rand.Reader
	if len(randomness) > 0 && randomness[0] != nil {
		r = randomness[0]
	}
	var seed [MlDsa44PrivateKeyLength]byte
	defer clear(seed[:])
	if _, err := io.ReadFull(r, seed[:]); err != nil {
		return nil, fmt.Errorf("failed to generate ML-DSA-44 key: %w", err)
	}
	pk, sk, err := mlDsa44KeyPairFromSeed(seed[:])
	if err != nil {
		return nil, err
	}
	return &MlDsa44PrivateKey{Inner: sk, pub: pk}, nil
}

// NewMlDsa44PrivateKeyFromSeed creates a key from its 32-byte FIPS 204 seed ξ.
func NewMlDsa44PrivateKeyFromSeed(seed []byte) (*MlDsa44PrivateKey, error) {
	key := &MlDsa44PrivateKey{}
	if err := key.FromBytes(seed); err != nil {
		return nil, err
	}
	return key, nil
}

func mlDsa44KeyPairFromSeed(seedBytes []byte) (*mldsa44.PublicKey, *mldsa44.PrivateKey, error) {
	if len(seedBytes) != MlDsa44PrivateKeyLength {
		return nil, nil, fmt.Errorf("invalid ML-DSA-44 private key size %d, expected %d", len(seedBytes), MlDsa44PrivateKeyLength)
	}
	var seed [mldsa44.SeedSize]byte
	copy(seed[:], seedBytes)
	defer clear(seed[:])

	rawPk, sk := mldsa44.NewKeyFromSeed(&seed)
	return cloneIndependentMlDsa44PublicKey(rawPk), sk, nil
}

// cloneIndependentMlDsa44PublicKey unpacks a fresh mldsa44.PublicKey from rawPk
// so its internal matrix pointer A does not alias sk.A (circl's NewKeyFromSeed
// and PrivateKey.Public both point pk.A at &sk.A).
func cloneIndependentMlDsa44PublicKey(rawPk *mldsa44.PublicKey) *mldsa44.PublicKey {
	var packed [MlDsa44PublicKeyLength]byte
	rawPk.Pack(&packed)
	indep := &mldsa44.PublicKey{}
	indep.Unpack(&packed)
	return indep
}

// isInitializedLocked must be called with key.mu held (read or write).
func (key *MlDsa44PrivateKey) isInitializedLocked() bool {
	if key.Inner == nil {
		return false
	}
	seed := key.Inner.Seed()
	defer clear(seed)
	return len(seed) == MlDsa44PrivateKeyLength
}

// region MlDsa44PrivateKey MessageSigner implementation

// SignMessage signs a message using hedged (randomized) FIPS 204 ML-DSA-44
// signing with empty context and returns the raw [MlDsa44Signature].
//
// Implements:
//   - [MessageSigner]
func (key *MlDsa44PrivateKey) SignMessage(msg []byte) (Signature, error) {
	if key == nil {
		return nil, errors.New("ML-DSA-44 private key is not initialized")
	}
	key.mu.RLock()
	defer key.mu.RUnlock()
	if !key.isInitializedLocked() {
		return nil, errors.New("ML-DSA-44 private key is not initialized")
	}
	sig := &MlDsa44Signature{}
	if err := mldsa44.SignTo(key.Inner, msg, nil, true, sig.Inner[:]); err != nil {
		return nil, fmt.Errorf("ML-DSA-44 signing failed: %w", err)
	}
	return sig, nil
}

// signMessageDeterministic produces a deterministic FIPS 204 ML-DSA-44
// signature (randomized = false, empty context) for test vector verification.
func (key *MlDsa44PrivateKey) signMessageDeterministic(msg []byte) (*MlDsa44Signature, error) {
	if key == nil {
		return nil, errors.New("ML-DSA-44 private key is not initialized")
	}
	key.mu.RLock()
	defer key.mu.RUnlock()
	if !key.isInitializedLocked() {
		return nil, errors.New("ML-DSA-44 private key is not initialized")
	}
	sig := &MlDsa44Signature{}
	if err := mldsa44.SignTo(key.Inner, msg, nil, false, sig.Inner[:]); err != nil {
		return nil, fmt.Errorf("ML-DSA-44 deterministic signing failed: %w", err)
	}
	return sig, nil
}

// EmptySignature creates a 2,420-zero-byte dummy signature for transaction simulation.
//
// Implements:
//   - [MessageSigner]
func (key *MlDsa44PrivateKey) EmptySignature() Signature {
	return &MlDsa44Signature{}
}

// VerifyingKey returns the [MlDsa44PublicKey] associated with the private key.
//
// Implements:
//   - [MessageSigner]
func (key *MlDsa44PrivateKey) VerifyingKey() VerifyingKey {
	return key.PublicKey()
}

// PublicKey returns the [MlDsa44PublicKey] associated with the private key.
func (key *MlDsa44PrivateKey) PublicKey() *MlDsa44PublicKey {
	if key == nil {
		return &MlDsa44PublicKey{}
	}
	key.mu.RLock()
	defer key.mu.RUnlock()
	if !key.isInitializedLocked() {
		return &MlDsa44PublicKey{}
	}
	if key.pub != nil {
		return &MlDsa44PublicKey{Inner: key.pub}
	}
	rawPk, ok := key.Inner.Public().(*mldsa44.PublicKey)
	if !ok {
		return &MlDsa44PublicKey{}
	}
	return &MlDsa44PublicKey{Inner: cloneIndependentMlDsa44PublicKey(rawPk)}
}

// endregion

// region MlDsa44PrivateKey CryptoMaterial implementation

// Bytes returns the 32-byte FIPS 204 seed ξ, or nil if uninitialized.
//
// Implements:
//   - [CryptoMaterial]
func (key *MlDsa44PrivateKey) Bytes() []byte {
	if key == nil {
		return nil
	}
	key.mu.RLock()
	defer key.mu.RUnlock()
	if !key.isInitializedLocked() {
		return nil
	}
	return key.Inner.Seed()
}

// FromBytes sets the private key from its 32-byte FIPS 204 seed ξ.
// Expanded 2,560-byte secret keys and all other lengths are rejected.
//
// Implements:
//   - [CryptoMaterial]
func (key *MlDsa44PrivateKey) FromBytes(input []byte) error {
	if key == nil {
		return errors.New("ML-DSA-44 private key receiver is nil")
	}
	parsed, err := ParsePrivateKey(input, PrivateKeyVariantMlDsa44, false)
	if err != nil {
		return err
	}
	pk, sk, err := mlDsa44KeyPairFromSeed(parsed)
	if err != nil {
		return err
	}
	key.mu.Lock()
	defer key.mu.Unlock()
	if key.Inner != nil {
		*key.Inner = mldsa44.PrivateKey{}
	}
	key.Inner = sk
	key.pub = pk
	return nil
}

// ToHex returns the hex string representation of the private key seed, with a leading 0x.
//
// Implements:
//   - [CryptoMaterial]
func (key *MlDsa44PrivateKey) ToHex() string {
	raw := key.Bytes()
	defer clear(raw)
	return util.BytesToHex(raw)
}

// FromHex sets the private key from a hex string, with or without a leading 0x,
// or an AIP-80 string ("ml-dsa-44-priv-0x...").
//
// Implements:
//   - [CryptoMaterial]
func (key *MlDsa44PrivateKey) FromHex(hexStr string) error {
	parsed, err := ParsePrivateKey(hexStr, PrivateKeyVariantMlDsa44)
	defer clear(parsed)
	if err != nil {
		return err
	}
	return key.FromBytes(parsed)
}

// ToAIP80 formats the private key as an AIP-80 compliant string ("ml-dsa-44-priv-0x...").
func (key *MlDsa44PrivateKey) ToAIP80() (string, error) {
	raw := key.Bytes()
	defer clear(raw)
	if raw == nil {
		return "", errors.New("ML-DSA-44 private key is not initialized")
	}
	return FormatPrivateKey(util.BytesToHex(raw), PrivateKeyVariantMlDsa44)
}

// String returns a redacted string representation of the private key.
func (key *MlDsa44PrivateKey) String() string {
	return "<redacted MlDsa44PrivateKey>"
}

// GoString returns the same redacted representation as String, so that %#v
// does not print the private key material.
func (key *MlDsa44PrivateKey) GoString() string {
	return key.String()
}

// Format implements [fmt.Formatter] so that every formatting verb (%v, %+v,
// %#v, %s, %x, ...) prints the redacted representation.
func (key *MlDsa44PrivateKey) Format(f fmt.State, _ rune) {
	_, _ = io.WriteString(f, key.String())
}

// Clear zeros out the private key material from memory.
func (key *MlDsa44PrivateKey) Clear() {
	if key == nil {
		return
	}
	key.mu.Lock()
	defer key.mu.Unlock()
	if key.Inner != nil {
		*key.Inner = mldsa44.PrivateKey{}
		key.Inner = nil
	}
	key.pub = nil
}

// endregion
// endregion

// region MlDsa44PublicKey

// MlDsa44PublicKey is the 1,312-byte public key for [MlDsa44PrivateKey].
// On its own its authentication key is the SingleKey authentication key of
// its [AnyPublicKey] form, matching how it is used on-chain.
//
// Implements:
//   - [VerifyingKey]
//   - [PublicKey]
//   - [CryptoMaterial]
//   - [bcs.Marshaler]
//   - [bcs.Unmarshaler]
//   - [bcs.Struct]
type MlDsa44PublicKey struct {
	Inner *mldsa44.PublicKey // Inner is the underlying FIPS 204 public key
}

func (key *MlDsa44PublicKey) isInitialized() bool {
	if key == nil || key.Inner == nil {
		return false
	}
	// A zero-value &mldsa44.PublicKey{} has a nil internal matrix pointer A,
	// which would panic inside mldsa44.Verify if not caught here.
	if f := reflect.ValueOf(key.Inner).Elem().FieldByName("A"); f.IsValid() && f.Kind() == reflect.Pointer {
		return !f.IsNil()
	}
	return true
}

// Verify verifies a message with the public key and [Signature].
// Returns false if the signature is not an [MlDsa44Signature], the key is
// uninitialized, or verification fails.
//
// Implements:
//   - [VerifyingKey]
func (key *MlDsa44PublicKey) Verify(msg []byte, sig Signature) bool {
	if !key.isInitialized() {
		return false
	}
	switch sig := sig.(type) {
	case *MlDsa44Signature:
		if sig == nil {
			return false
		}
		return mldsa44.Verify(key.Inner, msg, nil, sig.Inner[:])
	default:
		return false
	}
}

// AuthKey returns the [AuthenticationKey] for this key as a SingleKey account:
// SHA3-256(BCS(AnyPublicKey) || SingleKeyScheme).
//
// Implements:
//   - [PublicKey]
func (key *MlDsa44PublicKey) AuthKey() *AuthenticationKey {
	return key.ToAnyPublicKey().AuthKey()
}

// Scheme returns [SingleKeyScheme], as ML-DSA-44 keys are only used via SingleKey.
//
// Implements:
//   - [PublicKey]
func (key *MlDsa44PublicKey) Scheme() uint8 {
	return SingleKeyScheme
}

// ToAnyPublicKey converts the public key to its [AnyPublicKey] form (variant 6).
func (key *MlDsa44PublicKey) ToAnyPublicKey() *AnyPublicKey {
	return &AnyPublicKey{Variant: AnyPublicKeyVariantMlDsa44, PubKey: key}
}

// Bytes returns the raw 1,312-byte public key, or nil if uninitialized.
//
// Implements:
//   - [CryptoMaterial]
func (key *MlDsa44PublicKey) Bytes() []byte {
	if !key.isInitialized() {
		return nil
	}
	return key.Inner.Bytes()
}

// FromBytes sets the public key from raw 1,312-byte FIPS 204 pkEncode bytes.
//
// Implements:
//   - [CryptoMaterial]
func (key *MlDsa44PublicKey) FromBytes(input []byte) error {
	if key == nil {
		return errors.New("ML-DSA-44 public key receiver is nil")
	}
	if len(input) != MlDsa44PublicKeyLength {
		return fmt.Errorf("invalid ML-DSA-44 public key size %d, expected %d", len(input), MlDsa44PublicKeyLength)
	}
	pk := &mldsa44.PublicKey{}
	if err := pk.UnmarshalBinary(input); err != nil {
		return fmt.Errorf("failed to parse ML-DSA-44 public key: %w", err)
	}
	key.Inner = pk
	return nil
}

// ToHex returns the hex string representation of the public key, with a leading 0x.
//
// Implements:
//   - [CryptoMaterial]
func (key *MlDsa44PublicKey) ToHex() string {
	return util.BytesToHex(key.Bytes())
}

// ToAIP80 formats the public key as an AIP-80 compliant string ("ml-dsa-44-pub-0x...").
func (key *MlDsa44PublicKey) ToAIP80() (string, error) {
	if !key.isInitialized() {
		return "", errors.New("ML-DSA-44 public key is not initialized")
	}
	return MlDsa44PublicKeyAIP80Prefix + key.ToHex(), nil
}

// FromHex sets the public key from a hex string, with or without a leading 0x,
// or an AIP-80 string ("ml-dsa-44-pub-0x...").
//
// Implements:
//   - [CryptoMaterial]
func (key *MlDsa44PublicKey) FromHex(hexStr string) error {
	parsed, err := util.ParseHex(strings.TrimPrefix(hexStr, MlDsa44PublicKeyAIP80Prefix))
	if err != nil {
		return err
	}
	return key.FromBytes(parsed)
}

// MarshalBCS serializes the public key to BCS bytes (ULEB128 length + 1,312 raw bytes).
//
// Implements:
//   - [bcs.Marshaler]
func (key *MlDsa44PublicKey) MarshalBCS(ser *bcs.Serializer) {
	if !key.isInitialized() {
		ser.SetError(errors.New("ML-DSA-44 public key is not initialized"))
		return
	}
	ser.WriteBytes(key.Bytes())
}

// UnmarshalBCS deserializes the public key from BCS bytes.
//
// Implements:
//   - [bcs.Unmarshaler]
func (key *MlDsa44PublicKey) UnmarshalBCS(des *bcs.Deserializer) {
	kb := des.ReadBoundedBytes(MlDsa44PublicKeyLength, MlDsa44PublicKeyLength)
	if des.Error() != nil {
		return
	}
	if err := key.FromBytes(kb); err != nil {
		des.SetError(err)
	}
}

// endregion

// region MlDsa44Signature

// MlDsa44Signature is an ML-DSA-44 (FIPS 204) signature (2,420 bytes).
//
// Implements:
//   - [Signature]
//   - [CryptoMaterial]
//   - [bcs.Marshaler]
//   - [bcs.Unmarshaler]
//   - [bcs.Struct]
type MlDsa44Signature struct {
	Inner [MlDsa44SignatureLength]byte // Inner is the raw FIPS 204 signature
}

// ToAnySignature converts the signature to its [AnySignature] form (variant 5).
func (s *MlDsa44Signature) ToAnySignature() *AnySignature {
	return &AnySignature{Variant: AnySignatureVariantMlDsa44, Signature: s}
}

// Bytes returns the raw bytes of the signature.
//
// Implements:
//   - [CryptoMaterial]
func (s *MlDsa44Signature) Bytes() []byte {
	if s == nil {
		return nil
	}
	return s.Inner[:]
}

// FromBytes sets the signature from raw 2,420-byte FIPS 204 sigEncode bytes.
//
// Implements:
//   - [CryptoMaterial]
func (s *MlDsa44Signature) FromBytes(input []byte) error {
	if s == nil {
		return errors.New("ML-DSA-44 signature receiver is nil")
	}
	if len(input) != MlDsa44SignatureLength {
		return fmt.Errorf("invalid ML-DSA-44 signature size %d, expected %d", len(input), MlDsa44SignatureLength)
	}
	copy(s.Inner[:], input)
	return nil
}

// ToHex returns the hex string representation of the signature, with a leading 0x.
//
// Implements:
//   - [CryptoMaterial]
func (s *MlDsa44Signature) ToHex() string {
	return util.BytesToHex(s.Bytes())
}

// ToAIP80 formats the signature as an AIP-80 compliant string ("ml-dsa-44-sig-0x...").
func (s *MlDsa44Signature) ToAIP80() (string, error) {
	if s == nil {
		return "", errors.New("ML-DSA-44 signature is nil")
	}
	return MlDsa44SignatureAIP80Prefix + s.ToHex(), nil
}

// FromHex sets the signature from a hex string, with or without a leading 0x,
// or an AIP-80 string ("ml-dsa-44-sig-0x...").
//
// Implements:
//   - [CryptoMaterial]
func (s *MlDsa44Signature) FromHex(hexStr string) error {
	parsed, err := util.ParseHex(strings.TrimPrefix(hexStr, MlDsa44SignatureAIP80Prefix))
	if err != nil {
		return err
	}
	return s.FromBytes(parsed)
}

// MarshalBCS serializes the signature to BCS bytes (ULEB128 length + 2,420 raw bytes).
//
// Implements:
//   - [bcs.Marshaler]
func (s *MlDsa44Signature) MarshalBCS(ser *bcs.Serializer) {
	if s == nil {
		ser.SetError(errors.New("ML-DSA-44 signature is nil"))
		return
	}
	ser.WriteBytes(s.Bytes())
}

// UnmarshalBCS deserializes the signature from BCS bytes.
//
// Implements:
//   - [bcs.Unmarshaler]
func (s *MlDsa44Signature) UnmarshalBCS(des *bcs.Deserializer) {
	b := des.ReadBoundedBytes(MlDsa44SignatureLength, MlDsa44SignatureLength)
	if des.Error() != nil {
		return
	}
	if err := s.FromBytes(b); err != nil {
		des.SetError(err)
	}
}

// endregion

// region MlDsa44Authenticator

// MlDsa44Authenticator pairs an [MlDsa44PublicKey] with an [MlDsa44Signature].
// On-chain this pair is carried by [SingleKeyAuthenticator] via [AnyPublicKey]
// / [AnySignature]; this type is provided for direct verification, mirroring
// [Secp256k1Authenticator] and [SlhDsaSha2128sAuthenticator].
//
// Implements:
//   - [AccountAuthenticatorImpl]
//   - [bcs.Marshaler]
//   - [bcs.Unmarshaler]
//   - [bcs.Struct]
type MlDsa44Authenticator struct {
	PubKey *MlDsa44PublicKey // PubKey is the public key
	Sig    *MlDsa44Signature // Sig is the signature
}

// PublicKey returns the public key of the authenticator.
//
// Implements:
//   - [AccountAuthenticatorImpl]
func (ea *MlDsa44Authenticator) PublicKey() PublicKey {
	return ea.PubKey
}

// Signature returns the signature of the authenticator.
//
// Implements:
//   - [AccountAuthenticatorImpl]
func (ea *MlDsa44Authenticator) Signature() Signature {
	return ea.Sig
}

// Verify returns true if the authenticator can be cryptographically verified.
//
// Implements:
//   - [AccountAuthenticatorImpl]
func (ea *MlDsa44Authenticator) Verify(msg []byte) bool {
	if ea == nil || ea.PubKey == nil || ea.Sig == nil {
		return false
	}
	return ea.PubKey.Verify(msg, ea.Sig)
}

// MarshalBCS serializes the authenticator to BCS bytes.
//
// Implements:
//   - [bcs.Marshaler]
func (ea *MlDsa44Authenticator) MarshalBCS(ser *bcs.Serializer) {
	if ea == nil || ea.PubKey == nil || ea.Sig == nil {
		ser.SetError(errors.New("ML-DSA-44 authenticator is not initialized"))
		return
	}
	ser.Struct(ea.PubKey)
	ser.Struct(ea.Sig)
}

// UnmarshalBCS deserializes the authenticator from BCS bytes.
//
// Implements:
//   - [bcs.Unmarshaler]
func (ea *MlDsa44Authenticator) UnmarshalBCS(des *bcs.Deserializer) {
	ea.PubKey = &MlDsa44PublicKey{}
	des.Struct(ea.PubKey)
	if des.Error() != nil {
		return
	}
	ea.Sig = &MlDsa44Signature{}
	des.Struct(ea.Sig)
}

// endregion

var (
	_ MessageSigner            = (*MlDsa44PrivateKey)(nil)
	_ CryptoMaterial           = (*MlDsa44PrivateKey)(nil)
	_ VerifyingKey             = (*MlDsa44PublicKey)(nil)
	_ PublicKey                = (*MlDsa44PublicKey)(nil)
	_ CryptoMaterial           = (*MlDsa44PublicKey)(nil)
	_ bcs.Struct               = (*MlDsa44PublicKey)(nil)
	_ Signature                = (*MlDsa44Signature)(nil)
	_ CryptoMaterial           = (*MlDsa44Signature)(nil)
	_ bcs.Struct               = (*MlDsa44Signature)(nil)
	_ AccountAuthenticatorImpl = (*MlDsa44Authenticator)(nil)
	_ bcs.Struct               = (*MlDsa44Authenticator)(nil)
)
