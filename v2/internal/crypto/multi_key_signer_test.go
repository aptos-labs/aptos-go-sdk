package crypto

import (
	"testing"

	"github.com/aptos-labs/aptos-go-sdk/v2/internal/bcs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMultiKeySigner(t *testing.T) {
	t.Parallel()

	edKey, err := GenerateEd25519PrivateKey()
	require.NoError(t, err)
	secpKey, err := GenerateSecp256k1Key()
	require.NoError(t, err)
	otherKey, err := GenerateEd25519PrivateKey()
	require.NoError(t, err)

	edAny, err := ToAnyPublicKey(edKey.PubKey())
	require.NoError(t, err)
	secpAny, err := ToAnyPublicKey(secpKey.VerifyingKey())
	require.NoError(t, err)
	multiKey := &MultiKey{PubKeys: []*AnyPublicKey{edAny, secpAny}, SignaturesRequired: 1}

	// 1-of-2 signing with only the key at index 1.
	signer, err := NewMultiKeySigner(multiKey, map[uint8]MessageSigner{1: secpKey})
	require.NoError(t, err)
	assert.Equal(t, multiKey.AuthKey(), signer.AuthKey())
	assert.Equal(t, multiKey, signer.PubKey())

	msg := []byte("hello multi key")
	auth, err := signer.Sign(msg)
	require.NoError(t, err)
	assert.Equal(t, AccountAuthenticatorMultiKey, auth.Variant)
	assert.True(t, auth.Verify(msg))
	sig, ok := auth.Signature().(*MultiKeySignature)
	require.True(t, ok)
	assert.Equal(t, []uint8{1}, sig.Bitmap.Indices())

	// The authenticator survives a BCS round trip and still verifies.
	data, err := bcs.Serialize(auth)
	require.NoError(t, err)
	decoded := &AccountAuthenticator{}
	require.NoError(t, bcs.Deserialize(decoded, data))
	assert.True(t, decoded.Verify(msg))

	sim := signer.SimulationAuthenticator()
	require.NotNil(t, sim)
	assert.Equal(t, AccountAuthenticatorMultiKey, sim.Variant)

	// Both keys held: only SignaturesRequired (1) of them signs, the lowest index.
	signer, err = NewMultiKeySigner(multiKey, map[uint8]MessageSigner{1: secpKey, 0: edKey})
	require.NoError(t, err)
	auth, err = signer.Sign(msg)
	require.NoError(t, err)
	assert.True(t, auth.Verify(msg))
	sig, ok = auth.Signature().(*MultiKeySignature)
	require.True(t, ok)
	assert.Equal(t, []uint8{0}, sig.Bitmap.Indices())

	// Invalid configurations.
	_, err = NewMultiKeySigner(nil, map[uint8]MessageSigner{0: edKey})
	require.Error(t, err)
	_, err = NewMultiKeySigner(multiKey, map[uint8]MessageSigner{})
	require.Error(t, err)
	_, err = NewMultiKeySigner(multiKey, map[uint8]MessageSigner{2: edKey})
	require.Error(t, err)
	_, err = NewMultiKeySigner(multiKey, map[uint8]MessageSigner{0: otherKey})
	require.Error(t, err)
	_, err = NewMultiKeySigner(multiKey, map[uint8]MessageSigner{0: nil})
	require.Error(t, err)
	r1Key, err := GenerateSecp256r1Key()
	require.NoError(t, err)
	_, err = NewMultiKeySigner(multiKey, map[uint8]MessageSigner{0: r1Key})
	require.Error(t, err)
	_, err = NewMultiKeySigner(&MultiKey{PubKeys: []*AnyPublicKey{edAny}, SignaturesRequired: 2}, map[uint8]MessageSigner{0: edKey})
	require.Error(t, err)
	_, err = NewMultiKeySigner(&MultiKey{PubKeys: []*AnyPublicKey{edAny, secpAny}, SignaturesRequired: 2}, map[uint8]MessageSigner{0: edKey})
	require.Error(t, err)
}

