package crypto

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strings"
	"sync"

	"github.com/aptos-labs/aptos-go-sdk/v2/internal/bcs"
	"github.com/aptos-labs/aptos-go-sdk/v2/internal/util"
	"github.com/cloudflare/circl/sign/mldsa/mldsa44"
)

// ML-DSA-44 key and signature sizes per FIPS 204.
const (
	// MlDsa44PublicKeySize is the FIPS 204 pkEncode length in bytes (1,312).
	MlDsa44PublicKeySize = mldsa44.PublicKeySize
	// MlDsa44PrivateKeySize is the serialized private key length in bytes:
	// the 32-byte FIPS 204 key generation seed ξ. Expanded 2,560-byte secret
	// keys are never serialized.
	MlDsa44PrivateKeySize = mldsa44.SeedSize
	// MlDsa44SignatureSize is the FIPS 204 sigEncode length in bytes (2,420).
	MlDsa44SignatureSize = mldsa44.SignatureSize
)

// AIP-80 prefixes for ML-DSA-44 public keys and signatures. The private key
// prefix is registered in [AIP80Prefixes] under [PrivateKeyVariantMlDsa44].
const (
	MlDsa44PublicKeyAIP80Prefix = "ml-dsa-44-pub-"
	MlDsa44SignatureAIP80Prefix = "ml-dsa-44-sig-"
)

// MlDsa44PrivateKey is an ML-DSA-44 (FIPS 204) post-quantum private key.
//
// Note: MlDsa44PrivateKey must be wrapped with [SingleSigner] to implement [Signer].
//
// MlDsa44PrivateKey is safe for concurrent use through its methods: signing and
// reads take a read lock, while [MlDsa44PrivateKey.FromBytes] and
// [MlDsa44PrivateKey.Clear] take the write lock. Inner must not be mutated
// directly while other goroutines use the key.
//
// Implements:
//   - [MessageSigner]
//   - [CryptoMaterial]
type MlDsa44PrivateKey struct {
	Inner *mldsa44.PrivateKey

	// pub caches an unpacked public key whose matrix A does not alias Inner.A,
	// so Clear() zeroing Inner cannot corrupt or race with returned public keys.
	pub *mldsa44.PublicKey

	// mu guards Inner and pub against concurrent Clear/FromBytes while signing or reading.
	mu sync.RWMutex
}

