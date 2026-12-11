package crypto

import (
	"errors"
	"fmt"
	"sort"

	"github.com/aptos-labs/aptos-go-sdk/bcs"
	"github.com/aptos-labs/aptos-go-sdk/internal/util"
)

// region MultiKey

// MultiKey is an off-chain multi-sig, where multiple different keys can be used together to create an account
//
// Implements:
//   - [VerifyingKey]
//   - [PublicKey]
//   - [CryptoMaterial]
//   - [bcs.Marshaler]
//   - [bcs.Unmarshaler]
//   - [bcs.Struct]
type MultiKey struct {
	PubKeys            []*AnyPublicKey // The public keys of the sub-keys
	SignaturesRequired uint8           // The number of signatures required to pass verification
}

// region MultiKey VerifyingKey implementation

// Verify verifies the signature against the message.
//
// Like aptos-core (MultiKey::new and MultiKeyAuthenticator::to_single_key_authenticators),
// it returns false unless 0 < SignaturesRequired <= len(PubKeys) <= [MaxMultiKeySignatures],
// the bitmap has at least one bit set, the highest set bit is < len(PubKeys), the number
// of set bits equals the number of signatures, there are at least SignaturesRequired
// signatures, and every signature verifies against its public key.
//
// Implements:
//   - [VerifyingKey]
func (key *MultiKey) Verify(msg []byte, signature Signature) bool {
	if key == nil {
		return false
	}
	sig, ok := signature.(*MultiKeySignature)
	if !ok || sig == nil {
		return false
	}
	numKeys := len(key.PubKeys)
	if numKeys == 0 || numKeys > int(MaxMultiKeySignatures) {
		return false
	}
	if key.SignaturesRequired == 0 || int(key.SignaturesRequired) > numKeys {
		return false
	}

	indices := sig.Bitmap.Indices()
	if len(indices) == 0 || len(indices) != len(sig.Signatures) || len(indices) < int(key.SignaturesRequired) {
		return false
	}
	// Indices are ascending, so checking the last one bounds them all
	if int(indices[len(indices)-1]) >= numKeys {
		return false
	}

	// Convert to individual authenticators, and verify
	for sigIndex, keyIndex := range indices {
		if key.PubKeys[keyIndex] == nil || sig.Signatures[sigIndex] == nil {
			return false
		}
		authenticator := AccountAuthenticator{}
		err := authenticator.FromKeyAndSignature(key.PubKeys[keyIndex], sig.Signatures[sigIndex])
		if err != nil {
			return false
		}

		if !authenticator.Verify(msg) {
			return false
		}
	}
	return true
}

// endregion

// region MultiKey PublicKey implementation

// AuthKey converts the public key to an authentication key
//
// Implements:
//   - [PublicKey]
func (key *MultiKey) AuthKey() *AuthenticationKey {
	out := &AuthenticationKey{}
	out.FromPublicKey(key)
	return out
}

// Scheme returns the scheme for the public key
//
// Implements:
//   - [PublicKey]
func (key *MultiKey) Scheme() uint8 {
	return MultiKeyScheme
}

// endregion

// region MultiKey CryptoMaterial implementation

// Bytes converts the public key to bytes
//
// Implements:
//   - [CryptoMaterial]
func (key *MultiKey) Bytes() []byte {
	val, _ := bcs.Serialize(key)
	return val
}

// FromBytes converts the public key from bytes
//
// Implements:
//   - [CryptoMaterial]
func (key *MultiKey) FromBytes(bytes []byte) error {
	return bcs.Deserialize(key, bytes)
}

// ToHex converts the public key to a hex string
//
// Implements:
//   - [CryptoMaterial]
func (key *MultiKey) ToHex() string {
	return util.BytesToHex(key.Bytes())
}

// FromHex converts the public key from a hex string
//
// Implements:
//   - [CryptoMaterial]
func (key *MultiKey) FromHex(hexStr string) error {
	bytes, err := util.ParseHex(hexStr)
	if err != nil {
		return err
	}
	return key.FromBytes(bytes)
}

// endregion

// region MultiKey bcs.Struct implementation

// MarshalBCS converts the public key to BCS
//
// Implements:
//   - [bcs.Marshaler]
func (key *MultiKey) MarshalBCS(ser *bcs.Serializer) {
	if key == nil {
		ser.SetError(errors.New("MultiKey is nil"))
		return
	}
	for i, pk := range key.PubKeys {
		if pk == nil {
			ser.SetError(fmt.Errorf("MultiKey public key %d is nil", i))
			return
		}
	}
	bcs.SerializeSequence(key.PubKeys, ser)
	ser.U8(key.SignaturesRequired)
}

