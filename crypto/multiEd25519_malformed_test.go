package crypto

import (
	"crypto/ed25519"
	"testing"

	"github.com/aptos-labs/aptos-go-sdk/bcs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A malformed (short, empty, or non-conforming-length) MultiEd25519 public key
// or signature must set a deserializer error, never panic. Before the length
// guards in FromBytes, an empty public key indexed bytes[-1] (index out of
// range) and a short signature sliced bytes[len-4:] with a negative lower bound
// (slice bounds out of range), both reachable from untrusted BCS input.
func TestMultiEd25519PublicKey_MalformedDoesNotPanic(t *testing.T) {
	// payload is the raw inner byte string; the BCS wire form is Uleb128(len)+payload.
	cases := map[string][]byte{
		"empty":                   {},
		"one byte (zero keys ok)": {0x00}, // N=0: valid, threshold byte only
		"non-conforming length 5": {1, 2, 3, 4, 5},
		"exactly one key no thr":  make([]byte, ed25519.PublicKeySize), // 32: (32-1)%32 != 0
	}
	for name, payload := range cases {
		t.Run(name, func(t *testing.T) {
			ser := bcs.Serializer{}
			ser.WriteBytes(payload)
			require.NoError(t, ser.Error())

			des := bcs.NewDeserializer(ser.ToBytes())
			var pk MultiEd25519PublicKey
			assert.NotPanics(t, func() { pk.UnmarshalBCS(des) })

			// The single valid case (N=0) decodes; every malformed case errors.
			if name == "one byte (zero keys ok)" {
				assert.NoError(t, des.Error())
			} else {
				assert.Error(t, des.Error())
			}
		})
	}
}

func TestMultiEd25519Signature_MalformedDoesNotPanic(t *testing.T) {
	cases := map[string][]byte{
		"empty":                    {},
		"shorter than bitmap":      {0x01, 0x02},
		"bitmap only (zero sigs)":  make([]byte, MultiEd25519BitmapLen), // 4: valid, N=0
		"non-conforming length 10": make([]byte, 10),
	}
	for name, payload := range cases {
		t.Run(name, func(t *testing.T) {
			ser := bcs.Serializer{}
			ser.WriteBytes(payload)
			require.NoError(t, ser.Error())

			des := bcs.NewDeserializer(ser.ToBytes())
			var sig MultiEd25519Signature
			assert.NotPanics(t, func() { sig.UnmarshalBCS(des) })

			if name == "bitmap only (zero sigs)" {
				assert.NoError(t, des.Error())
			} else {
				assert.Error(t, des.Error())
			}
		})
	}
}
