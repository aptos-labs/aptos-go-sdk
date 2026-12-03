package crypto

import (
	"encoding/hex"
	"testing"

	"github.com/aptos-labs/aptos-go-sdk/bcs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMultiKey(t *testing.T) {
	t.Parallel()
	key1, key2, key3, publicKey := createMultiKey(t)

	message := []byte("hello world")

	signature := createMultiKeySignature(t, 0, key1, 1, key2, message)

	// Test verification of signature
	assert.True(t, publicKey.Verify(message, signature))

	// Test serialization / deserialization authenticator
	auth := &MultiKeyAuthenticator{
		PubKey: publicKey,
		Sig:    signature,
	}
	assert.True(t, auth.Verify(message))

	signature = createMultiKeySignature(t, 2, key3, 1, key2, message)

	// Test verification of signature
	assert.True(t, publicKey.Verify(message, signature))

	// Test serialization / deserialization authenticator
	auth = &MultiKeyAuthenticator{
		PubKey: publicKey,
		Sig:    signature,
	}
	assert.True(t, auth.Verify(message))

	signature = createMultiKeySignature(t, 2, key3, 0, key1, message)

	// Test verification of signature
	assert.True(t, publicKey.Verify(message, signature))

	// Test serialization / deserialization authenticator
	auth = &MultiKeyAuthenticator{
		PubKey: publicKey,
		Sig:    signature,
	}
	assert.True(t, auth.Verify(message))
}

func TestMultiKeySerialization(t *testing.T) {
	t.Parallel()
	key1, _, key3, publicKey := createMultiKey(t)

	// Test serialization / deserialization public key
	keyBytes, err := bcs.Serialize(publicKey)
	require.NoError(t, err)
	publicKeyDeserialized := &MultiKey{}
	err = bcs.Deserialize(publicKeyDeserialized, keyBytes)
	require.NoError(t, err)
	assert.Equal(t, publicKey, publicKeyDeserialized)

	// Test serialization / deserialization signature
	signature := createMultiKeySignature(t, 0, key1, 2, key3, []byte("test message"))
	sigBytes, err := bcs.Serialize(signature)
	require.NoError(t, err)
	signatureDeserialized := &MultiKeySignature{}
	err = bcs.Deserialize(signatureDeserialized, sigBytes)
	require.NoError(t, err)
	assert.Equal(t, signature, signatureDeserialized)

	// Test serialization / deserialization authenticator
	auth := &AccountAuthenticator{
		Variant: AccountAuthenticatorMultiKey,
		Auth: &MultiKeyAuthenticator{
			PubKey: publicKey,
			Sig:    signature,
		},
	}
	authBytes, err := bcs.Serialize(auth)
	require.NoError(t, err)
	authDeserialized := &AccountAuthenticator{}
	err = bcs.Deserialize(authDeserialized, authBytes)
	require.NoError(t, err)
	assert.Equal(t, auth, authDeserialized)
}

func TestMultiKey_Serialization_CrossPlatform(t *testing.T) {
	t.Parallel()
	serialized := "020140118d6ebe543aaf3a541453f98a5748ab5b9e3f96d781b8c0a43740af2b65c03529fdf62b7de7aad9150770e0994dc4e0714795fdebf312be66cd0550c607755e00401a90421453aa53fa5a7aa3dfe70d913823cbf087bf372a762219ccc824d3a0eeecccaa9d34f22db4366aec61fb6c204d2440f4ed288bc7cc7e407b766723a60901c0"
	serializedBytes, err := hex.DecodeString(serialized)
	require.NoError(t, err)
	signature := &MultiKeySignature{}
	require.NoError(t, bcs.Deserialize(signature, serializedBytes))

	reserialized, err := bcs.Serialize(signature)
	require.NoError(t, err)
	assert.Equal(t, serializedBytes, reserialized)
}