// UnmarshalBCS converts the public key from BCS
//
// Implements:
//   - [bcs.Unmarshaler]
func (key *MultiKey) UnmarshalBCS(des *bcs.Deserializer) {
	length := des.Uleb128()
	if des.Error() != nil {
		return
	}
	if length > uint32(MaxMultiKeySignatures) {
		des.SetError(fmt.Errorf("MultiKey cannot have more than %d public keys, got %d", MaxMultiKeySignatures, length))
		return
	}
	key.PubKeys = make([]*AnyPublicKey, length)

	for i := range length {
		key.PubKeys[i] = &AnyPublicKey{}
		des.Struct(key.PubKeys[i])
		if des.Error() != nil {
			return
		}
	}
	key.SignaturesRequired = des.U8()
}

// endregion
// endregion

// region MultiKeySignature
type IndexedAnySignature struct {
	Index     uint8
	Signature *AnySignature
}

func (e *IndexedAnySignature) MarshalBCS(ser *bcs.Serializer) {
	ser.U8(e.Index)
	ser.Struct(e.Signature)
}

// UnmarshalBCS converts the signature from BCS
//
// Implements:
//   - [bcs.Unmarshaler]
func (e *IndexedAnySignature) UnmarshalBCS(des *bcs.Deserializer) {
	e.Index = des.U8()
	e.Signature = &AnySignature{}
	des.Struct(e.Signature)
}

// MultiKeySignature is an off-chain multi-sig signature that can be verified by a MultiKey
//
// Implements:
//   - [Signature]
//   - [CryptoMaterial]
//   - [bcs.Marshaler]
//   - [bcs.Unmarshaler]
//   - [bcs.Struct]
type MultiKeySignature struct {
	Signatures []*AnySignature // The signatures of the sub-keys
	Bitmap     MultiKeyBitmap  // The bitmap of the signatures
}

// NewMultiKeySignature creates a [MultiKeySignature] from indexed signatures, sorted by index.
//
// The bitmap is only as long as needed for the highest index. Prefer
// [NewMultiKeySignatureWithNumKeys], which sizes the bitmap to the number of public
// keys like aptos-core (ceil(numKeys/8) bytes), so the encoding matches other SDKs.
func NewMultiKeySignature(signatures []IndexedAnySignature) (*MultiKeySignature, error) {
	return newMultiKeySignature(MultiKeyBitmap{}, signatures)
}

// NewMultiKeySignatureWithNumKeys creates a [MultiKeySignature] from indexed signatures for a
// [MultiKey] with numKeys public keys. Signatures are sorted by index and the bitmap is
// ceil(numKeys/8) bytes, matching aptos-core's BitVec::with_num_bits(numKeys).
//
// Returns an error if numKeys is 0 or greater than [MaxMultiKeySignatures], or an index
// is >= numKeys or repeated.
func NewMultiKeySignatureWithNumKeys(numKeys uint8, signatures []IndexedAnySignature) (*MultiKeySignature, error) {
	if numKeys == 0 || numKeys > MaxMultiKeySignatures {
		return nil, fmt.Errorf("number of keys must be in [1, %d], got %d", MaxMultiKeySignatures, numKeys)
	}
	for _, sig := range signatures {
		if sig.Index >= numKeys {
			return nil, fmt.Errorf("signature index %d out of range for %d keys", sig.Index, numKeys)
		}
	}
	return newMultiKeySignature(*NewMultiKeyBitmap(numKeys), signatures)
}

func newMultiKeySignature(bitmap MultiKeyBitmap, signatures []IndexedAnySignature) (*MultiKeySignature, error) {
	multiKeySig := &MultiKeySignature{Bitmap: bitmap}

	// Sort signatures by index
	// This is necessary because the order of the signatures is not guaranteed
	// to be the same as the order of the public keys in the MultiKey
	sort.Slice(signatures, func(i, j int) bool {
		return signatures[i].Index < signatures[j].Index
	})

	for _, sig := range signatures {
		multiKeySig.Signatures = append(multiKeySig.Signatures, sig.Signature)
		err := multiKeySig.Bitmap.AddKey(sig.Index)
		if err != nil {
			return nil, err
		}
	}
	return multiKeySig, nil
}

