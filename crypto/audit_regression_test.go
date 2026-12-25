package crypto

import (
	"bytes"
	"encoding/gob"
	"encoding/hex"
	"encoding/json"
	"sync"
	"testing"

	"github.com/aptos-labs/aptos-go-sdk/bcs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Private keys must never be written out by encoding/json or encoding/gob.
func TestPrivateKeysRefuseJSONAndGob(t *testing.T) {
	t.Parallel()

	edKey, err := GenerateEd25519PrivateKey()
	require.NoError(t, err)
	secpKey, err := GenerateSecp256k1Key()
	require.NoError(t, err)
	slhKey, err := NewSlhDsaSha2128sPrivateKeyFromSeeds(bytes.Repeat([]byte{0x42}, SlhDsaSha2128sPrivateKeyLength))
	require.NoError(t, err)
	mlDsaKey, err := NewMlDsa44PrivateKeyFromSeed(bytes.Repeat([]byte{0x24}, MlDsa44PrivateKeyLength))
	require.NoError(t, err)

	keys := map[string]interface {
		CryptoMaterial
		ToAIP80() (string, error)
	}{
		"ed25519":   edKey,
		"secp256k1": secpKey,
		"slh-dsa":   slhKey,
		"ml-dsa-44": mlDsaKey,
	}
	for name, key := range keys {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			secretHex := hex.EncodeToString(key.Bytes())

			out, err := json.Marshal(key)
			require.ErrorIs(t, err, ErrPrivateKeyNotSerializable)
			assert.Empty(t, out)

			// Embedded in a struct (e.g. a config or an account), the key still refuses.
			out, err = json.Marshal(struct{ Key any }{Key: key})
			require.ErrorIs(t, err, ErrPrivateKeyNotSerializable)
			assert.Empty(t, out)

			// Wrapped in a SingleSigner, whose Signer field is exported.
			messageSigner, ok := key.(MessageSigner)
			require.True(t, ok)
			out, err = json.Marshal(NewSingleSigner(messageSigner))
			require.ErrorIs(t, err, ErrPrivateKeyNotSerializable)
			assert.Empty(t, out)

			var buf bytes.Buffer
			err = gob.NewEncoder(&buf).Encode(key)
			require.ErrorIs(t, err, ErrPrivateKeyNotSerializable)
			assert.NotContains(t, hex.EncodeToString(buf.Bytes()), secretHex)

			// Deliberate export paths keep working.
			assert.NotEmpty(t, key.ToHex())
			aip80, err := key.ToAIP80()
			require.NoError(t, err)
			assert.NotEmpty(t, aip80)
		})
	}
}

