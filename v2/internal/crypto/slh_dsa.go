package crypto

import (
	"bytes"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"reflect"
	"sync"
	"unsafe"

	"github.com/aptos-labs/aptos-go-sdk/v2/internal/bcs"
	"github.com/aptos-labs/aptos-go-sdk/v2/internal/util"
	"github.com/cloudflare/circl/sign/slhdsa"
)

// SLH-DSA-SHA2-128s key and signature sizes per FIPS 205 and AIP-137.
const (
	SlhDsaPublicKeySize = 32
	// SlhDsaPrivateKeySize is the 48-byte serialized private key length matching v1
	// and the other Aptos SDKs: SK seed (16) || PRF seed (16) || PK seed (16).
	SlhDsaPrivateKeySize = 48
	// SlhDsaSecretKeySize is the full 64-byte FIPS 205 secret key length (seeds + PK root),
	// accepted on import if the PK root matches the root derived from the seeds.
	SlhDsaSecretKeySize = 64
	SlhDsaSignatureSize = 7856
)

// SlhDsaPrivateKey is an SLH-DSA-SHA2-128s private key that can sign transactions.
//
// SLH-DSA (Stateless Hash-Based Digital Signature Algorithm) is a post-quantum
// signature scheme standardized in FIPS 205. The SHA2-128s variant provides
// NIST Level 1 security with smaller signatures (7,856 bytes).
//
// Note: SlhDsaPrivateKey must be wrapped with [SingleSigner] to implement [Signer].
//
// Performance and availability: SLH-DSA-SHA2-128s signing is slow (roughly
// hundreds of milliseconds to a few seconds per signature, depending on the
// hardware) and signatures are 7,856 bytes, so avoid it on latency-sensitive
// paths. On-chain use is gated by the SLH_DSA_SHA2_128S_SIGNATURE feature flag
// (107); transactions are rejected on networks where it is not enabled.
//
// SlhDsaPrivateKey is safe for concurrent use through its methods: signing and
// reads take a read lock, while [SlhDsaPrivateKey.FromBytes] and
// [SlhDsaPrivateKey.Clear] take the write lock. Inner must not be mutated
// directly while other goroutines use the key.
//
// Implements:
//   - [MessageSigner]
//   - [CryptoMaterial]
type SlhDsaPrivateKey struct {
	Inner slhdsa.PrivateKey

	// mu guards Inner against concurrent Clear/FromBytes while signing or reading.
	mu sync.RWMutex
}

// GenerateSlhDsaPrivateKey generates a new random SLH-DSA-SHA2-128s key pair.
//
// An optional [io.Reader] can be provided for deterministic key generation
// (useful for testing).
func GenerateSlhDsaPrivateKey(randReader ...io.Reader) (*SlhDsaPrivateKey, error) {
	var r io.Reader = rand.Reader
	if len(randReader) > 0 {
		r = randReader[0]
	}

	_, priv, err := slhdsa.GenerateKey(r, slhdsa.SHA2_128s)
	if err != nil {
		return nil, fmt.Errorf("failed to generate SLH-DSA key: %w", err)
	}
	return &SlhDsaPrivateKey{Inner: priv}, nil
}

func slhDsaPrivateKeyFromThreeSeeds(threeSeeds []byte) (slhdsa.PrivateKey, error) {
	_, priv, err := slhdsa.GenerateKey(bytes.NewReader(threeSeeds), slhdsa.SHA2_128s)
	if err != nil {
		return slhdsa.PrivateKey{}, fmt.Errorf("failed to derive SLH-DSA key from seeds: %w", err)
	}
	return priv, nil
}

// isInitializedLocked must be called with key.mu held (read or write).
func (key *SlhDsaPrivateKey) isInitializedLocked() bool {
	if key.Inner.ID != slhdsa.SHA2_128s {
		return false
	}
	full, err := key.Inner.MarshalBinary()
	defer clear(full) // full contains the secret seeds; wipe the transient copy
	return err == nil && len(full) == SlhDsaSecretKeySize
}

func zeroByteSliceField(v reflect.Value, name string) {
	f := v.FieldByName(name)
	if !f.IsValid() || f.Kind() != reflect.Slice || f.Type().Elem().Kind() != reflect.Uint8 || !f.CanAddr() {
		return
	}
	//nolint:gosec // circl does not expose a Clear/Zero method on slhdsa.PrivateKey
	s := reflect.NewAt(f.Type(), unsafe.Pointer(f.UnsafeAddr())).Elem().Bytes()
	clear(s)
}