// region MultiKeySignature CryptoMaterial implementation

// Bytes converts the signature to bytes
//
// Implements:
//   - [CryptoMaterial]
func (e *MultiKeySignature) Bytes() []byte {
	val, _ := bcs.Serialize(e)
	return val
}

// FromBytes converts the signature from bytes
//
// Implements:
//   - [CryptoMaterial]
func (e *MultiKeySignature) FromBytes(bytes []byte) error {
	return bcs.Deserialize(e, bytes)
}

// ToHex converts the signature to a hex string
//
// Implements:
//   - [CryptoMaterial]
func (e *MultiKeySignature) ToHex() string {
	return util.BytesToHex(e.Bytes())
}

// FromHex converts the signature from a hex string
//
// Implements:
//   - [CryptoMaterial]
func (e *MultiKeySignature) FromHex(hexStr string) error {
	bytes, err := util.ParseHex(hexStr)
	if err != nil {
		return err
	}
	return e.FromBytes(bytes)
}

// endregion

// region MultiKeySignature bcs.Struct implementation

// MarshalBCS converts the signature to BCS
//
// Implements:
//   - [bcs.Marshaler]
func (e *MultiKeySignature) MarshalBCS(ser *bcs.Serializer) {
	if e == nil {
		ser.SetError(errors.New("MultiKeySignature is nil"))
		return
	}
	for i, sig := range e.Signatures {
		if sig == nil {
			ser.SetError(fmt.Errorf("MultiKeySignature signature %d is nil", i))
			return
		}
	}
	bcs.SerializeSequence(e.Signatures, ser)
	e.Bitmap.MarshalBCS(ser)
}

// UnmarshalBCS converts the signature from BCS
//
// Implements:
//   - [bcs.Unmarshaler]
func (e *MultiKeySignature) UnmarshalBCS(des *bcs.Deserializer) {
	length := des.Uleb128()
	if des.Error() != nil {
		return
	}
	if length > uint32(MaxMultiKeySignatures) {
		des.SetError(fmt.Errorf("MultiKeySignature cannot have more than %d signatures, got %d", MaxMultiKeySignatures, length))
		return
	}
	e.Signatures = make([]*AnySignature, length)

	for i := range length {
		e.Signatures[i] = &AnySignature{}
		des.Struct(e.Signatures[i])
		if des.Error() != nil {
			return
		}
	}

	e.Bitmap.UnmarshalBCS(des)
	if des.Error() != nil {
		return
	}
	if len(e.Bitmap.Indices()) != len(e.Signatures) {
		des.SetError(fmt.Errorf("MultiKeySignature bitmap has %d bits set, expected %d signatures", len(e.Bitmap.Indices()), len(e.Signatures)))
	}
}

// endregion

// endregion

// region MultiKeyAuthenticator

// MultiKeyAuthenticator is an on-chain authenticator for a MultiKeySignature
//
// Implements:
//   - [AccountAuthenticatorImpl]
//   - [bcs.Marshaler]
//   - [bcs.Unmarshaler]
//   - [bcs.Struct]
type MultiKeyAuthenticator struct {
	PubKey *MultiKey          // The public key of the authenticator
	Sig    *MultiKeySignature // The signature of the authenticator
}

// region MultiKeyAuthenticator AccountAuthenticatorImpl implementation

// PublicKey returns the public key of the authenticator
//
// Implements:
//   - [AccountAuthenticatorImpl]
func (ea *MultiKeyAuthenticator) PublicKey() PublicKey {
	return ea.PubKey
}

// Signature returns the signature of the authenticator
//
// Implements:
//   - [AccountAuthenticatorImpl]
func (ea *MultiKeyAuthenticator) Signature() Signature {
	return ea.Sig
}

// Verify verifies the signature against the message
//
// Implements:
//   - [AccountAuthenticatorImpl]
func (ea *MultiKeyAuthenticator) Verify(msg []byte) bool {
	if ea == nil {
		return false
	}
	return ea.PubKey.Verify(msg, ea.Sig)
}

// endregion

// region MultiKeyAuthenticator bcs.Struct implementation

// MarshalBCS serializes the authenticator to bytes
//
// Implements:
//   - [bcs.Marshaler]
func (ea *MultiKeyAuthenticator) MarshalBCS(ser *bcs.Serializer) {
	if ea == nil || ea.PubKey == nil || ea.Sig == nil {
		ser.SetError(errors.New("MultiKeyAuthenticator is not initialized"))
		return
	}
	ser.Struct(ea.PubKey)
	ser.Struct(ea.Sig)
}