// aptos-core requires 0 < signatures_required <= num keys <= 32, at least one
// signature, popcount == signatures, signatures >= required and last bit < num keys.
func TestMultiKeyVerifyEnforcesAptosCoreRules(t *testing.T) {
	t.Parallel()

	edKey, err := GenerateEd25519PrivateKey()
	require.NoError(t, err)
	edAny, err := ToAnyPublicKey(edKey.PubKey())
	require.NoError(t, err)
	msg := []byte("multi key verify")
	edSig, err := NewSingleSigner(edKey).SignMessage(msg)
	require.NoError(t, err)
	anySig, ok := edSig.(*AnySignature)
	require.True(t, ok)

	sigAt := func(t *testing.T, indices ...uint8) *MultiKeySignature {
		t.Helper()
		sig := &MultiKeySignature{}
		for _, i := range indices {
			sig.Signatures = append(sig.Signatures, anySig)
			require.NoError(t, sig.Bitmap.AddKey(i))
		}
		return sig
	}

	// The audit repro: SignaturesRequired 0 and an empty signature verified as true.
	assert.False(t, (&MultiKey{PubKeys: []*AnyPublicKey{edAny}}).Verify(msg, &MultiKeySignature{}))
	assert.False(t, (&MultiKey{PubKeys: []*AnyPublicKey{edAny}}).Verify(msg, sigAt(t, 0)))
	auth := &MultiKeyAuthenticator{PubKey: &MultiKey{PubKeys: []*AnyPublicKey{edAny}}, Sig: &MultiKeySignature{}}
	assert.False(t, auth.Verify(msg))
	// No public keys at all.
	assert.False(t, (&MultiKey{}).Verify(msg, &MultiKeySignature{}))

	// A valid 1-of-1 verifies.
	oneOfOne := &MultiKey{PubKeys: []*AnyPublicKey{edAny}, SignaturesRequired: 1}
	assert.True(t, oneOfOne.Verify(msg, sigAt(t, 0)))
	// Empty signature with SignaturesRequired 1.
	assert.False(t, oneOfOne.Verify(msg, &MultiKeySignature{}))
	// SignaturesRequired > number of keys.
	assert.False(t, (&MultiKey{PubKeys: []*AnyPublicKey{edAny}, SignaturesRequired: 2}).Verify(msg, sigAt(t, 0)))
	// Bit set beyond the number of keys.
	assert.False(t, oneOfOne.Verify(msg, sigAt(t, 0, 1)))
	assert.False(t, oneOfOne.Verify(msg, sigAt(t, 1)))
	// Popcount != number of signatures.
	mismatched := sigAt(t, 0)
	mismatched.Signatures = append(mismatched.Signatures, anySig)
	assert.False(t, oneOfOne.Verify(msg, mismatched))
	// Fewer signatures than required.
	twoOfTwo := &MultiKey{PubKeys: []*AnyPublicKey{edAny, edAny}, SignaturesRequired: 2}
	assert.False(t, twoOfTwo.Verify(msg, sigAt(t, 0)))
	assert.True(t, twoOfTwo.Verify(msg, sigAt(t, 0, 1)))
	// More than 32 public keys.
	tooMany := &MultiKey{SignaturesRequired: 1}
	for range int(MaxMultiKeySignatures) + 1 {
		tooMany.PubKeys = append(tooMany.PubKeys, edAny)
	}
	assert.False(t, tooMany.Verify(msg, sigAt(t, 0)))
}

