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
