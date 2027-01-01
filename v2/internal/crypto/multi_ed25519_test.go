package crypto

import (
	"bytes"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMultiEd25519_FromBytes_Malformed(t *testing.T) {
	t.Parallel()
	key, err := GenerateEd25519PrivateKey()
	require.NoError(t, err)
	oneKey := key.PubKey().Bytes()

	for name, data := range map[string][]byte{
		"empty":                    {},
		"no threshold":             oneKey,
		"zero threshold":           append(slices.Clone(oneKey), 0),
		"threshold above keys":     append(slices.Clone(oneKey), 2),
		"extra bytes":              append(slices.Clone(oneKey), 1, 1),
		"more than the 32 allowed": append(bytes.Repeat(oneKey, 33), 1),
	} {
		require.Error(t, (&MultiEd25519PublicKey{}).FromBytes(data), name)
	}
	require.NoError(t, (&MultiEd25519PublicKey{}).FromBytes(append(slices.Clone(oneKey), 1)))

	for _, size := range []int{0, 1, 3, 64, 67, 69} {
		require.Error(t, (&MultiEd25519Signature{}).FromBytes(make([]byte, size)), "%d bytes", size)
	}
	require.NoError(t, (&MultiEd25519Signature{}).FromBytes(make([]byte, 68)))
}

// The same rules as on-chain: every signature must be valid and have a bit set for an existing key
func TestMultiEd25519PublicKey_Verify_Strict(t *testing.T) {
	t.Parallel()
	message := []byte("message")
	publicKey := &MultiEd25519PublicKey{SignaturesRequired: 1}
	signatures := make([]*Ed25519Signature, 2)
	for i := range signatures {
		key, err := GenerateEd25519PrivateKey()
		require.NoError(t, err)
		publicKey.PubKeys = append(publicKey.PubKeys, &Ed25519PublicKey{Inner: key.PubKey().Bytes()})
		sig, err := key.SignMessage(message)
		require.NoError(t, err)
		signatures[i] = &Ed25519Signature{Inner: [64]byte(sig.Bytes())}
	}
	verify := func(bitmap byte, sigs ...*Ed25519Signature) bool {
		return publicKey.Verify(message, &MultiEd25519Signature{Signatures: sigs, Bitmap: [MultiEd25519BitmapLen]byte{bitmap}})
	}

	assert.True(t, verify(0b1000_0000, signatures[0]))
	assert.True(t, verify(0b1100_0000, signatures...))
	assert.False(t, verify(0), "no signatures")
	assert.False(t, verify(0b1100_0000, signatures[0], signatures[0]), "invalid extra signature")
	assert.False(t, verify(0b1000_0000, signatures...), "signature without a bit")
	assert.False(t, verify(0b1010_0000, signatures...), "bit without a key")

	publicKey.SignaturesRequired = 0
	assert.False(t, verify(0), "zero threshold")
}