// SDK-built MultiKey signatures size the bitmap to ceil(numKeys/8) bytes like
// aptos-core and v2, while decoding still accepts shorter (legacy) bitmaps.
func TestMultiKeySignerBitmapSizedToNumKeys(t *testing.T) {
	t.Parallel()

	edKey, err := GenerateEd25519PrivateKey()
	require.NoError(t, err)
	edAny, err := ToAnyPublicKey(edKey.PubKey())
	require.NoError(t, err)
	otherKey, err := GenerateEd25519PrivateKey()
	require.NoError(t, err)
	otherAny, err := ToAnyPublicKey(otherKey.PubKey())
	require.NoError(t, err)

	// 9 keys: the bitmap must be 2 bytes even though only index 0 signs.
	pubKeys := make([]*AnyPublicKey, 0, 9)
	pubKeys = append(pubKeys, edAny)
	for range 8 {
		pubKeys = append(pubKeys, otherAny)
	}
	multiKey := &MultiKey{PubKeys: pubKeys, SignaturesRequired: 1}
	signer, err := NewMultiKeySigner(multiKey, map[uint8]MessageSigner{0: edKey})
	require.NoError(t, err)

	msg := []byte("bitmap size")
	sig, err := signer.SignMessage(msg)
	require.NoError(t, err)
	multiSig, ok := sig.(*MultiKeySignature)
	require.True(t, ok)
	bitmapBytes, err := bcs.Serialize(&multiSig.Bitmap)
	require.NoError(t, err)
	assert.Equal(t, []byte{0x02, 0x80, 0x00}, bitmapBytes)
	assert.True(t, multiKey.Verify(msg, multiSig))

	sim := signer.SimulationAuthenticator()
	require.NotNil(t, sim)
	simAuth, ok := sim.Auth.(*MultiKeyAuthenticator)
	require.True(t, ok)
	simBitmap, err := bcs.Serialize(&simAuth.Sig.Bitmap)
	require.NoError(t, err)
	assert.Equal(t, bitmapBytes, simBitmap)

	// The legacy constructor keeps its minimal bitmap, and that still decodes and verifies.
	legacy, err := NewMultiKeySignature([]IndexedAnySignature{{Index: 0, Signature: multiSig.Signatures[0]}})
	require.NoError(t, err)
	legacyBitmap, err := bcs.Serialize(&legacy.Bitmap)
	require.NoError(t, err)
	assert.Equal(t, []byte{0x01, 0x80}, legacyBitmap)
	decoded := &MultiKeySignature{}
	require.NoError(t, decoded.FromBytes(legacy.Bytes()))
	assert.True(t, multiKey.Verify(msg, decoded))

	// NewMultiKeySignatureWithNumKeys validates its inputs.
	_, err = NewMultiKeySignatureWithNumKeys(0, nil)
	require.Error(t, err)
	_, err = NewMultiKeySignatureWithNumKeys(MaxMultiKeySignatures+1, nil)
	require.Error(t, err)
	_, err = NewMultiKeySignatureWithNumKeys(2, []IndexedAnySignature{{Index: 2, Signature: multiSig.Signatures[0]}})
	require.Error(t, err)
	exact, err := NewMultiKeySignatureWithNumKeys(17, []IndexedAnySignature{{Index: 16, Signature: multiSig.Signatures[0]}})
	require.NoError(t, err)
	exactBitmap, err := bcs.Serialize(&exact.Bitmap)
	require.NoError(t, err)
	assert.Equal(t, []byte{0x03, 0x00, 0x00, 0x80}, exactBitmap)
}