func zeroSlhDsaPrivateKey(k *slhdsa.PrivateKey) {
	v := reflect.ValueOf(k).Elem()
	zeroByteSliceField(v, "seed")
	zeroByteSliceField(v, "prfKey")
	if pub := v.FieldByName("publicKey"); pub.IsValid() && pub.Kind() == reflect.Struct && pub.CanAddr() {
		zeroByteSliceField(pub, "seed")
		zeroByteSliceField(pub, "root")
	}
}

// SignMessage signs a message and returns the raw signature.
//
// Uses deterministic signing for reproducible signatures. Signing is slow
// (roughly hundreds of milliseconds to seconds); see [SlhDsaPrivateKey].
//
// Implements [MessageSigner].
func (key *SlhDsaPrivateKey) SignMessage(msg []byte) (Signature, error) {
	if key == nil {
		return nil, errors.New("SLH-DSA private key is not initialized")
	}
	key.mu.RLock()
	defer key.mu.RUnlock()
	if !key.isInitializedLocked() {
		return nil, errors.New("SLH-DSA private key is not initialized")
	}
	message := slhdsa.NewMessage(msg)
	sigBytes, err := slhdsa.SignDeterministic(&key.Inner, message, nil)
	if err != nil {
		return nil, fmt.Errorf("SLH-DSA signing failed: %w", err)
	}
	sig := &SlhDsaSignature{}
	if err := sig.FromBytes(sigBytes); err != nil {
		return nil, err
	}
	return sig, nil
}

// EmptySignature returns an empty signature for simulation.
//
// Implements [MessageSigner].
func (key *SlhDsaPrivateKey) EmptySignature() Signature {
	return &SlhDsaSignature{}
}

// VerifyingKey returns the public key for verification.
//
// Implements [MessageSigner].
func (key *SlhDsaPrivateKey) VerifyingKey() VerifyingKey {
	if key == nil {
		return &SlhDsaPublicKey{}
	}
	key.mu.RLock()
	defer key.mu.RUnlock()
	if !key.isInitializedLocked() {
		return &SlhDsaPublicKey{}
	}
	pubKey := key.Inner.PublicKey()
	return &SlhDsaPublicKey{Inner: pubKey}
}

// Bytes returns the 48-byte serialized private key (SK seed || PRF seed || PK seed).
//
// Implements [CryptoMaterial].
func (key *SlhDsaPrivateKey) Bytes() []byte {
	if key == nil {
		return nil
	}
	key.mu.RLock()
	defer key.mu.RUnlock()
	if !key.isInitializedLocked() {
		return nil
	}
	full, err := key.Inner.MarshalBinary()
	defer clear(full) // wipe the transient 64-byte secret key copy
	if err != nil || len(full) < SlhDsaPrivateKeySize {
		return nil
	}
	out := make([]byte, SlhDsaPrivateKeySize)
	copy(out, full[:SlhDsaPrivateKeySize])
	return out
}

// FromBytes loads the private key from its 48-byte serialized form (SK seed ||
// PRF seed || PK seed). A 64-byte full FIPS 205 secret key is also accepted if
// its trailing 16-byte PK root matches the root derived from the seeds.
//
// Implements [CryptoMaterial].
func (key *SlhDsaPrivateKey) FromBytes(input []byte) error {
	if key == nil {
		return errors.New("SLH-DSA private key receiver is nil")
	}
	parsed, err := ParsePrivateKey(input, PrivateKeyVariantSlhDsa, false)
	if err != nil {
		return err
	}
	switch len(parsed) {
	case SlhDsaPrivateKeySize:
		priv, err := slhDsaPrivateKeyFromThreeSeeds(parsed)
		if err != nil {
			return err
		}
		key.setInner(priv)
		return nil
	case SlhDsaSecretKeySize:
		priv, err := slhDsaPrivateKeyFromThreeSeeds(parsed[:SlhDsaPrivateKeySize])
		if err != nil {
			return err
		}
		full, err := priv.MarshalBinary()
		defer clear(full) // wipe the transient 64-byte secret key copy
		if err != nil {
			return err
		}
		if !bytes.Equal(full, parsed) {
			return errors.New("invalid SLH-DSA secret key: PK root does not match the seeds")
		}
		key.setInner(priv)
		return nil
	default:
		return fmt.Errorf("SLH-DSA private key must be %d bytes (or %d for a full secret key), got %d", SlhDsaPrivateKeySize, SlhDsaSecretKeySize, len(parsed))
	}
}

