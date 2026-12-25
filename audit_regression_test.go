package aptos

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/aptos-labs/aptos-go-sdk/bcs"
	"github.com/aptos-labs/aptos-go-sdk/crypto"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// json.Marshal of an account must not print its private key (Account.Signer is exported).
func TestAccountJSONDoesNotLeakPrivateKey(t *testing.T) {
	t.Parallel()

	account, err := NewEd25519Account()
	require.NoError(t, err)
	out, err := json.Marshal(account)
	require.ErrorIs(t, err, crypto.ErrPrivateKeyNotSerializable)
	assert.Empty(t, out)

	secpAccount, err := NewSecp256k1Account()
	require.NoError(t, err)
	out, err = json.Marshal(secpAccount)
	require.ErrorIs(t, err, crypto.ErrPrivateKeyNotSerializable)
	assert.Empty(t, out)

	mlDsaAccount, err := NewMlDsa44Account()
	require.NoError(t, err)
	out, err = json.Marshal(mlDsaAccount)
	require.ErrorIs(t, err, crypto.ErrPrivateKeyNotSerializable)
	assert.Empty(t, out)
}

// Signed transactions larger than 64 KiB are rejected when they are built and submitted.
func TestSignedTransactionSizeLimit(t *testing.T) {
	t.Parallel()

	sender, err := NewEd25519Account()
	require.NoError(t, err)

	withArg := func(argLen int) *RawTransaction {
		rawTxn := helperRawTransaction(t)
		rawTxn.Sender = sender.Address
		entry, ok := rawTxn.Payload.Payload.(*EntryFunction)
		require.True(t, ok)
		entry.Args = append(entry.Args, bytes.Repeat([]byte{0xAB}, argLen))
		return rawTxn
	}

	// Comfortably below the limit.
	small, err := withArg(1000).SignedTransaction(sender)
	require.NoError(t, err)
	require.NoError(t, small.CheckSize())

	// Over the limit.
	_, err = withArg(MaxTransactionSizeBytes).SignedTransaction(sender)
	require.ErrorIs(t, err, ErrTransactionTooLarge)

	// Built by hand (e.g. multi-agent / fee payer paths): CheckSize and submission reject it.
	big := withArg(MaxTransactionSizeBytes)
	auth, err := big.Sign(sender)
	require.NoError(t, err)
	txnAuth, err := NewTransactionAuthenticator(auth)
	require.NoError(t, err)
	signed := &SignedTransaction{Transaction: big, Authenticator: txnAuth}
	require.ErrorIs(t, signed.CheckSize(), ErrTransactionTooLarge)

	client, err := NewNodeClient("http://127.0.0.1:1", 4)
	require.NoError(t, err)
	_, err = client.SubmitTransaction(signed)
	require.ErrorIs(t, err, ErrTransactionTooLarge)
	_, err = client.BatchSubmitTransaction([]*SignedTransaction{small, signed})
	require.ErrorIs(t, err, ErrTransactionTooLarge)

	// Exactly at the limit is allowed: pad a transaction to 65536 bytes.
	smallBytes := len(mustSerialize(t, small))
	exact := withArg(1000 + MaxTransactionSizeBytes - smallBytes - 1) // -1: ULEB128 length grows by one byte
	exactSigned, err := exact.SignedTransaction(sender)
	require.NoError(t, err)
	assert.Len(t, mustSerialize(t, exactSigned), MaxTransactionSizeBytes)
}

func mustSerialize(t *testing.T, txn *SignedTransaction) []byte {
	t.Helper()
	out, err := bcs.Serialize(txn)
	require.NoError(t, err)
	return out
}

// 17-of-17 ML-DSA-44 MultiKey signed transactions fit under the 64 KiB cap,
// while 18-of-18 exceed it and are rejected with ErrTransactionTooLarge.
func TestSignedTransactionSizeLimit_MlDsa44MultiKey(t *testing.T) {
	t.Parallel()

	key, err := crypto.NewMlDsa44PrivateKeyFromSeed(bytes.Repeat([]byte{0x33}, crypto.MlDsa44PrivateKeyLength))
	require.NoError(t, err)
	anyPk := key.PublicKey().ToAnyPublicKey()

	buildMultiKey := func(n uint8) (*crypto.MultiKey, map[uint8]crypto.MessageSigner) {
		mk := &crypto.MultiKey{SignaturesRequired: n}
		signers := make(map[uint8]crypto.MessageSigner, n)
		for i := range n {
			mk.PubKeys = append(mk.PubKeys, anyPk)
			signers[i] = key
		}
		return mk, signers
	}

	// 17-of-17 fits within MaxTransactionSizeBytes (65,536).
	mk17, signers17 := buildMultiKey(17)
	signer17, err := crypto.NewMultiKeySigner(mk17, signers17)
	require.NoError(t, err)
	acct17, err := NewAccountFromSigner(signer17)
	require.NoError(t, err)
	raw17 := helperRawTransaction(t)
	raw17.Sender = acct17.Address
	signed17, err := raw17.SignedTransaction(acct17)
	require.NoError(t, err)
	require.NoError(t, signed17.CheckSize())
	require.NoError(t, signed17.Verify())
	assert.LessOrEqual(t, len(mustSerialize(t, signed17)), MaxTransactionSizeBytes)

	// 18-of-18 exceeds MaxTransactionSizeBytes (65,536) at both signer and txn level.
	mk18, signers18 := buildMultiKey(18)
	_, err = crypto.NewMultiKeySigner(mk18, signers18)
	require.ErrorIs(t, err, ErrTransactionTooLarge)
}
