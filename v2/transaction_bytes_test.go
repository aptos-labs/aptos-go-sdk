package aptos_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"runtime"
	"testing"

	aptos "github.com/aptos-labs/aptos-go-sdk/v2"
	"github.com/aptos-labs/aptos-go-sdk/v2/account"
	"github.com/aptos-labs/aptos-go-sdk/v2/transaction"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func offlineRawTxn(t *testing.T, sender aptos.AccountAddress) *aptos.RawTransaction {
	t.Helper()
	raw, err := transaction.TransferAPT(sender, aptos.AccountOne, 1000).
		MaxGas(200_000).
		GasPrice(100).
		SequenceNumber(7).
		BuildOffline(4, 1_900_000_000)
	require.NoError(t, err)
	return raw
}

func mustBytes(t *testing.T, v interface{ Bytes() ([]byte, error) }) []byte {
	t.Helper()
	b, err := v.Bytes()
	require.NoError(t, err)
	return b
}

// signedTxnFixtures returns BCS-encoded signed transactions covering every
// transaction authenticator shape the SDK produces.
func signedTxnFixtures(t *testing.T) map[string][]byte {
	t.Helper()
	ed, err := account.NewEd25519()
	require.NoError(t, err)
	edSingle, err := account.NewEd25519SingleKey()
	require.NoError(t, err)
	secp, err := account.NewSecp256k1()
	require.NoError(t, err)
	slh, err := account.NewSlhDsaSha2128s()
	require.NoError(t, err)
	mlDsa, err := account.NewMlDsa44()
	require.NoError(t, err)
	second, err := account.NewEd25519()
	require.NoError(t, err)
	feePayer, err := account.NewEd25519SingleKey()
	require.NoError(t, err)

	out := map[string][]byte{}
	for name, acct := range map[string]*account.Account{"ed25519": ed, "ed25519_single_key": edSingle, "secp256k1": secp, "slh_dsa": slh, "ml_dsa_44": mlDsa} {
		signed, err := aptos.SignTransaction(acct, offlineRawTxn(t, acct.Address()))
		require.NoError(t, err)
		out[name] = mustBytes(t, signed)
	}

	// Legacy Ed25519 transaction authenticator (variant 0).
	raw := offlineRawTxn(t, ed.Address())
	msg, err := raw.SigningMessage()
	require.NoError(t, err)
	edAuth, err := ed.Sign(msg)
	require.NoError(t, err)
	out["legacy_ed25519"] = mustBytes(t, &aptos.SignedTransaction{
		Transaction:   raw,
		Authenticator: &aptos.Ed25519TransactionAuthenticator{Sender: edAuth},
	})

	multiAgent, err := aptos.SignMultiAgentTransaction(slh, []aptos.Signer{second}, []aptos.AccountAddress{second.Address()}, offlineRawTxn(t, slh.Address()))
	require.NoError(t, err)
	out["multi_agent"] = mustBytes(t, multiAgent)

	sponsored, err := aptos.SignFeePayerTransaction(slh, feePayer, offlineRawTxn(t, slh.Address()), feePayer.Address(),
		[]aptos.Signer{second}, []aptos.AccountAddress{second.Address()})
	require.NoError(t, err)
	out["fee_payer"] = mustBytes(t, sponsored)

	script, err := transaction.New().
		Sender(ed.Address()).
		Script([]byte{0xa1, 0x1c, 0xeb, 0x0b}, []aptos.TypeTag{aptos.AptosCoinTypeTag}, uint64(5), true, ed.Address()).
		SequenceNumber(1).
		BuildOffline(4, 1_900_000_000)
	require.NoError(t, err)
	signedScript, err := aptos.SignTransaction(ed, script)
	require.NoError(t, err)
	out["script"] = mustBytes(t, signedScript)
	return out
}