// setInner replaces the key material under the write lock.
func (key *SlhDsaPrivateKey) setInner(priv slhdsa.PrivateKey) {
	key.mu.Lock()
	defer key.mu.Unlock()
	key.Inner = priv
}

// ToHex returns the hex representation with "0x" prefix.
//
// Implements [CryptoMaterial].
func (key *SlhDsaPrivateKey) ToHex() string {
	raw := key.Bytes()
	defer clear(raw)
	return util.BytesToHex(raw)
}

// FromHex parses a hex string into the private key.
//
// Implements [CryptoMaterial].
func (key *SlhDsaPrivateKey) FromHex(hexStr string) error {
	parsed, err := ParsePrivateKey(hexStr, PrivateKeyVariantSlhDsa)
	defer clear(parsed) // parsed is a fresh buffer holding the secret seeds
	if err != nil {
		return err
	}
	return key.FromBytes(parsed)
}

// ToAIP80 formats the private key as an AIP-80 compliant string.
func (key *SlhDsaPrivateKey) ToAIP80() (string, error) {
	raw := key.Bytes()
	defer clear(raw)
	if raw == nil {
		return "", errors.New("SLH-DSA private key is not initialized")
	}
	return FormatPrivateKey(util.BytesToHex(raw), PrivateKeyVariantSlhDsa)
}

// String returns a redacted representation to prevent accidental logging.
func (key *SlhDsaPrivateKey) String() string {
	return "<SlhDsaPrivateKey:REDACTED>"
}

// GoString returns the same redacted representation as String, so that %#v
// does not print the private key material.
func (key *SlhDsaPrivateKey) GoString() string {
	return key.String()
}

// Format implements [fmt.Formatter] so that every formatting verb (%v, %+v,
// %#v, %s, %x, ...) prints the redacted representation.
func (key *SlhDsaPrivateKey) Format(f fmt.State, _ rune) {
	_, _ = io.WriteString(f, key.String())
}

// Clear zeros out the private key material from memory.
func (key *SlhDsaPrivateKey) Clear() {
	if key == nil {
		return
	}
	key.mu.Lock()
	defer key.mu.Unlock()
	zeroSlhDsaPrivateKey(&key.Inner)
	key.Inner = slhdsa.PrivateKey{}
}

// SlhDsaPublicKey is an SLH-DSA-SHA2-128s public key for signature verification.
//
// Implements:
//   - [VerifyingKey]
//   - [PublicKey]
//   - [CryptoMaterial]
//   - [bcs.Struct]
type SlhDsaPublicKey struct {
	Inner slhdsa.PublicKey
}

func (key *SlhDsaPublicKey) isInitialized() bool {
	if key == nil || key.Inner.ID != slhdsa.SHA2_128s {
		return false
	}
	raw, err := key.Inner.MarshalBinary()
	return err == nil && len(raw) == SlhDsaPublicKeySize
}

// Verify verifies a signature against a message.
//
// Implements [VerifyingKey].
func (key *SlhDsaPublicKey) Verify(msg []byte, sig Signature) bool {
	if !key.isInitialized() {
		return false
	}
	slhDsaSig, ok := sig.(*SlhDsaSignature)
	if !ok || slhDsaSig == nil {
		return false
	}
	message := slhdsa.NewMessage(msg)
	// Verify(key, message, signature, context)
	return slhdsa.Verify(&key.Inner, message, slhDsaSig.Inner[:], nil)
}

// AuthKey returns the AuthenticationKey for this public key.
//
// For SLH-DSA keys used with SingleKey, the authentication key is derived
// from the BCS-serialized AnyPublicKey with the SingleKeyScheme.
//
// Implements [PublicKey].
func (key *SlhDsaPublicKey) AuthKey() *AuthenticationKey {
	out := &AuthenticationKey{}
	out.FromPublicKey(key)
	return out
}