// GenerateMlDsa44PrivateKey generates a new random ML-DSA-44 key pair.
//
// An optional [io.Reader] can be provided for deterministic key generation
// (useful for testing); it must provide at least 32 bytes for the FIPS 204 seed ξ.
func GenerateMlDsa44PrivateKey(randReader ...io.Reader) (*MlDsa44PrivateKey, error) {
	r := rand.Reader
	if len(randReader) > 0 && randReader[0] != nil {
		r = randReader[0]
	}

	var seed [MlDsa44PrivateKeySize]byte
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
	if len(seedBytes) != MlDsa44PrivateKeySize {
		return nil, nil, fmt.Errorf("ML-DSA-44 private key must be %d bytes, got %d", MlDsa44PrivateKeySize, len(seedBytes))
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
	var packed [MlDsa44PublicKeySize]byte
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
	return len(seed) == MlDsa44PrivateKeySize
}

// SignMessage signs a message using hedged (randomized) FIPS 204 ML-DSA-44
// signing with empty context and returns the raw signature.
//
// Implements [MessageSigner].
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

// EmptySignature returns a 2,420-zero-byte dummy signature for transaction simulation.
//
// Implements [MessageSigner].
func (key *MlDsa44PrivateKey) EmptySignature() Signature {
	return &MlDsa44Signature{}
}

// VerifyingKey returns the public key for verification.
//
// Implements [MessageSigner].
func (key *MlDsa44PrivateKey) VerifyingKey() VerifyingKey {
	return key.PublicKey()
}

// PublicKey returns the ML-DSA-44 public key associated with this private key.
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

// Bytes returns the 32-byte FIPS 204 seed ξ, or nil if uninitialized.
//
// Implements [CryptoMaterial].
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

// FromBytes loads the private key from its 32-byte FIPS 204 seed ξ.
// Expanded 2,560-byte secret keys and all other lengths are rejected.
//
// Implements [CryptoMaterial].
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

// ToHex returns the hex representation with "0x" prefix.
//
// Implements [CryptoMaterial].
func (key *MlDsa44PrivateKey) ToHex() string {
	raw := key.Bytes()
	defer clear(raw)
	return util.BytesToHex(raw)
}

// FromHex parses a hex string or AIP-80 string ("ml-dsa-44-priv-0x...") into the private key.
//
// Implements [CryptoMaterial].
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

// String returns a redacted representation to prevent accidental logging.
func (key *MlDsa44PrivateKey) String() string {
	return "<MlDsa44PrivateKey:REDACTED>"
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

// MlDsa44PublicKey is a 1,312-byte ML-DSA-44 public key for signature verification.
//
// Implements:
//   - [VerifyingKey]
//   - [PublicKey]
//   - [CryptoMaterial]
//   - [bcs.Struct]
type MlDsa44PublicKey struct {
	Inner *mldsa44.PublicKey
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

// Verify verifies a signature against a message.
//
// Implements [VerifyingKey].
func (key *MlDsa44PublicKey) Verify(msg []byte, sig Signature) bool {
	if !key.isInitialized() {
		return false
	}
	mlDsaSig, ok := sig.(*MlDsa44Signature)
	if !ok || mlDsaSig == nil {
		return false
	}
	return mldsa44.Verify(key.Inner, msg, nil, mlDsaSig.Inner[:])
}

// AuthKey returns the AuthenticationKey for this public key.
//
// For ML-DSA-44 keys used with SingleKey, the authentication key is derived
// from the BCS-serialized AnyPublicKey with the SingleKeyScheme.
//
// Implements [PublicKey].
func (key *MlDsa44PublicKey) AuthKey() *AuthenticationKey {
	out := &AuthenticationKey{}
	out.FromPublicKey(key)
	return out
}

// Scheme returns SingleKeyScheme since ML-DSA-44 is only used with SingleKey.
//
// Implements [PublicKey].
func (key *MlDsa44PublicKey) Scheme() uint8 {
	return SingleKeyScheme
}

// Bytes returns the raw 1,312-byte public key, or nil if uninitialized.
//
// Implements [CryptoMaterial].
func (key *MlDsa44PublicKey) Bytes() []byte {
	if !key.isInitialized() {
		return nil
	}
	return key.Inner.Bytes()
}

// FromBytes loads the public key from 1,312 raw FIPS 204 pkEncode bytes.
//
// Implements [CryptoMaterial].
func (key *MlDsa44PublicKey) FromBytes(input []byte) error {
	if key == nil {
		return errors.New("ML-DSA-44 public key receiver is nil")
	}
	if len(input) != MlDsa44PublicKeySize {
		return fmt.Errorf("ML-DSA-44 public key must be %d bytes, got %d", MlDsa44PublicKeySize, len(input))
	}

	pk := &mldsa44.PublicKey{}
	if err := pk.UnmarshalBinary(input); err != nil {
		return fmt.Errorf("failed to parse ML-DSA-44 public key: %w", err)
	}
	key.Inner = pk
	return nil
}

// ToHex returns the hex representation with "0x" prefix.
//
// Implements [CryptoMaterial].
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

// FromHex parses a hex string or AIP-80 string ("ml-dsa-44-pub-0x...") into the public key.
//
// Implements [CryptoMaterial].
func (key *MlDsa44PublicKey) FromHex(hexStr string) error {
	parsed, err := util.ParseHex(strings.TrimPrefix(hexStr, MlDsa44PublicKeyAIP80Prefix))
	if err != nil {
		return err
	}
	return key.FromBytes(parsed)
}

// MarshalBCS serializes the public key to BCS.
//
// Implements [bcs.Marshaler].
func (key *MlDsa44PublicKey) MarshalBCS(ser *bcs.Serializer) {
	if !key.isInitialized() {
		ser.SetError(errors.New("ML-DSA-44 public key is not initialized"))
		return
	}
	ser.WriteBytes(key.Bytes())
}

// UnmarshalBCS deserializes the public key from BCS.
//
// Implements [bcs.Unmarshaler].
func (key *MlDsa44PublicKey) UnmarshalBCS(des *bcs.Deserializer) {
	kb := des.ReadBoundedBytes(MlDsa44PublicKeySize, MlDsa44PublicKeySize)
	if des.Error() != nil {
		return
	}
	if err := key.FromBytes(kb); err != nil {
		des.SetError(err)
	}
}

// MlDsa44Signature is a 2,420-byte ML-DSA-44 (FIPS 204) signature.
//
// Implements:
//   - [Signature]
//   - [CryptoMaterial]
//   - [bcs.Struct]
type MlDsa44Signature struct {
	Inner [MlDsa44SignatureSize]byte
}

// Bytes returns the raw signature bytes.
//
// Implements [CryptoMaterial].
func (s *MlDsa44Signature) Bytes() []byte {
	if s == nil {
		return nil
	}
	return s.Inner[:]
}

// FromBytes loads the signature from 2,420 raw FIPS 204 sigEncode bytes.
//
// Implements [CryptoMaterial].
func (s *MlDsa44Signature) FromBytes(input []byte) error {
	if s == nil {
		return errors.New("ML-DSA-44 signature receiver is nil")
	}
	if len(input) != MlDsa44SignatureSize {
		return fmt.Errorf("ML-DSA-44 signature must be %d bytes, got %d", MlDsa44SignatureSize, len(input))
	}
	copy(s.Inner[:], input)
	return nil
}

// ToHex returns the hex representation with "0x" prefix.
//
// Implements [CryptoMaterial].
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

// FromHex parses a hex string or AIP-80 string ("ml-dsa-44-sig-0x...") into the signature.
//
// Implements [CryptoMaterial].
func (s *MlDsa44Signature) FromHex(hexStr string) error {
	parsed, err := util.ParseHex(strings.TrimPrefix(hexStr, MlDsa44SignatureAIP80Prefix))
	if err != nil {
		return err
	}
	return s.FromBytes(parsed)
}

// MarshalBCS serializes the signature to BCS.
//
// Implements [bcs.Marshaler].
func (s *MlDsa44Signature) MarshalBCS(ser *bcs.Serializer) {
	if s == nil {
		ser.SetError(errors.New("ML-DSA-44 signature is nil"))
		return
	}
	ser.WriteBytes(s.Bytes())
}

// UnmarshalBCS deserializes the signature from BCS.
//
// Implements [bcs.Unmarshaler].
func (s *MlDsa44Signature) UnmarshalBCS(des *bcs.Deserializer) {
	b := des.ReadBoundedBytes(MlDsa44SignatureSize, MlDsa44SignatureSize)
	if des.Error() != nil {
		return
	}
	if err := s.FromBytes(b); err != nil {
		des.SetError(err)
	}
}

// MlDsa44Authenticator combines an ML-DSA-44 public key and signature for verification.
//
// Implements:
//   - [AccountAuthenticatorImpl]
//   - [bcs.Struct]
type MlDsa44Authenticator struct {
	PubKey *MlDsa44PublicKey
	Sig    *MlDsa44Signature
}

// PublicKey returns the public key.
//
// Implements [AccountAuthenticatorImpl].
func (auth *MlDsa44Authenticator) PublicKey() PublicKey {
	return auth.PubKey
}

// Signature returns the signature.
//
// Implements [AccountAuthenticatorImpl].
func (auth *MlDsa44Authenticator) Signature() Signature {
	return auth.Sig
}

// Verify returns true if the signature is valid for the message.
//
// Implements [AccountAuthenticatorImpl].
func (auth *MlDsa44Authenticator) Verify(msg []byte) bool {
	if auth == nil || auth.PubKey == nil || auth.Sig == nil {
		return false
	}
	return auth.PubKey.Verify(msg, auth.Sig)
}

// MarshalBCS serializes the authenticator to BCS.
//
// Implements [bcs.Marshaler].
func (auth *MlDsa44Authenticator) MarshalBCS(ser *bcs.Serializer) {
	if auth == nil || auth.PubKey == nil || auth.Sig == nil {
		ser.SetError(errors.New("ML-DSA-44 authenticator is not initialized"))
		return
	}
	ser.Struct(auth.PubKey)
	ser.Struct(auth.Sig)
}

// UnmarshalBCS deserializes the authenticator from BCS.
//
// Implements [bcs.Unmarshaler].
func (auth *MlDsa44Authenticator) UnmarshalBCS(des *bcs.Deserializer) {
	auth.PubKey = &MlDsa44PublicKey{}
	des.Struct(auth.PubKey)
	if des.Error() != nil {
		return
	}
	auth.Sig = &MlDsa44Signature{}
	des.Struct(auth.Sig)
}

// ToAnyPublicKey converts the ML-DSA-44 public key to an AnyPublicKey (variant 6).
func (key *MlDsa44PublicKey) ToAnyPublicKey() *AnyPublicKey {
	return &AnyPublicKey{
		Variant: AnyPublicKeyVariantMlDsa44,
		PubKey:  key,
	}
}

// ToAnySignature converts the ML-DSA-44 signature to an AnySignature (variant 5).
func (s *MlDsa44Signature) ToAnySignature() *AnySignature {
	return &AnySignature{
		Variant:   AnySignatureVariantMlDsa44,
		Signature: s,
	}
}

// NewMlDsa44SingleSigner creates a SingleSigner wrapping an ML-DSA-44 private key.
func NewMlDsa44SingleSigner(key *MlDsa44PrivateKey) *SingleSigner {
	return NewSingleSigner(key)
}

// Compile-time interface checks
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