func TestSignedTransactionBytes_RoundTrip(t *testing.T) {
	t.Parallel()
	for name, data := range signedTxnFixtures(t) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			parsed, err := aptos.SignedTransactionFromBytes(data)
			require.NoError(t, err)
			assert.Equal(t, data, mustBytes(t, parsed))

			// The parsed transaction still verifies against its signing message.
			var msg []byte
			switch auth := parsed.Authenticator.(type) {
			case *aptos.FeePayerAuthenticator:
				msg, err = (&aptos.FeePayerTransaction{RawTxn: parsed.Transaction, SecondarySigners: auth.SecondarySignerAddresses, FeePayer: auth.FeePayerAddress}).SigningMessage()
			case *aptos.MultiAgentAuthenticator:
				msg, err = (&aptos.MultiAgentTransaction{RawTxn: parsed.Transaction, SecondarySigners: auth.SecondarySignerAddresses}).SigningMessage()
			case *aptos.SingleSenderAuthenticator, *aptos.Ed25519TransactionAuthenticator, *aptos.MultiEd25519TransactionAuthenticator:
				msg, err = parsed.Transaction.SigningMessage()
			default:
				t.Fatalf("unexpected authenticator %T", auth)
			}
			require.NoError(t, err)
			assert.True(t, parsed.Authenticator.Verify(msg))

			rawBytes := mustBytes(t, parsed.Transaction)
			raw, err := aptos.RawTransactionFromBytes(rawBytes)
			require.NoError(t, err)
			assert.Equal(t, rawBytes, mustBytes(t, raw))
		})
	}
}

func TestSignedTransactionFromBytes_RejectsMalformed(t *testing.T) {
	t.Parallel()
	for name, data := range signedTxnFixtures(t) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			// Every strict prefix is truncated.
			for i := range data {
				_, err := aptos.SignedTransactionFromBytes(data[:i])
				require.Error(t, err, "prefix of length %d must not parse", i)
			}
			// Trailing bytes are rejected.
			_, err := aptos.SignedTransactionFromBytes(append(bytes.Clone(data), 0))
			require.Error(t, err)
		})
	}
}

func TestSignedTransactionFromBytes_RejectsUnknownAuthenticator(t *testing.T) {
	t.Parallel()
	ed, err := account.NewEd25519()
	require.NoError(t, err)
	raw := offlineRawTxn(t, ed.Address())
	data := append(mustBytes(t, raw), 0x7f) // unknown TransactionAuthenticator variant
	_, err = aptos.SignedTransactionFromBytes(data)
	require.ErrorContains(t, err, "unknown transaction authenticator variant")
}

// A tiny input that declares ~4 billion type arguments must fail without a
// proportional allocation.
func TestRawTransactionFromBytes_HugeLengthPrefix(t *testing.T) { //nolint:paralleltest // measures process-wide allocations
	ed, err := account.NewEd25519()
	require.NoError(t, err)
	raw := offlineRawTxn(t, ed.Address())
	ef, ok := raw.Payload.(*aptos.EntryFunctionPayload)
	require.True(t, ok)
	data := mustBytes(t, raw)

	// Locate the type-argument count: address(32) || seq(8) || variant(1) ||
	// module address(32) || module name || function name || type args...
	off := 32 + 8 + 1 + 32 + 1 + len(ef.Module.Name) + 1 + len(ef.Function)
	require.Equal(t, byte(0), data[off], "expected empty type-argument list")
	bad := append(append(bytes.Clone(data[:off]), 0xff, 0xff, 0xff, 0xff, 0x0f), data[off+1:]...)

	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	_, err = aptos.RawTransactionFromBytes(bad)
	runtime.ReadMemStats(&after)
	require.Error(t, err)
	assert.Less(t, after.TotalAlloc-before.TotalAlloc, uint64(1<<20))

	// The same for secondary-signer / authenticator lists in a fee-payer body.
	fp := &aptos.FeePayerTransaction{RawTxn: raw, FeePayer: aptos.AccountOne}
	fpData := mustBytes(t, fp)
	rawLen := len(data)
	badFP := append(append(bytes.Clone(fpData[:1+rawLen]), 0xff, 0xff, 0xff, 0xff, 0x0f), fpData[1+rawLen+1:]...)
	runtime.GC()
	runtime.ReadMemStats(&before)
	_, err = aptos.FeePayerTransactionFromBytes(badFP)
	runtime.ReadMemStats(&after)
	require.Error(t, err)
	assert.Less(t, after.TotalAlloc-before.TotalAlloc, uint64(1<<20))
}