func TestMultiKeySignature_Bytes_FromBytes_ToHex_FromHex(t *testing.T) {
	t.Parallel()
	key1, _, key3, _ := createMultiKey(t)

	message := []byte("multi key round trip")
	signature := createMultiKeySignature(t, 0, key1, 2, key3, message)

	// Test Bytes / FromBytes
	sigBytes := signature.Bytes()
	assert.NotEmpty(t, sigBytes)

	signature2 := &MultiKeySignature{}
	err := signature2.FromBytes(sigBytes)
	require.NoError(t, err)

	assert.Len(t, signature2.Signatures, len(signature.Signatures))
	// Verify bitmap survived the round-trip
	sig2Bytes, err := bcs.Serialize(signature2)
	require.NoError(t, err)
	origSigBytes, err := bcs.Serialize(signature)
	require.NoError(t, err)
	assert.Equal(t, origSigBytes, sig2Bytes, "BCS-serialized bytes should match after FromBytes round-trip")

	// Test ToHex / FromHex
	hexStr := signature.ToHex()
	assert.NotEmpty(t, hexStr)

	signature3 := &MultiKeySignature{}
	err = signature3.FromHex(hexStr)
	require.NoError(t, err)
	assert.Len(t, signature3.Signatures, len(signature.Signatures))
	sig3Bytes, err := bcs.Serialize(signature3)
	require.NoError(t, err)
	assert.Equal(t, origSigBytes, sig3Bytes, "BCS-serialized bytes should match after FromHex round-trip")
}

func TestMultiKeyBitmap_MarshalBCS_UnmarshalBCS(t *testing.T) {
	t.Parallel()

	bitmap := MultiKeyBitmap{}
	err := bitmap.AddKey(0)
	require.NoError(t, err)
	err = bitmap.AddKey(2)
	require.NoError(t, err)

	// BCS round-trip should preserve the raw bytes
	serialized, err := bcs.Serialize(&bitmap)
	require.NoError(t, err)

	bitmap2 := &MultiKeyBitmap{}
	err = bcs.Deserialize(bitmap2, serialized)
	require.NoError(t, err)

	// Verify re-serialization produces the same bytes
	reserialized, err := bcs.Serialize(bitmap2)
	require.NoError(t, err)
	assert.Equal(t, serialized, reserialized)
}

func TestMultiKey_Verify_MalformedBitmaps(t *testing.T) {
	t.Parallel()
	key1, err := GenerateEd25519PrivateKey()
	require.NoError(t, err)
	anyPub1, err := ToAnyPublicKey(key1.PubKey())
	require.NoError(t, err)

	msg := []byte("malformed bitmap test")
	sig1I, err := NewSingleSigner(key1).SignMessage(msg)
	require.NoError(t, err)
	anySig1, ok := sig1I.(*AnySignature)
	require.True(t, ok)

	multiKey := &MultiKey{
		PubKeys:            []*AnyPublicKey{anyPub1},
		SignaturesRequired: 1,
	}

	// One key with bitmap 0x40 (bit 1 set, out of bounds) must return false, not panic.
	outOfBoundsSig := &MultiKeySignature{
		Signatures: []*AnySignature{anySig1},
		Bitmap:     MultiKeyBitmap{inner: []byte{0x40}},
	}
	assert.NotPanics(t, func() {
		assert.False(t, multiKey.Verify(msg, outOfBoundsSig))
	})

	// Empty bitmap plus one signature with SignaturesRequired=1 must return false.
	emptyBitmapSig := &MultiKeySignature{
		Signatures: []*AnySignature{anySig1},
		Bitmap:     MultiKeyBitmap{},
	}
	assert.False(t, multiKey.Verify(msg, emptyBitmapSig))

	// More bits set in bitmap than signatures supplied must return false, not panic.
	key2, err := GenerateEd25519PrivateKey()
	require.NoError(t, err)
	anyPub2, err := ToAnyPublicKey(key2.PubKey())
	require.NoError(t, err)
	twoKeyMulti := &MultiKey{
		PubKeys:            []*AnyPublicKey{anyPub1, anyPub2},
		SignaturesRequired: 1,
	}
	tooManyBitsSig := &MultiKeySignature{
		Signatures: []*AnySignature{anySig1},
		Bitmap:     MultiKeyBitmap{inner: []byte{0xc0}},
	}
	assert.NotPanics(t, func() {
		assert.False(t, twoKeyMulti.Verify(msg, tooManyBitsSig))
	})

	// More signatures than set bits in bitmap must return false.
	tooFewBitsMulti := &MultiKey{
		PubKeys:            []*AnyPublicKey{anyPub1, anyPub2},
		SignaturesRequired: 2,
	}
	tooFewBitsSig := &MultiKeySignature{
		Signatures: []*AnySignature{anySig1, anySig1},
		Bitmap:     MultiKeyBitmap{inner: []byte{0x80}},
	}
	assert.False(t, tooFewBitsMulti.Verify(msg, tooFewBitsSig))

	// Nil signature must return false, not panic.
	var nilMultiSig *MultiKeySignature
	assert.NotPanics(t, func() {
		assert.False(t, multiKey.Verify(msg, nilMultiSig))
	})
}

