package aptos

import (
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/aptos-labs/aptos-go-sdk/bcs"
	"github.com/aptos-labs/aptos-go-sdk/crypto"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A 42 byte entry function that claims to have 2^32-1 arguments used to run out of memory, which can't be recovered
func TestEntryFunction_UnmarshalBCS_UntrustedLength(t *testing.T) {
	t.Parallel()
	ser := &bcs.Serializer{}
	AccountOne.MarshalBCS(ser)
	ser.WriteString("m")
	ser.WriteString("f")
	ser.Uleb128(0)
	ser.Uleb128(0xffffffff)
	data := ser.ToBytes()
	require.Len(t, data, 42)

	var payload EntryFunction
	require.Error(t, bcs.Deserialize(&payload, data))
}

func TestEntryFunction_BCSRoundTrip(t *testing.T) {
	t.Parallel()
	for _, args := range [][][]byte{{}, {{1, 2}, {}, {3}}} {
		payload := EntryFunction{Module: ModuleId{Address: AccountOne, Name: "m"}, Function: "f", ArgTypes: []TypeTag{}, Args: args}
		data, err := bcs.Serialize(&payload)
		require.NoError(t, err)
		var decoded EntryFunction
		require.NoError(t, bcs.Deserialize(&decoded, data))
		assert.Equal(t, payload, decoded)
	}
}

func TestScriptArgument_Malformed(t *testing.T) {
	t.Parallel()
	for name, arg := range map[string]*ScriptArgument{
		"serialized wrong type": {Variant: ScriptArgumentSerialized, Value: uint8(1)},
		"serialized nil":        {Variant: ScriptArgumentSerialized, Value: (*bcs.Serialized)(nil)},
		"unknown variant":       {Variant: 10, Value: uint8(1)},
		"negative u128":         {Variant: ScriptArgumentU128, Value: *big.NewInt(-5)},
		"oversized u256":        {Variant: ScriptArgumentU256, Value: *new(big.Int).Lsh(big.NewInt(1), 256)},
	} {
		_, err := bcs.Serialize(arg)
		require.Error(t, err, name)
	}

	var arg ScriptArgument
	require.ErrorContains(t, bcs.Deserialize(&arg, []byte{10}), "unknown script argument variant")
}

func TestIndexerClient_GetProcessorStatus_Unknown(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"processor_status":[]}}`))
	}))
	defer server.Close()

	_, err := NewIndexerClient(server.Client(), server.URL).GetProcessorStatus("missing")
	require.ErrorContains(t, err, "missing")
}

// The bytes of the authenticator are the variant, the public keys and threshold, and the signatures and bitmap
func TestMultiEd25519TransactionAuthenticator_BCS(t *testing.T) {
	t.Parallel()
	signers := make([]*crypto.Ed25519PrivateKey, 3)
	publicKey := &crypto.MultiEd25519PublicKey{SignaturesRequired: 2}
	for i := range signers {
		key, err := crypto.GenerateEd25519PrivateKey()
		require.NoError(t, err)
		signers[i] = key
		publicKey.PubKeys = append(publicKey.PubKeys, &crypto.Ed25519PublicKey{Inner: key.PubKey().Bytes()})
	}

	payload := TransactionPayload{Payload: &EntryFunction{Module: ModuleId{Address: AccountOne, Name: "aptos_account"}, Function: "transfer", ArgTypes: []TypeTag{}, Args: [][]byte{}}}
	rawTxn := &RawTransaction{Sender: AccountAddress(*publicKey.AuthKey()), Payload: payload, ChainId: 4}
	message, err := rawTxn.SigningMessage()
	require.NoError(t, err)

	signature := &crypto.MultiEd25519Signature{Bitmap: [crypto.MultiEd25519BitmapLen]byte{0b1010_0000}}
	expected := append([]byte{1, 97}, publicKey.Bytes()...)
	expected = append(expected, 0x84, 1)
	for _, i := range []int{0, 2} {
		sig, err := signers[i].SignMessage(message)
		require.NoError(t, err)
		signature.Signatures = append(signature.Signatures, &crypto.Ed25519Signature{Inner: [64]byte(sig.Bytes())})
		expected = append(expected, sig.Bytes()...)
	}
	expected = append(expected, 0b1010_0000, 0, 0, 0)

	signedTxn, err := rawTxn.SignedTransactionWithAuthenticator(&crypto.AccountAuthenticator{
		Variant: crypto.AccountAuthenticatorMultiEd25519,
		Auth:    &crypto.MultiEd25519Authenticator{PubKey: publicKey, Sig: signature},
	})
	require.NoError(t, err)
	require.NoError(t, signedTxn.Verify())

	data, err := bcs.Serialize(signedTxn.Authenticator)
	require.NoError(t, err)
	assert.Equal(t, expected, data)

	data, err = bcs.Serialize(signedTxn)
	require.NoError(t, err)
	var decoded SignedTransaction
	require.NoError(t, bcs.Deserialize(&decoded, data))
	require.NoError(t, decoded.Verify())
}
