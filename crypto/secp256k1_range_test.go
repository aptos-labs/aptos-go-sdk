package crypto

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSecp256k1PrivateKey_Range(t *testing.T) {
	t.Parallel()
	const order = "fffffffffffffffffffffffffffffffebaaedce6af48a03bbfd25e8cd03641"
	for hex, valid := range map[string]bool{
		"0x0000000000000000000000000000000000000000000000000000000000000000": false,
		"0x0000000000000000000000000000000000000000000000000000000000000001": true,
		"0x" + order + "40": true,
		"0x" + order + "41": false,
		"0x" + order + "42": false,
		"0xffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff": false,
	} {
		for _, prefix := range []string{"", "secp256k1-priv-"} {
			key := &Secp256k1PrivateKey{}
			err := key.FromHex(prefix + hex)
			if valid {
				require.NoError(t, err, hex)
				require.Equal(t, hex, key.ToHex())
			} else {
				require.Error(t, err, hex)
			}
		}
	}
}
