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

// 17-of-17 ML-DSA-44 MultiKey signed transactions fit under the 64 KiB cap,
// while 18-of-18 exceed it and are rejected with ErrTransactionTooLarge.
func TestSignedTransactionSizeLimit_MlDsa44MultiKey(t *testing.T) {
	t.Parallel()

	key, err := NewMlDsa44PrivateKeyFromSeed(bytes.Repeat([]byte{0x33}, MlDsa44PrivateKeySize))
	require.NoError(t, err)
	anyPk := key.PublicKey().ToAnyPublicKey()

	buildMultiKey := func(n uint8) (*MultiKey, map[uint8]MessageSigner) {
		mk := &MultiKey{SignaturesRequired: n}
		signers := make(map[uint8]MessageSigner, n)
		for i := range n {
			mk.PubKeys = append(mk.PubKeys, anyPk)
			signers[i] = key
		}
		return mk, signers
	}

	// 17-of-17 fits within MaxTransactionSizeBytes (65,536).
	mk17, signers17 := buildMultiKey(17)
	signer17, err := NewMultiKeySigner(mk17, signers17)
	require.NoError(t, err)
	var senderAddr AccountAddress
	copy(senderAddr[:], signer17.AuthKey()[:])
	raw17 := makeRawTxn(senderAddr)
	signed17, err := SignTransaction(signer17, raw17)
	require.NoError(t, err)
	require.NoError(t, signed17.CheckSize())
	rawBytes17, err := signed17.Bytes()
	require.NoError(t, err)
	assert.LessOrEqual(t, len(rawBytes17), MaxTransactionSizeBytes)
	msg17, err := raw17.SigningMessage()
	require.NoError(t, err)
	assert.True(t, signed17.Authenticator.Verify(msg17))

	// 18-of-18 exceeds MaxTransactionSizeBytes (65,536).
	mk18, signers18 := buildMultiKey(18)
	_, err = NewMultiKeySigner(mk18, signers18)
	require.ErrorIs(t, err, ErrTransactionTooLarge)
}
