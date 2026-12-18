package crypto

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSingleSigner_EmptySignature_Ed25519(t *testing.T) {
	t.Parallel()
	key, err := GenerateEd25519PrivateKey()
	require.NoError(t, err)

	signer := NewSingleSigner(key)
	emptySig := signer.EmptySignature()
	require.NotNil(t, emptySig)
	assert.Equal(t, AnySignatureVariantEd25519, emptySig.Variant)
	_, ok := emptySig.Signature.(*Ed25519Signature)
	assert.True(t, ok)
}

func TestSingleSigner_EmptySignature_Secp256k1(t *testing.T) {
	t.Parallel()
	key, err := GenerateSecp256k1Key()
	require.NoError(t, err)

	signer := NewSingleSigner(key)
	emptySig := signer.EmptySignature()
	require.NotNil(t, emptySig)
	assert.Equal(t, AnySignatureVariantSecp256k1, emptySig.Variant)
	_, ok := emptySig.Signature.(*Secp256k1Signature)
	assert.True(t, ok)
}

func TestSingleSigner_SimulationAuthenticator_Ed25519(t *testing.T) {
	t.Parallel()
	key, err := GenerateEd25519PrivateKey()
	require.NoError(t, err)

	signer := NewSingleSigner(key)
	auth := signer.SimulationAuthenticator()
	require.NotNil(t, auth)
	assert.Equal(t, AccountAuthenticatorSingleSender, auth.Variant)

	singleKeyAuth, ok := auth.Auth.(*SingleKeyAuthenticator)
	require.True(t, ok)
	assert.NotNil(t, singleKeyAuth.PubKey)
	assert.NotNil(t, singleKeyAuth.Sig)
}

func TestSingleSigner_SimulationAuthenticator_Secp256k1(t *testing.T) {
	t.Parallel()
	key, err := GenerateSecp256k1Key()
	require.NoError(t, err)

	signer := NewSingleSigner(key)
	auth := signer.SimulationAuthenticator()
	require.NotNil(t, auth)
	assert.Equal(t, AccountAuthenticatorSingleSender, auth.Variant)

	singleKeyAuth, ok := auth.Auth.(*SingleKeyAuthenticator)
	require.True(t, ok)
	assert.Equal(t, AnySignatureVariantSecp256k1, singleKeyAuth.Sig.Variant)
}

func TestSingleSigner_SignatureVariant(t *testing.T) {
	t.Parallel()

	t.Run("Ed25519", func(t *testing.T) {
		t.Parallel()
		key, err := GenerateEd25519PrivateKey()
		require.NoError(t, err)
		signer := NewSingleSigner(key)
		assert.Equal(t, AnySignatureVariantEd25519, signer.SignatureVariant())
	})

	t.Run("Secp256k1", func(t *testing.T) {
		t.Parallel()
		key, err := GenerateSecp256k1Key()
		require.NoError(t, err)
		signer := NewSingleSigner(key)
		assert.Equal(t, AnySignatureVariantSecp256k1, signer.SignatureVariant())
	})
}

// customEd25519Signer is a MessageSigner that is not one of the SDK key types
// (e.g. an HSM-backed signer) but exposes an Ed25519 verifying key.
type customEd25519Signer struct {
	inner *Ed25519PrivateKey
}

func (c *customEd25519Signer) SignMessage(msg []byte) (Signature, error) {
	return c.inner.SignMessage(msg)
}
func (c *customEd25519Signer) EmptySignature() Signature  { return c.inner.EmptySignature() }
func (c *customEd25519Signer) VerifyingKey() VerifyingKey { return c.inner.VerifyingKey() }

// unknownSigner exposes a verifying key type that AnyPublicKey does not support.
type unknownSigner struct{}

func (unknownSigner) SignMessage([]byte) (Signature, error) { return &Ed25519Signature{}, nil }
func (unknownSigner) EmptySignature() Signature             { return &Ed25519Signature{} }
func (unknownSigner) VerifyingKey() VerifyingKey            { return &AnyPublicKey{} }