// MultiKeySigner signs with only SignaturesRequired keys, preferring non-SLH-DSA keys,
// and rejects signers whose authenticator alone exceeds the transaction size limit.
func TestMultiKeySignerThresholdKeysAndSizeLimit(t *testing.T) {
	t.Parallel()

	slhKey, err := NewSlhDsaSha2128sPrivateKeyFromSeeds(bytes.Repeat([]byte{0x07}, SlhDsaSha2128sPrivateKeyLength))
	require.NoError(t, err)
	slhAny := slhKey.PublicKey().ToAnyPublicKey()
	edKey1, err := GenerateEd25519PrivateKey()
	require.NoError(t, err)
	edAny1, err := ToAnyPublicKey(edKey1.PubKey())
	require.NoError(t, err)
	edKey2, err := GenerateEd25519PrivateKey()
	require.NoError(t, err)
	edAny2, err := ToAnyPublicKey(edKey2.PubKey())
	require.NoError(t, err)

	// 2-of-3 with all keys held: the SLH-DSA key at index 0 is skipped.
	multiKey := &MultiKey{PubKeys: []*AnyPublicKey{slhAny, edAny1, edAny2}, SignaturesRequired: 2}
	signer, err := NewMultiKeySigner(multiKey, map[uint8]MessageSigner{0: slhKey, 1: edKey1, 2: edKey2})
	require.NoError(t, err)
	msg := []byte("threshold")
	auth, err := signer.Sign(msg)
	require.NoError(t, err)
	assert.True(t, auth.Verify(msg))
	multiSig, ok := auth.Signature().(*MultiKeySignature)
	require.True(t, ok)
	assert.Equal(t, []uint8{1, 2}, multiSig.Bitmap.Indices())
	assert.Len(t, multiSig.Signatures, 2)

	// The simulation authenticator uses the same keys, so it has the same size.
	sim := signer.SimulationAuthenticator()
	require.NotNil(t, sim)
	simSig, ok := sim.Auth.Signature().(*MultiKeySignature)
	require.True(t, ok)
	assert.Equal(t, []uint8{1, 2}, simSig.Bitmap.Indices())
	authBytes, err := bcs.Serialize(auth)
	require.NoError(t, err)
	simBytes, err := bcs.Serialize(sim)
	require.NoError(t, err)
	assert.Len(t, simBytes, len(authBytes))

	// Without enough non-SLH keys, lower indices win among the rest.
	signer, err = NewMultiKeySigner(multiKey, map[uint8]MessageSigner{0: slhKey, 2: edKey2})
	require.NoError(t, err)
	assert.Equal(t, []uint8{0, 2}, signer.indices)

	// 9 required SLH-DSA signatures (9 * 7,856 bytes) can never fit in 64 KiB.
	nine := &MultiKey{SignaturesRequired: 9}
	held := map[uint8]MessageSigner{}
	for i := range uint8(9) {
		nine.PubKeys = append(nine.PubKeys, slhAny)
		held[i] = slhKey
	}
	_, err = NewMultiKeySigner(nine, held)
	require.ErrorIs(t, err, ErrTransactionTooLarge)

	// 8 still fit on their own.
	nine.PubKeys = nine.PubKeys[:8]
	nine.SignaturesRequired = 8
	delete(held, 8)
	_, err = NewMultiKeySigner(nine, held)
	require.NoError(t, err)

	// ML-DSA-44 (2,420B sig) is preferred over SLH-DSA (7,856B sig), and Ed25519 (64B) over ML-DSA-44.
	mlDsaKey, err := NewMlDsa44PrivateKeyFromSeed(bytes.Repeat([]byte{0x09}, MlDsa44PrivateKeyLength))
	require.NoError(t, err)
	mlDsaAny := mlDsaKey.PublicKey().ToAnyPublicKey()
	mixed := &MultiKey{PubKeys: []*AnyPublicKey{slhAny, mlDsaAny, edAny1}, SignaturesRequired: 2}
	mixedSigner, err := NewMultiKeySigner(mixed, map[uint8]MessageSigner{0: slhKey, 1: mlDsaKey, 2: edKey1})
	require.NoError(t, err)
	assert.Equal(t, []uint8{1, 2}, mixedSigner.indices)

	// 18 required ML-DSA-44 key+sig pairs (18 * 3,738 bytes > 64 KiB) must be rejected.
	eighteen := &MultiKey{SignaturesRequired: 18}
	heldMl := map[uint8]MessageSigner{}
	for i := range uint8(18) {
		eighteen.PubKeys = append(eighteen.PubKeys, mlDsaAny)
		heldMl[i] = mlDsaKey
	}
	_, err = NewMultiKeySigner(eighteen, heldMl)
	require.ErrorIs(t, err, ErrTransactionTooLarge)

	// 17 required ML-DSA-44 key+sig pairs (17 * 3,738 = 63,546 bytes <= 64 KiB) fit.
	eighteen.PubKeys = eighteen.PubKeys[:17]
	eighteen.SignaturesRequired = 17
	delete(heldMl, 17)
	_, err = NewMultiKeySigner(eighteen, heldMl)
	require.NoError(t, err)
}