// UnmarshalBCS deserializes the authenticator from bytes
//
// Implements:
//   - [bcs.Unmarshaler]
func (ea *MultiKeyAuthenticator) UnmarshalBCS(des *bcs.Deserializer) {
	ea.PubKey = &MultiKey{}
	des.Struct(ea.PubKey)
	err := des.Error()
	if err != nil {
		return
	}
	ea.Sig = &MultiKeySignature{}
	des.Struct(ea.Sig)
}

// endregion
// endregion

// region MultiKeyBitmap

// MaxMultiKeySignatures is the maximum number supported here for ease of use
const (
	MaxMultiKeySignatures  = uint8(32)
	MaxMultiKeyBitmapBytes = MaxMultiKeySignatures / 8
)

// MultiKeyBitmap represents a bitmap of signatures in a MultiKey public key that signed the transaction
// There is a variable length to the possible signers, starting from the leftmost bit representing
// index 0 of the public key
type MultiKeyBitmap struct {
	inner []byte
}

// NewMultiKeyBitmap creates an empty bitmap for a [MultiKey] with numKeys public keys,
// ceil(numKeys/8) bytes long like aptos-core's BitVec::with_num_bits(numKeys).
// numKeys is capped at [MaxMultiKeySignatures].
func NewMultiKeyBitmap(numKeys uint8) *MultiKeyBitmap {
	numKeys = min(numKeys, MaxMultiKeySignatures)
	return &MultiKeyBitmap{inner: make([]byte, (int(numKeys)+7)/8)}
}

// ContainsKey tells us if the current index is in the map
func (bm *MultiKeyBitmap) ContainsKey(index uint8) bool {
	if index >= MaxMultiKeySignatures {
		return false
	}
	numByte, numBit := KeyIndices(index)

	// If it's outside the map, then it's definitely false
	if int(numByte) >= len(bm.inner) {
		return false
	}
	return (bm.inner[numByte] & (128 >> numBit)) != 0
}

// AddKey adds the value to the map, returning an error if it is already added
func (bm *MultiKeyBitmap) AddKey(index uint8) error {
	if index >= MaxMultiKeySignatures {
		return fmt.Errorf("index %d is greater than the maximum number of signatures %d", index, MaxMultiKeySignatures)
	}
	if bm.ContainsKey(index) {
		return fmt.Errorf("index %d already in bitmap", index)
	}
	numByte, numBit := KeyIndices(index)

	// Expand map if it needs to be extended
	curLength := len(bm.inner)
	if int(numByte) >= curLength {
		newInner := make([]byte, numByte+1)
		copy(newInner[0:curLength], bm.inner)
		bm.inner = newInner
	}

	bm.inner[numByte] |= 128 >> numBit
	return nil
}

func (bm *MultiKeyBitmap) Indices() []uint8 {
	indices := make([]uint8, 0)
	for i := range MaxMultiKeySignatures {
		if bm.ContainsKey(i) {
			indices = append(indices, i)
		}
	}
	return indices
}

// KeyIndices determines the byte and bit set in the bitmap
func KeyIndices(index uint8) (uint8, uint8) {
	// Bytes and bits are counted from left
	return index / 8, index % 8
}

// region MultiKeyBitmap bcs.Struct

// MarshalBCS serializes the bitmap to bytes
//
// Implements:
//   - [bcs.Marshaler]
func (bm *MultiKeyBitmap) MarshalBCS(ser *bcs.Serializer) {
	ser.WriteBytes(bm.inner)
}

// UnmarshalBCS deserializes the bitmap from bytes
//
// Implements:
//   - [bcs.Unmarshaler]
func (bm *MultiKeyBitmap) UnmarshalBCS(des *bcs.Deserializer) {
	length := des.Uleb128()
	if des.Error() != nil {
		return
	}
	if length > uint32(MaxMultiKeyBitmapBytes) {
		des.SetError(fmt.Errorf("MultiKeyBitmap must be %d bytes or less, got %d", MaxMultiKeyBitmapBytes, length))
		return
	}
	if int(length) > des.Remaining() {
		des.SetError(fmt.Errorf("MultiKeyBitmap length %d exceeds remaining %d bytes", length, des.Remaining()))
		return
	}
	bm.inner = make([]byte, length)
	des.ReadFixedBytesInto(bm.inner)
}

// endregion
// endregion