func TestSingleSignerVariantForCustomAndUnknownSigners(t *testing.T) {
	t.Parallel()
	edKey, err := GenerateEd25519PrivateKey()
	require.NoError(t, err)

	// Custom signers are labeled from their verifying key type.
	custom := NewSingleSigner(&customEd25519Signer{inner: edKey})
	assert.Equal(t, AnySignatureVariantEd25519, custom.SignatureVariant())
	pub, ok := custom.PubKey().(*AnyPublicKey)
	require.True(t, ok)
	assert.Equal(t, AnyPublicKeyVariantEd25519, pub.Variant)
	auth, err := custom.Sign([]byte("hello"))
	require.NoError(t, err)
	assert.True(t, auth.Verify([]byte("hello")))
	assert.Equal(t, NewSingleSigner(edKey).AuthKey(), custom.AuthKey())

	// Unknown key types are an explicit failure instead of being mislabeled Ed25519.
	unknown := NewSingleSigner(unknownSigner{})
	_, err = unknown.SignMessage([]byte("hello"))
	require.Error(t, err)
	_, err = unknown.Sign([]byte("hello"))
	require.Error(t, err)
	assert.Nil(t, unknown.PubKey())
	assert.Nil(t, unknown.SimulationAuthenticator())
	assert.Equal(t, &AuthenticationKey{}, unknown.AuthKey())
	assert.Panics(t, func() { unknown.SignatureVariant() })
}

// wrappedMessageSigner is a custom MessageSigner (not one of the SDK's concrete key
// types) that forwards to inner, optionally failing to sign.
type wrappedMessageSigner struct {
	inner   MessageSigner
	signErr error
}

func (w *wrappedMessageSigner) SignMessage(msg []byte) (Signature, error) {
	if w.signErr != nil {
		return nil, w.signErr
	}
	return w.inner.SignMessage(msg)
}
func (w *wrappedMessageSigner) EmptySignature() Signature  { return w.inner.EmptySignature() }
func (w *wrappedMessageSigner) VerifyingKey() VerifyingKey { return w.inner.VerifyingKey() }

func TestSingleSignerVariantForCustomSecp256k1AndSlhDsaSigners(t *testing.T) {
	t.Parallel()
	secpKey, err := GenerateSecp256k1Key()
	require.NoError(t, err)
	slhKey := testSlhDsaPrivateKey(t)
	mlDsaKey := testMlDsa44PrivateKey(t)

	tests := []struct {
		name       string
		inner      MessageSigner
		sigVariant AnySignatureVariant
		pubVariant AnyPublicKeyVariant
	}{
		{"secp256k1", secpKey, AnySignatureVariantSecp256k1, AnyPublicKeyVariantSecp256k1},
		{"slh-dsa", slhKey, AnySignatureVariantSlhDsaSha2128s, AnyPublicKeyVariantSlhDsaSha2128s},
		{"ml-dsa-44", mlDsaKey, AnySignatureVariantMlDsa44, AnyPublicKeyVariantMlDsa44},
	}
	for _, tt := range tests {
		custom := NewSingleSigner(&wrappedMessageSigner{inner: tt.inner})
		assert.Equal(t, tt.sigVariant, custom.SignatureVariant(), tt.name)
		pub, ok := custom.PubKey().(*AnyPublicKey)
		require.True(t, ok, tt.name)
		assert.Equal(t, tt.pubVariant, pub.Variant, tt.name)
		// The custom wrapper derives the same account as the wrapped key.
		assert.Equal(t, NewSingleSigner(tt.inner).AuthKey(), custom.AuthKey(), tt.name)
	}

	// A custom secp256k1 signer produces a verifiable SingleKey authenticator.
	custom := NewSingleSigner(&wrappedMessageSigner{inner: secpKey})
	auth, err := custom.Sign([]byte("hello"))
	require.NoError(t, err)
	assert.True(t, auth.Verify([]byte("hello")))
}

func TestSingleSignerWithoutInnerSigner(t *testing.T) {
	t.Parallel()
	for name, signer := range map[string]*SingleSigner{
		"nil inner":    NewSingleSigner(nil),
		"nil receiver": nil,
	} {
		_, err := signer.SignMessage([]byte("hello"))
		require.ErrorContains(t, err, "no inner signer", name)
		_, err = signer.publicKeyVariant()
		require.ErrorContains(t, err, "no inner signer", name)
	}
	assert.Nil(t, NewSingleSigner(nil).PubKey())
}
