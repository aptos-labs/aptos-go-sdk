package crypto

import (
	"errors"
	"testing"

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
	_, err = NewMultiKeySigner(&MultiKey{PubKeys: []*AnyPublicKey{edAny}, SignaturesRequired: 2}, map[uint8]MessageSigner{0: edKey})
	require.Error(t, err)
	_, err = NewMultiKeySigner(&MultiKey{PubKeys: []*AnyPublicKey{edAny, secpAny}, SignaturesRequired: 2}, map[uint8]MessageSigner{0: edKey})
	require.Error(t, err)
}

func TestMultiKeySignerErrorPaths(t *testing.T) {
	t.Parallel()

	edKey, err := GenerateEd25519PrivateKey()
	require.NoError(t, err)
	edAny, err := ToAnyPublicKey(edKey.PubKey())
	require.NoError(t, err)

	// A MultiKey with no public keys is rejected.
	_, err = NewMultiKeySigner(&MultiKey{SignaturesRequired: 1}, map[uint8]MessageSigner{0: edKey})
	require.ErrorContains(t, err, "number of public keys")

	// A signer whose key type cannot be expressed as an AnyPublicKey is rejected.
	multiKey := &MultiKey{PubKeys: []*AnyPublicKey{edAny}, SignaturesRequired: 1}
	_, err = NewMultiKeySigner(multiKey, map[uint8]MessageSigner{0: unknownSigner{}})
	require.ErrorContains(t, err, "unsupported signer type")

	// A held key that fails to sign fails the whole multi-key signature.
	signErr := errors.New("hardware key unavailable")
	failing := &wrappedMessageSigner{inner: edKey, signErr: signErr}
	signer, err := NewMultiKeySigner(multiKey, map[uint8]MessageSigner{0: failing})
	require.NoError(t, err)
	_, err = signer.SignMessage([]byte("msg"))
	require.ErrorIs(t, err, signErr)
	require.ErrorContains(t, err, "key 0 failed to sign")
	_, err = signer.Sign([]byte("msg"))
	require.ErrorIs(t, err, signErr)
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