// A compressed secp256k1 public key decodes, but is not the canonical (and
// on-chain accepted) 65-byte encoding, so strict parsing rejects it.
func TestSignedTransactionFromBytes_RejectsNonCanonical(t *testing.T) {
	t.Parallel()
	secp, err := account.NewSecp256k1()
	require.NoError(t, err)
	signed, err := aptos.SignTransaction(secp, offlineRawTxn(t, secp.Address()))
	require.NoError(t, err)
	data := mustBytes(t, signed)

	auth, ok := signed.Authenticator.(*aptos.SingleSenderAuthenticator)
	require.True(t, ok)
	anyKey, ok := auth.Sender.PubKey().(*aptos.AnyPublicKey)
	require.True(t, ok)
	secpKey, ok := anyKey.PubKey.(*aptos.Secp256k1PublicKey)
	require.True(t, ok)
	uncompressed := append([]byte{65}, secpKey.Inner.SerializeUncompressed()...)
	compressed := append([]byte{33}, secpKey.Inner.SerializeCompressed()...)
	require.Equal(t, 1, bytes.Count(data, uncompressed))
	bad := bytes.Replace(data, uncompressed, compressed, 1)

	_, err = aptos.SignedTransactionFromBytes(bad)
	require.ErrorIs(t, err, aptos.ErrNonCanonicalBCS)
}

func TestAccountAuthenticatorBytes(t *testing.T) {
	t.Parallel()
	slh, err := account.NewSlhDsaSha2128s()
	require.NoError(t, err)
	msg := []byte("offline signing")
	auth, err := slh.Sign(msg)
	require.NoError(t, err)
	data := mustBytes(t, auth)

	parsed, err := aptos.AccountAuthenticatorFromBytes(data)
	require.NoError(t, err)
	assert.True(t, parsed.Verify(msg))
	assert.Equal(t, data, mustBytes(t, parsed))

	_, err = aptos.AccountAuthenticatorFromBytes(append(bytes.Clone(data), 0))
	require.Error(t, err)
	_, err = aptos.AccountAuthenticatorFromBytes(data[:len(data)-1])
	require.Error(t, err)
	_, err = aptos.AccountAuthenticatorFromBytes(nil)
	require.Error(t, err)
}

func TestRawTransactionWithDataBytes(t *testing.T) {
	t.Parallel()
	ed, err := account.NewEd25519()
	require.NoError(t, err)
	raw := offlineRawTxn(t, ed.Address())
	secondary := []aptos.AccountAddress{aptos.AccountTwo, aptos.AccountThree}

	ma := &aptos.MultiAgentTransaction{RawTxn: raw, SecondarySigners: secondary}
	maData := mustBytes(t, ma)
	maMsg, err := ma.SigningMessage()
	require.NoError(t, err)
	assert.Equal(t, append(aptos.RawTransactionWithDataPrehash(), maData...), maMsg)
	parsedMA, err := aptos.MultiAgentTransactionFromBytes(maData)
	require.NoError(t, err)
	assert.Equal(t, secondary, parsedMA.SecondarySigners)
	assert.Equal(t, maData, mustBytes(t, parsedMA))

	fp := &aptos.FeePayerTransaction{RawTxn: raw, SecondarySigners: secondary, FeePayer: aptos.AccountFour}
	fpData := mustBytes(t, fp)
	parsedFP, err := aptos.FeePayerTransactionFromBytes(fpData)
	require.NoError(t, err)
	assert.Equal(t, aptos.AccountFour, parsedFP.FeePayer)
	assert.Equal(t, fpData, mustBytes(t, parsedFP))

	// Variant mismatch and trailing bytes are rejected.
	_, err = aptos.MultiAgentTransactionFromBytes(fpData)
	require.Error(t, err)
	_, err = aptos.FeePayerTransactionFromBytes(maData)
	require.Error(t, err)
	_, err = aptos.FeePayerTransactionFromBytes(append(bytes.Clone(fpData), 0))
	require.Error(t, err)
}