func TestMultiKey_UnmarshalBCS_Malformed(t *testing.T) {
	t.Parallel()

	// Bitmap longer than MaxMultiKeyBitmapBytes (4) must fail.
	require.Error(t, bcs.Deserialize(&MultiKeyBitmap{}, []byte{0x05, 0, 0, 0, 0, 0}))
	// Truncated bitmap (claims 2 bytes, supplies 1) must fail.
	require.Error(t, bcs.Deserialize(&MultiKeyBitmap{}, []byte{0x02, 0x80}))
	// Empty input for bitmap must fail.
	require.Error(t, bcs.Deserialize(&MultiKeyBitmap{}, []byte{}))

	// MultiKeySignature with signature count exceeding MaxMultiKeySignatures must fail.
	require.Error(t, bcs.Deserialize(&MultiKeySignature{}, []byte{MaxMultiKeySignatures + 1}))

	// MultiKeySignature with 0 signatures but a non-empty set bit in bitmap must fail.
	require.Error(t, bcs.Deserialize(&MultiKeySignature{}, []byte{0x00, 0x01, 0x80}))

	// MultiKeySignature with 1 signature and empty bitmap must fail.
	key1, err := GenerateEd25519PrivateKey()
	require.NoError(t, err)
	sig1I, err := NewSingleSigner(key1).SignMessage([]byte("test"))
	require.NoError(t, err)
	anySig1, ok := sig1I.(*AnySignature)
	require.True(t, ok)
	ser := &bcs.Serializer{}
	bcs.SerializeSequence([]*AnySignature{anySig1}, ser)
	ser.WriteBytes(nil) // empty bitmap
	require.NoError(t, ser.Error())
	require.Error(t, bcs.Deserialize(&MultiKeySignature{}, ser.ToBytes()))

	// MultiKey with public key count exceeding MaxMultiKeySignatures must fail.
	require.Error(t, bcs.Deserialize(&MultiKey{}, []byte{MaxMultiKeySignatures + 1}))
}

func createMultiKey(t *testing.T) (
	*SingleSigner,
	*SingleSigner,
	*SingleSigner,
	*MultiKey,
) {
	t.Helper()
	key1, err := GenerateEd25519PrivateKey()
	require.NoError(t, err)
	pubkey1, err := ToAnyPublicKey(key1.PubKey())
	require.NoError(t, err)
	key2, err := GenerateEd25519PrivateKey()
	require.NoError(t, err)
	pubkey2, err := ToAnyPublicKey(key2.PubKey())
	require.NoError(t, err)
	key3, err := GenerateSecp256k1Key()
	require.NoError(t, err)
	signer3 := NewSingleSigner(key3)
	pubkey3, err := ToAnyPublicKey(signer3.PubKey())
	require.NoError(t, err)

	publicKey := &MultiKey{
		PubKeys:            []*AnyPublicKey{pubkey1, pubkey2, pubkey3},
		SignaturesRequired: 2,
	}

	return &SingleSigner{key1}, &SingleSigner{key2}, &SingleSigner{key3}, publicKey
}

func createMultiKeySignature(t *testing.T, index1 uint8, key1 *SingleSigner, index2 uint8, key2 *SingleSigner, message []byte) *MultiKeySignature {
	t.Helper()
	sig1, err := key1.SignMessage(message)
	require.NoError(t, err)
	sig2, err := key2.SignMessage(message)
	require.NoError(t, err)

	bitmap := MultiKeyBitmap{}
	err = bitmap.AddKey(index1)
	require.NoError(t, err)
	err = bitmap.AddKey(index2)
	require.NoError(t, err)

	anySig1, ok := sig1.(*AnySignature)
	require.True(t, ok)
	anySig2, ok := sig2.(*AnySignature)
	require.True(t, ok)

	sig, err := NewMultiKeySignature([]IndexedAnySignature{
		{Index: index1, Signature: anySig1},
		{Index: index2, Signature: anySig2},
	})
	require.NoError(t, err)
	return sig
}