// Zero-value / partially built authenticators and keys return a serialization error
// instead of panicking.
func TestSerializeZeroValueAuthenticatorsDoesNotPanic(t *testing.T) {
	t.Parallel()

	edKey, err := GenerateEd25519PrivateKey()
	require.NoError(t, err)
	edAny, err := ToAnyPublicKey(edKey.PubKey())
	require.NoError(t, err)

	values := map[string]bcs.Marshaler{
		"SingleKeyAuthenticator":               &SingleKeyAuthenticator{},
		"SingleKeyAuthenticator nil sig":       &SingleKeyAuthenticator{PubKey: edAny},
		"MultiKeyAuthenticator":                &MultiKeyAuthenticator{},
		"MultiKeyAuthenticator nil sig":        &MultiKeyAuthenticator{PubKey: &MultiKey{PubKeys: []*AnyPublicKey{edAny}, SignaturesRequired: 1}},
		"MultiKey nil entry":                   &MultiKey{PubKeys: []*AnyPublicKey{edAny, nil}, SignaturesRequired: 1},
		"MultiKeySignature nil entry":          &MultiKeySignature{Signatures: []*AnySignature{nil}},
		"AnyPublicKey":                         &AnyPublicKey{},
		"AnyPublicKey typed nil":               &AnyPublicKey{PubKey: (*Ed25519PublicKey)(nil)},
		"AnySignature":                         &AnySignature{},
		"AccountAuthenticator single key zero": &AccountAuthenticator{Variant: AccountAuthenticatorSingleSender, Auth: &SingleKeyAuthenticator{}},
		"AccountAuthenticator multi key zero":  &AccountAuthenticator{Variant: AccountAuthenticatorMultiKey, Auth: &MultiKeyAuthenticator{}},
	}
	for name, value := range values {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			require.NotPanics(t, func() {
				_, err := bcs.Serialize(value)
				require.Error(t, err)
			})
		})
	}

	// Nil receivers too.
	require.NotPanics(t, func() {
		_, err := bcs.Serialize((*SingleKeyAuthenticator)(nil))
		require.Error(t, err)
		_, err = bcs.Serialize((*MultiKey)(nil))
		require.Error(t, err)
	})
	assert.Nil(t, (&MultiKey{PubKeys: []*AnyPublicKey{nil}}).Bytes())
	assert.False(t, (*MultiKeyAuthenticator)(nil).Verify([]byte("msg")))
}

// Clear racing SignMessage on an SLH-DSA key must not be a data race (run with -race).
func TestSlhDsaPrivateKeyClearSignNoRace(t *testing.T) {
	t.Parallel()

	key, err := NewSlhDsaSha2128sPrivateKeyFromSeeds(bytes.Repeat([]byte{0x11}, SlhDsaSha2128sPrivateKeyLength))
	require.NoError(t, err)

	var wg sync.WaitGroup
	wg.Add(3)
	go func() {
		defer wg.Done()
		_, _ = key.SignMessage([]byte("race"))
	}()
	go func() {
		defer wg.Done()
		_ = key.Bytes()
		_ = key.PublicKey()
	}()
	go func() {
		defer wg.Done()
		key.Clear()
	}()
	wg.Wait()

	// After Clear the key is uninitialized.
	_, err = key.SignMessage([]byte("after clear"))
	require.Error(t, err)
	assert.Nil(t, key.Bytes())
}

// Clear racing SignMessage and Verify on an ML-DSA-44 key must not be a data race (run with -race).
func TestMlDsa44PrivateKeyClearSignNoRace(t *testing.T) {
	t.Parallel()

	key, err := NewMlDsa44PrivateKeyFromSeed(bytes.Repeat([]byte{0x11}, MlDsa44PrivateKeyLength))
	require.NoError(t, err)
	pub := key.PublicKey()
	sig, err := key.SignMessage([]byte("before clear"))
	require.NoError(t, err)

	var wg sync.WaitGroup
	wg.Add(4)
	go func() {
		defer wg.Done()
		_, _ = key.SignMessage([]byte("race"))
	}()
	go func() {
		defer wg.Done()
		_ = key.Bytes()
		_ = key.PublicKey()
		_, _ = key.ToAIP80()
	}()
	go func() {
		defer wg.Done()
		assert.True(t, pub.Verify([]byte("before clear"), sig))
	}()
	go func() {
		defer wg.Done()
		key.Clear()
	}()
	wg.Wait()

	// After Clear the key is uninitialized, while the previously obtained public key still verifies.
	_, err = key.SignMessage([]byte("after clear"))
	require.Error(t, err)
	assert.Nil(t, key.Bytes())
	assert.True(t, pub.Verify([]byte("before clear"), sig))
}