func TestTransactionBytes_NilAndIncomplete(t *testing.T) {
	t.Parallel()
	var nilSigned *aptos.SignedTransaction
	_, err := nilSigned.Bytes()
	require.Error(t, err)
	var nilRaw *aptos.RawTransaction
	_, err = nilRaw.Bytes()
	require.Error(t, err)
	var nilAuth *aptos.AccountAuthenticator
	_, err = nilAuth.Bytes()
	require.Error(t, err)
	var nilMultiAgent *aptos.MultiAgentTransaction
	_, err = nilMultiAgent.Bytes()
	require.ErrorContains(t, err, "nil multi-agent transaction")
	var nilFeePayer *aptos.FeePayerTransaction
	_, err = nilFeePayer.Bytes()
	require.ErrorContains(t, err, "nil fee payer transaction")

	_, err = (&aptos.SignedTransaction{}).Bytes()
	require.Error(t, err)
	_, err = (&aptos.AccountAuthenticator{}).Bytes()
	require.Error(t, err)
	_, err = (&aptos.MultiAgentTransaction{}).Bytes()
	require.Error(t, err)
	_, err = (&aptos.FeePayerTransaction{}).Bytes()
	require.Error(t, err)
}

// TestOfflineSigningFlow signs on an "offline" side that only hands over
// bytes, then parses and submits them through the public client against a
// mock node.
func TestOfflineSigningFlow(t *testing.T) {
	t.Parallel()

	// Offline host: build, sign, serialize.
	sender, err := account.NewSlhDsaSha2128s()
	require.NoError(t, err)
	signed, err := aptos.SignTransaction(sender, offlineRawTxn(t, sender.Address()))
	require.NoError(t, err)
	wire, err := signed.Bytes()
	require.NoError(t, err)
	wantHash, err := signed.Hash()
	require.NoError(t, err)

	// Online host: parse and submit.
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, http.MethodPost, r.Method)
		assert.Equal(t, "/transactions", r.URL.Path)
		assert.Equal(t, "application/x.aptos.signed_transaction+bcs", r.Header.Get("Content-Type"))
		body, err := io.ReadAll(r.Body)
		assert.NoError(t, err)
		assert.Equal(t, wire, body, "node must receive the offline-signed bytes unchanged")
		parsed, err := aptos.SignedTransactionFromBytes(body)
		if !assert.NoError(t, err) {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		hash, err := parsed.Hash()
		assert.NoError(t, err)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusAccepted)
		_ = json.NewEncoder(w).Encode(map[string]any{"hash": hash})
	}))
	t.Cleanup(server.Close)

	client, err := aptos.NewClient(aptos.NetworkConfig{Name: "mock", ChainID: 4, NodeURL: server.URL})
	require.NoError(t, err)

	toSubmit, err := aptos.SignedTransactionFromBytes(wire)
	require.NoError(t, err)
	gotHash, err := toSubmit.Hash()
	require.NoError(t, err)
	assert.Equal(t, wantHash, gotHash)

	result, err := client.SubmitTransaction(context.Background(), toSubmit)
	require.NoError(t, err)
	assert.Equal(t, wantHash, result.Hash)
}
