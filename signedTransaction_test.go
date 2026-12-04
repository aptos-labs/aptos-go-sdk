package aptos

import (
	"strings"
	"testing"

	"github.com/aptos-labs/aptos-go-sdk/bcs"
	"github.com/aptos-labs/aptos-go-sdk/crypto"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSignedTransaction_Verify(t *testing.T) {
	t.Parallel()

	rawTxn := helperRawTransaction(t)

	account, err := NewEd25519Account()
	require.NoError(t, err)

	signedTxn, err := rawTxn.SignedTransaction(account)
	require.NoError(t, err)
	require.NotNil(t, signedTxn)

	// A correctly signed transaction should verify without error.
	err = signedTxn.Verify()
	assert.NoError(t, err)
}

func TestSignedTransaction_Hash(t *testing.T) {
	t.Parallel()

	rawTxn := helperRawTransaction(t)

	account, err := NewEd25519Account()
	require.NoError(t, err)

	signedTxn, err := rawTxn.SignedTransaction(account)
	require.NoError(t, err)

	hash, err := signedTxn.Hash()
	require.NoError(t, err)
	require.NotEmpty(t, hash)

	// The hash should be a hex string starting with "0x".
	assert.True(t, strings.HasPrefix(hash, "0x"), "hash should start with 0x")

	// Calling Hash() again should return the same value (deterministic).
	hash2, err := signedTxn.Hash()
	require.NoError(t, err)
	assert.Equal(t, hash, hash2)
}

func TestSignedTransaction_BCS_RoundTrip(t *testing.T) {
	t.Parallel()

	rawTxn := helperRawTransaction(t)

	account, err := NewEd25519Account()
	require.NoError(t, err)

	signedTxn, err := rawTxn.SignedTransaction(account)
	require.NoError(t, err)

	serialized, err := bcs.Serialize(signedTxn)
	require.NoError(t, err)
	require.NotEmpty(t, serialized)

	deserialized := &SignedTransaction{}
	err = bcs.Deserialize(deserialized, serialized)
	require.NoError(t, err)

	// Verify the deserialized transaction fields match.
	assert.Equal(t, signedTxn.Transaction.Sender, deserialized.Transaction.Sender)
	assert.Equal(t, signedTxn.Transaction.SequenceNumber, deserialized.Transaction.SequenceNumber)
	assert.Equal(t, signedTxn.Transaction.MaxGasAmount, deserialized.Transaction.MaxGasAmount)
	assert.Equal(t, signedTxn.Transaction.GasUnitPrice, deserialized.Transaction.GasUnitPrice)
	assert.Equal(t, signedTxn.Transaction.ExpirationTimestampSeconds, deserialized.Transaction.ExpirationTimestampSeconds)
	assert.Equal(t, signedTxn.Transaction.ChainId, deserialized.Transaction.ChainId)
	assert.Equal(t, signedTxn.Authenticator.Variant, deserialized.Authenticator.Variant)

	// Full round-trip: re-serialize and compare bytes.
	reserialized, err := bcs.Serialize(deserialized)
	require.NoError(t, err)
	assert.Equal(t, serialized, reserialized)

	// The deserialized transaction should also verify correctly.
	err = deserialized.Verify()
	assert.NoError(t, err)
}

func TestSignedTransaction_Verify_MultiAgentAndFeePayer(t *testing.T) {
	t.Parallel()

	sender, err := NewEd25519Account()
	require.NoError(t, err)
	secondary, err := NewEd25519SingleSenderAccount()
	require.NoError(t, err)
	feePayer, err := NewEd25519Account()
	require.NoError(t, err)

	rawTxn := helperRawTransaction(t)
	rawTxn.Sender = sender.Address

	// Multi-agent: signers sign the RawTransactionWithData, not the RawTransaction.
	multiAgent := NewMultiAgentRawTransactionWithData(rawTxn, []AccountAddress{secondary.Address})
	senderAuth, err := multiAgent.Sign(sender)
	require.NoError(t, err)
	secondaryAuth, err := multiAgent.Sign(secondary)
	require.NoError(t, err)
	signed, ok := multiAgent.ToMultiAgentSignedTransaction(senderAuth, []crypto.AccountAuthenticator{*secondaryAuth})
	require.True(t, ok)
	require.NoError(t, signed.Verify())

	// A signature over the plain RawTransaction must not verify as multi-agent.
	wrongAuth, err := rawTxn.Sign(sender)
	require.NoError(t, err)
	signed, ok = multiAgent.ToMultiAgentSignedTransaction(wrongAuth, []crypto.AccountAuthenticator{*secondaryAuth})
	require.True(t, ok)
	require.Error(t, signed.Verify())

	// Fee payer: the sender may sign over the fee payer address or the zero address,
	// the fee payer must sign over its own address.
	withFeePayer := NewFeePayerRawTransactionWithData(rawTxn, feePayer.Address, nil)
	withZero := NewFeePayerRawTransactionWithData(rawTxn, AccountZero, nil)
	feePayerAuth, err := withFeePayer.Sign(feePayer)
	require.NoError(t, err)
	for _, senderTxn := range []*RawTransactionWithData{withFeePayer, withZero} {
		senderAuth, err := senderTxn.Sign(sender)
		require.NoError(t, err)
		signed, ok := withFeePayer.ToFeePayerSignedTransaction(senderAuth, feePayerAuth, nil)
		require.True(t, ok)
		require.NoError(t, signed.Verify())
	}

	senderAuth, err = withFeePayer.Sign(sender)
	require.NoError(t, err)
	zeroFeePayerAuth, err := withZero.Sign(feePayer)
	require.NoError(t, err)
	signed, ok = withFeePayer.ToFeePayerSignedTransaction(senderAuth, zeroFeePayerAuth, nil)
	require.True(t, ok)
	require.Error(t, signed.Verify())

	require.Error(t, (&SignedTransaction{}).Verify())
}