func TestMultiKeySignerErrorPaths(t *testing.T) {
	t.Parallel()

	edKey, err := GenerateEd25519PrivateKey()
	require.NoError(t, err)
	slhKey, err := GenerateSlhDsaPrivateKey()
	require.NoError(t, err)
	edAny, err := ToAnyPublicKey(edKey.PubKey())
	require.NoError(t, err)
	slhAny, err := ToAnyPublicKey(slhKey.VerifyingKey())
	require.NoError(t, err)

	// A MultiKey with no public keys is rejected.
	_, err = NewMultiKeySigner(&MultiKey{SignaturesRequired: 1}, map[uint8]MessageSigner{0: edKey})
	require.ErrorContains(t, err, "number of public keys")

	// A held key that can no longer sign (here: an SLH-DSA key cleared after the
	// signer was built) fails the whole multi-key signature instead of producing
	// a partial one.
	multiKey := &MultiKey{PubKeys: []*AnyPublicKey{edAny, slhAny}, SignaturesRequired: 2}
	signer, err := NewMultiKeySigner(multiKey, map[uint8]MessageSigner{0: edKey, 1: slhKey})
	require.NoError(t, err)
	slhKey.Clear()
	_, err = signer.SignMessage([]byte("msg"))
	require.ErrorContains(t, err, "key 1 failed to sign")
	_, err = signer.Sign([]byte("msg"))
	require.ErrorContains(t, err, "not initialized")
}

func TestMultiKeySignerUninitialized(t *testing.T) {
	t.Parallel()

	for name, signer := range map[string]*MultiKeySigner{"zero value": {}, "nil": nil} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			sig, err := signer.SignMessage([]byte("msg"))
			require.ErrorIs(t, err, errUninitializedMultiKeySigner)
			assert.Nil(t, sig)

			auth, err := signer.Sign([]byte("msg"))
			require.ErrorIs(t, err, errUninitializedMultiKeySigner)
			assert.Nil(t, auth)

			assert.Nil(t, signer.SimulationAuthenticator())
			assert.Nil(t, signer.AuthKey())
			assert.Nil(t, signer.PubKey())
		})
	}
}

func TestMultiKeySignerMlDsa44PreferenceAndClear(t *testing.T) {
	t.Parallel()

	slhKey, err := GenerateSlhDsaPrivateKey()
	require.NoError(t, err)
	mlKey, err := GenerateMlDsa44PrivateKey()
	require.NoError(t, err)
	edKey, err := GenerateEd25519PrivateKey()
	require.NoError(t, err)

	slhAny, err := ToAnyPublicKey(slhKey.VerifyingKey())
	require.NoError(t, err)
	mlAny, err := ToAnyPublicKey(mlKey.VerifyingKey())
	require.NoError(t, err)
	edAny, err := ToAnyPublicKey(edKey.PubKey())
	require.NoError(t, err)

	// 1-of-3 with [SLH-DSA (7856B), ML-DSA-44 (2420B), Ed25519 (64B)] must pick Ed25519 (index 2).
	mk3 := &MultiKey{PubKeys: []*AnyPublicKey{slhAny, mlAny, edAny}, SignaturesRequired: 1}
	signer3, err := NewMultiKeySigner(mk3, map[uint8]MessageSigner{0: slhKey, 1: mlKey, 2: edKey})
	require.NoError(t, err)
	auth, err := signer3.Sign([]byte("msg"))
	require.NoError(t, err)
	assert.True(t, auth.Verify([]byte("msg")))
	sig, ok := auth.Signature().(*MultiKeySignature)
	require.True(t, ok)
	assert.Equal(t, []uint8{2}, sig.Bitmap.Indices())

	// 1-of-2 with [SLH-DSA (7856B), ML-DSA-44 (2420B)] must pick ML-DSA-44 (index 1).
	mk2 := &MultiKey{PubKeys: []*AnyPublicKey{slhAny, mlAny}, SignaturesRequired: 1}
	signer2, err := NewMultiKeySigner(mk2, map[uint8]MessageSigner{0: slhKey, 1: mlKey})
	require.NoError(t, err)
	auth2, err := signer2.Sign([]byte("msg"))
	require.NoError(t, err)
	assert.True(t, auth2.Verify([]byte("msg")))
	sig2, ok := auth2.Signature().(*MultiKeySignature)
	require.True(t, ok)
	assert.Equal(t, []uint8{1}, sig2.Bitmap.Indices())

	// Clearing the ML-DSA-44 key fails signing cleanly.
	mlKey.Clear()
	_, err = signer2.SignMessage([]byte("msg"))
	require.ErrorContains(t, err, "key 1 failed to sign")
}
