package crypto

import (
	"errors"
	"testing"

	"github.com/aptos-labs/aptos-go-sdk/bcs"
	"github.com/aptos-labs/aptos-go-sdk/internal/util"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testAuthKey = "0x1234567890abcdef1234567890abcdef1234567890abcdef1234567890abcdef"

func TestAuthenticationKey_CryptoMaterial(t *testing.T) {
	t.Parallel()
	authKeyBytes, err := util.ParseHex(testAuthKey)
	require.NoError(t, err)

	authKeyFromString := &AuthenticationKey{}
	err = authKeyFromString.FromHex(testAuthKey)
	require.NoError(t, err)

	authKeyFromBytes := &AuthenticationKey{}
	err = authKeyFromBytes.FromBytes(authKeyBytes)
	require.NoError(t, err)

	assert.Equal(t, authKeyFromString, authKeyFromBytes)

	derivedBytes := authKeyFromString.Bytes()
	assert.Equal(t, authKeyBytes, derivedBytes)
	hexString := authKeyFromString.ToHex()
	assert.Equal(t, testAuthKey, hexString)
}

func TestAuthenticationKey_CryptoMaterialError(t *testing.T) {
	t.Parallel()
	authKey := &AuthenticationKey{}
	err := authKey.FromHex("0x123456")
	require.Error(t, err) // Not long enough

	err = authKey.FromHex("abcde")
	require.Error(t, err) // Not a string
}

// unserializableVerifyingKey has key bytes but fails BCS serialization.
type unserializableVerifyingKey struct {
	Ed25519PublicKey
}

func (*unserializableVerifyingKey) MarshalBCS(ser *bcs.Serializer) {
	ser.SetError(errors.New("cannot serialize"))
}

func TestDeriveAuthenticationKeyRejectsUninitializedAndUnserializableKeys(t *testing.T) {
	t.Parallel()

	// A zero-value Ed25519 public key has no bytes and must not yield an auth key.
	_, err := DeriveAuthenticationKey(&Ed25519PublicKey{})
	require.ErrorContains(t, err, "*crypto.Ed25519PublicKey is not initialized")

	// Serialization errors of an AnyPublicKey are surfaced rather than ignored.
	edKey, err := GenerateEd25519PrivateKey()
	require.NoError(t, err)
	edPub, ok := edKey.PubKey().(*Ed25519PublicKey)
	require.True(t, ok)
	bad := &unserializableVerifyingKey{Ed25519PublicKey: *edPub}
	_, err = DeriveAuthenticationKey(&AnyPublicKey{Variant: AnyPublicKeyVariantEd25519, PubKey: bad})
	require.ErrorContains(t, err, "cannot serialize")
}