// Scheme returns SingleKeyScheme since SLH-DSA is only used with SingleKey.
//
// Implements [PublicKey].
func (key *SlhDsaPublicKey) Scheme() uint8 {
	return SingleKeyScheme
}

// Bytes returns the raw public key bytes.
//
// Implements [CryptoMaterial].
func (key *SlhDsaPublicKey) Bytes() []byte {
	if !key.isInitialized() {
		return nil
	}
	raw, err := key.Inner.MarshalBinary()
	if err != nil {
		return nil
	}
	return raw
}

// FromBytes loads the public key from bytes.
//
// Implements [CryptoMaterial].
func (key *SlhDsaPublicKey) FromBytes(bytes []byte) error {
	if key == nil {
		return errors.New("SLH-DSA public key receiver is nil")
	}
	if len(bytes) != SlhDsaPublicKeySize {
		return fmt.Errorf("SLH-DSA public key must be %d bytes, got %d", SlhDsaPublicKeySize, len(bytes))
	}

	pk := slhdsa.PublicKey{ID: slhdsa.SHA2_128s}
	if err := pk.UnmarshalBinary(bytes); err != nil {
		return fmt.Errorf("failed to parse SLH-DSA public key: %w", err)
	}
	key.Inner = pk
	return nil
}

// ToHex returns the hex representation with "0x" prefix.
//
// Implements [CryptoMaterial].
func (key *SlhDsaPublicKey) ToHex() string {
	return util.BytesToHex(key.Bytes())
}

// FromHex parses a hex string into the public key.
//
// Implements [CryptoMaterial].
func (key *SlhDsaPublicKey) FromHex(hexStr string) error {
	bytes, err := util.ParseHex(hexStr)
	if err != nil {
		return err
	}
	return key.FromBytes(bytes)
}

// MarshalBCS serializes the public key to BCS.
//
// Implements [bcs.Marshaler].
func (key *SlhDsaPublicKey) MarshalBCS(ser *bcs.Serializer) {
	if !key.isInitialized() {
		ser.SetError(errors.New("SLH-DSA public key is not initialized"))
		return
	}
	ser.WriteBytes(key.Bytes())
}

// UnmarshalBCS deserializes the public key from BCS.
//
// Implements [bcs.Unmarshaler].
func (key *SlhDsaPublicKey) UnmarshalBCS(des *bcs.Deserializer) {
	bytes := des.ReadBoundedBytes(SlhDsaPublicKeySize, SlhDsaPublicKeySize)
	if des.Error() != nil {
		return
	}
	if err := key.FromBytes(bytes); err != nil {
		des.SetError(err)
	}
}

// SlhDsaSignature is an SLH-DSA-SHA2-128s signature.
//
// Note: SLH-DSA signatures are large (7,856 bytes for SHA2-128s).
//
// Implements:
//   - [Signature]
//   - [CryptoMaterial]
//   - [bcs.Struct]
type SlhDsaSignature struct {
	Inner [SlhDsaSignatureSize]byte
}

// Bytes returns the raw signature bytes.
//
// Implements [CryptoMaterial].
func (s *SlhDsaSignature) Bytes() []byte {
	if s == nil {
		return nil
	}
	return s.Inner[:]
}

// FromBytes loads the signature from bytes.
//
// Implements [CryptoMaterial].
func (s *SlhDsaSignature) FromBytes(bytes []byte) error {
	if s == nil {
		return errors.New("SLH-DSA signature receiver is nil")
	}
	if len(bytes) != SlhDsaSignatureSize {
		return fmt.Errorf("SLH-DSA signature must be %d bytes, got %d", SlhDsaSignatureSize, len(bytes))
	}
	copy(s.Inner[:], bytes)
	return nil
}

// ToHex returns the hex representation with "0x" prefix.
//
// Implements [CryptoMaterial].
func (s *SlhDsaSignature) ToHex() string {
	return util.BytesToHex(s.Bytes())
}

// FromHex parses a hex string into the signature.
//
// Implements [CryptoMaterial].
func (s *SlhDsaSignature) FromHex(hexStr string) error {
	bytes, err := util.ParseHex(hexStr)
	if err != nil {
		return err
	}
	return s.FromBytes(bytes)
}

// MarshalBCS serializes the signature to BCS.
//
// Implements [bcs.Marshaler].
func (s *SlhDsaSignature) MarshalBCS(ser *bcs.Serializer) {
	if s == nil {
		ser.SetError(errors.New("SLH-DSA signature is nil"))
		return
	}
	ser.WriteBytes(s.Bytes())
}

