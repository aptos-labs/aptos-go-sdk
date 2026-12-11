package aptos

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Signed transactions larger than 64 KiB are rejected when they are built and
// submitted, before anything is sent to the node.
func TestSignedTransactionSizeLimit(t *testing.T) {
	t.Parallel()

	key, err := GenerateEd25519PrivateKey()
	require.NoError(t, err)

	withArg := func(argLen int) *RawTransaction {
		txn := makeRawTxn(AccountOne)
		payload, ok := txn.Payload.(*EntryFunctionPayload)
		require.True(t, ok)
		payload.Args = []any{bytes.Repeat([]byte{0xAB}, argLen)}
		return txn
	}

	small, err := SignTransaction(key, withArg(1000))
	require.NoError(t, err)
	require.NoError(t, small.CheckSize())

	_, err = SignTransaction(key, withArg(MaxTransactionSizeBytes))
	require.ErrorIs(t, err, ErrTransactionTooLarge)

	big := withArg(MaxTransactionSizeBytes)
	msg, err := big.SigningMessage()
	require.NoError(t, err)
	auth, err := key.Sign(msg)
	require.NoError(t, err)
	_, err = NewSingleSenderSignedTransaction(big, auth)
	require.ErrorIs(t, err, ErrTransactionTooLarge)
	_, err = NewMultiAgentSignedTransaction(big, auth, nil, nil)
	require.ErrorIs(t, err, ErrTransactionTooLarge)
	_, err = NewFeePayerSignedTransaction(big, auth, nil, nil, AccountTwo, auth)
	require.ErrorIs(t, err, ErrTransactionTooLarge)

	// Built by hand: CheckSize and submission reject it without contacting the node.
	signed := &SignedTransaction{Transaction: big, Authenticator: &SingleSenderAuthenticator{Sender: auth}}
	require.ErrorIs(t, signed.CheckSize(), ErrTransactionTooLarge)

	var requests atomic.Int32
	client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(SubmitResult{Hash: "0x1"})
	}))
	_, err = client.SubmitTransaction(context.Background(), signed)
	require.ErrorIs(t, err, ErrTransactionTooLarge)
	_, err = client.BatchSubmitTransaction(context.Background(), []*SignedTransaction{small, signed})
	require.ErrorIs(t, err, ErrTransactionTooLarge)
	assert.Zero(t, requests.Load())

	// Exactly at the limit is allowed.
	smallBytes, err := small.Bytes()
	require.NoError(t, err)
	exact, err := SignTransaction(key, withArg(1000+MaxTransactionSizeBytes-len(smallBytes)-2)) // -2: the vector<u8> and argument ULEB128 lengths each grow by one byte
	require.NoError(t, err)
	exactBytes, err := exact.Bytes()
	require.NoError(t, err)
	assert.Len(t, exactBytes, MaxTransactionSizeBytes)
	_, err = client.SubmitTransaction(context.Background(), exact)
	require.NoError(t, err)
}