// UnmarshalBCS deserializes the signature from BCS.
//
// Implements [bcs.Unmarshaler].
func (s *SlhDsaSignature) UnmarshalBCS(des *bcs.Deserializer) {
	bytes := des.ReadBoundedBytes(SlhDsaSignatureSize, SlhDsaSignatureSize)
	if des.Error() != nil {
		return
	}
	if err := s.FromBytes(bytes); err != nil {
		des.SetError(err)
	}
}

// SlhDsaAuthenticator combines an SLH-DSA public key and signature for verification.
//
// Implements:
//   - [AccountAuthenticatorImpl]
//   - [bcs.Struct]
type SlhDsaAuthenticator struct {
	PubKey *SlhDsaPublicKey
	Sig    *SlhDsaSignature
}

// PublicKey returns the public key.
//
// Implements [AccountAuthenticatorImpl].
func (auth *SlhDsaAuthenticator) PublicKey() PublicKey {
	return auth.PubKey
}

// Signature returns the signature.
//
// Implements [AccountAuthenticatorImpl].
func (auth *SlhDsaAuthenticator) Signature() Signature {
	return auth.Sig
}

// Verify returns true if the signature is valid for the message.
//
// Implements [AccountAuthenticatorImpl].
func (auth *SlhDsaAuthenticator) Verify(msg []byte) bool {
	if auth == nil || auth.PubKey == nil || auth.Sig == nil {
		return false
	}
	return auth.PubKey.Verify(msg, auth.Sig)
}

// MarshalBCS serializes the authenticator to BCS.
//
// Implements [bcs.Marshaler].
func (auth *SlhDsaAuthenticator) MarshalBCS(ser *bcs.Serializer) {
	if auth == nil || auth.PubKey == nil || auth.Sig == nil {
		ser.SetError(errors.New("SLH-DSA authenticator is not initialized"))
		return
	}
	ser.Struct(auth.PubKey)
	ser.Struct(auth.Sig)
}

// UnmarshalBCS deserializes the authenticator from BCS.
//
// Implements [bcs.Unmarshaler].
func (auth *SlhDsaAuthenticator) UnmarshalBCS(des *bcs.Deserializer) {
	auth.PubKey = &SlhDsaPublicKey{}
	des.Struct(auth.PubKey)
	if des.Error() != nil {
		return
	}
	auth.Sig = &SlhDsaSignature{}
	des.Struct(auth.Sig)
}

// ToAnyPublicKey converts the SLH-DSA public key to an AnyPublicKey.
func (key *SlhDsaPublicKey) ToAnyPublicKey() *AnyPublicKey {
	return &AnyPublicKey{
		Variant: AnyPublicKeyVariantSlhDsaSha2_128s,
		PubKey:  key,
	}
}

// ToAnySignature converts the SLH-DSA signature to an AnySignature.
func (s *SlhDsaSignature) ToAnySignature() *AnySignature {
	return &AnySignature{
		Variant:   AnySignatureVariantSlhDsaSha2_128s,
		Signature: s,
	}
}

// NewSlhDsaSingleSigner creates a SingleSigner wrapping an SLH-DSA private key.
func NewSlhDsaSingleSigner(key *SlhDsaPrivateKey) *SingleSigner {
	return NewSingleSigner(key)
}

// Compile-time interface checks
var (
	_ MessageSigner            = (*SlhDsaPrivateKey)(nil)
	_ CryptoMaterial           = (*SlhDsaPrivateKey)(nil)
	_ VerifyingKey             = (*SlhDsaPublicKey)(nil)
	_ PublicKey                = (*SlhDsaPublicKey)(nil)
	_ CryptoMaterial           = (*SlhDsaPublicKey)(nil)
	_ bcs.Struct               = (*SlhDsaPublicKey)(nil)
	_ Signature                = (*SlhDsaSignature)(nil)
	_ CryptoMaterial           = (*SlhDsaSignature)(nil)
	_ bcs.Struct               = (*SlhDsaSignature)(nil)
	_ AccountAuthenticatorImpl = (*SlhDsaAuthenticator)(nil)
	_ bcs.Struct               = (*SlhDsaAuthenticator)(nil)
)
