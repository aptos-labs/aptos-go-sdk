package aptos

import (
	"strings"
	"testing"

	"github.com/aptos-labs/aptos-go-sdk/bcs"
	"github.com/aptos-labs/aptos-go-sdk/crypto"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewAccountFromSigner(t *testing.T) {
	t.Parallel()
	key, err := crypto.GenerateEd25519PrivateKey()
	require.NoError(t, err)
	account, err := NewAccountFromSigner(key)
	require.NoError(t, err)
	require.NotNil(t, account)
	assert.NotEqual(t, AccountAddress{}, account.Address)

	// Verify the account can sign and the signature verifies
	msg := []byte("test message")
	auth, err := account.Signer.Sign(msg)
	require.NoError(t, err)
	assert.True(t, auth.Verify(msg))
}

func TestNewEd25519Account(t *testing.T) {
	t.Parallel()
	account, err := NewEd25519Account()
	require.NoError(t, err)
	require.NotNil(t, account)
	assert.NotEqual(t, AccountAddress{}, account.Address)
	assert.NotNil(t, account.Signer)

	// Verify sign + verify round-trip
	msg := []byte("ed25519 test")
	auth, err := account.Signer.Sign(msg)
	require.NoError(t, err)
	assert.True(t, auth.Verify(msg))
}

func TestNewEd25519SingleSenderAccount(t *testing.T) {
	t.Parallel()
	account, err := NewEd25519SingleSenderAccount()
	require.NoError(t, err)
	require.NotNil(t, account)
	assert.NotEqual(t, AccountAddress{}, account.Address)
	assert.NotNil(t, account.Signer)

	// Verify sign + verify round-trip
	msg := []byte("single sender test")
	auth, err := account.Signer.Sign(msg)
	require.NoError(t, err)
	assert.True(t, auth.Verify(msg))
}

func TestNewSlhDsaSha2128sAccount(t *testing.T) {
	t.Parallel()
	account, err := NewSlhDsaSha2128sAccount()
	require.NoError(t, err)
	require.NotNil(t, account)
	assert.NotEqual(t, AccountAddress{}, account.Address)
	// Address must be the SingleKey auth key of the SLH-DSA public key.
	assert.Equal(t, account.AuthKey().Bytes(), account.Address[:])

	msg := []byte("slh-dsa test")
	auth, err := account.Signer.Sign(msg)
	require.NoError(t, err)
	assert.True(t, auth.Verify(msg))
	assert.False(t, auth.Verify([]byte("wrong")))

	privStr, err := account.PrivateKeyString()
	require.NoError(t, err)
	assert.Greater(t, len(privStr), len("slh-dsa-sha2-128s-priv-0x"))
	assert.Equal(t, "slh-dsa-sha2-128s-priv-", privStr[:len("slh-dsa-sha2-128s-priv-")])
}

func TestNewSlhDsaSha2128sAccountFromMnemonic(t *testing.T) {
	t.Parallel()
	const mnemonic = "abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about"
	a1, err := NewSlhDsaSha2128sAccountFromMnemonic(mnemonic)
	require.NoError(t, err)
	a2, err := NewSlhDsaSha2128sAccountFromDerivationPath(mnemonic, crypto.DefaultDerivationPath)
	require.NoError(t, err)
	assert.Equal(t, a1.Address, a2.Address)

	_, err = NewSlhDsaSha2128sAccountFromDerivationPath(mnemonic, "m/44'/637'/0'/0'/0")
	require.Error(t, err, "non-hardened final segment must be rejected for SLH-DSA")

	// Cross-SDK mnemonic vector matching aptos-ts-sdk#1003.
	const tsMnemonic = "shoot island position soft burden budget tooth cruel issue economy destroy above"
	const wantAddr = "0x4d089392ed14c4f0636ea625c114ea40318fc0df6e7a52a489d783b7acd6a589"
	derived, err := NewSlhDsaSha2128sAccountFromMnemonic(tsMnemonic)
	require.NoError(t, err)
	assert.Equal(t, wantAddr, derived.Address.StringLong())

	derivedByPath, err := NewSlhDsaSha2128sAccountFromDerivationPath(tsMnemonic, crypto.DefaultDerivationPath)
	require.NoError(t, err)
	assert.Equal(t, wantAddr, derivedByPath.Address.StringLong())

	// Whitespace and casing normalization must produce the same address.
	messy := "  " + strings.ReplaceAll(strings.ToUpper(tsMnemonic), " ", "   \t\n  ") + "  "
	normalized, err := NewSlhDsaSha2128sAccountFromMnemonic(messy)
	require.NoError(t, err)
	assert.Equal(t, wantAddr, normalized.Address.StringLong())

	// BIP-39 English wordlist & checksum validation must reject bad mnemonics without leaking phrase words.
	invalidMnemonics := []struct {
		name     string
		mnemonic string
	}{
		{"invalid checksum (12 valid English words)", "shoot island position soft burden budget tooth cruel issue economy destroy abandon"},
		{"unknown word", "shoot island position soft burden budget tooth cruel issue economy destroy notaword"},
		{"wrong word count (11 words)", "shoot island position soft burden budget tooth cruel issue economy destroy"},
		{"empty input", ""},
		{"whitespace-only input", "   \t\n  "},
	}
	for _, tc := range invalidMnemonics {
		_, err := NewSlhDsaSha2128sAccountFromMnemonic(tc.mnemonic)
		require.Error(t, err, tc.name)
		for _, leaked := range []string{"shoot", "island", "abandon", "notaword"} {
			assert.NotContains(t, err.Error(), leaked, "%s: error must not leak mnemonic word", tc.name)
		}

		_, err = NewSlhDsaSha2128sAccountFromDerivationPath(tc.mnemonic, crypto.DefaultDerivationPath)
		require.Error(t, err, tc.name)
		for _, leaked := range []string{"shoot", "island", "abandon", "notaword"} {
			assert.NotContains(t, err.Error(), leaked, "%s: error must not leak mnemonic word", tc.name)
		}
	}
}

func TestSlhDsaSha2128sSignedTransaction(t *testing.T) {
	t.Parallel()
	sender, err := NewSlhDsaSha2128sAccount()
	require.NoError(t, err)
	receiver, err := NewEd25519Account()
	require.NoError(t, err)

	payload, err := CoinTransferPayload(nil, receiver.Address, 10_000)
	require.NoError(t, err)
	txn := RawTransaction{
		Sender:                     sender.Address,
		SequenceNumber:             1,
		Payload:                    TransactionPayload{Payload: payload},
		MaxGasAmount:               1000,
		GasUnitPrice:               2000,
		ExpirationTimestampSeconds: 1714158778,
		ChainId:                    4,
	}
	signedTxn, err := txn.SignedTransaction(sender)
	require.NoError(t, err)
	assert.Equal(t, TransactionAuthenticatorSingleSender, signedTxn.Authenticator.Variant)
	require.NoError(t, signedTxn.Verify())

	serialized, err := bcs.Serialize(signedTxn)
	require.NoError(t, err)
	deserialized := &SignedTransaction{}
	require.NoError(t, bcs.Deserialize(deserialized, serialized))
	require.NoError(t, deserialized.Verify())
	reserialized, err := bcs.Serialize(deserialized)
	require.NoError(t, err)
	assert.Equal(t, serialized, reserialized)

	// Simulation must use a 7,856-byte zero placeholder signature so the BCS
	// transaction size matches a real signed transaction (aptos-ts-sdk#997).
	simTxn, err := txn.SignedTransactionWithAuthenticator(sender.SimulationAuthenticator())
	require.NoError(t, err)
	simSerialized, err := bcs.Serialize(simTxn)
	require.NoError(t, err)
	assert.Len(t, simSerialized, len(serialized))
}

func TestNewSecp256k1Account(t *testing.T) {
	t.Parallel()
	account, err := NewSecp256k1Account()
	require.NoError(t, err)
	require.NotNil(t, account)
	assert.NotEqual(t, AccountAddress{}, account.Address)
	assert.NotNil(t, account.Signer)

	// Verify sign + verify round-trip
	msg := []byte("secp256k1 test")
	auth, err := account.Signer.Sign(msg)
	require.NoError(t, err)
	assert.True(t, auth.Verify(msg))
}

func TestNewMlDsa44Account(t *testing.T) {
	t.Parallel()
	account, err := NewMlDsa44Account()
	require.NoError(t, err)
	require.NotNil(t, account)
	assert.NotEqual(t, AccountAddress{}, account.Address)
	assert.Equal(t, account.AuthKey().Bytes(), account.Address[:])

	msg := []byte("ml-dsa-44 test")
	auth, err := account.Signer.Sign(msg)
	require.NoError(t, err)
	assert.True(t, auth.Verify(msg))
	assert.False(t, auth.Verify([]byte("wrong")))

	privStr, err := account.PrivateKeyString()
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(privStr, "ml-dsa-44-priv-0x"), "unexpected AIP-80 prefix: %q", privStr)
}

func TestNewMlDsa44AccountFromMnemonic(t *testing.T) {
	t.Parallel()
	const abandonMnemonic = "abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about"
	const petraMnemonic = "shoot island position soft burden budget tooth cruel issue economy destroy above"

	a1, err := NewMlDsa44AccountFromMnemonic(abandonMnemonic)
	require.NoError(t, err)
	a2, err := NewMlDsa44AccountFromDerivationPath(abandonMnemonic, crypto.DefaultDerivationPath)
	require.NoError(t, err)
	assert.Equal(t, a1.Address, a2.Address)
	assert.Equal(t, "0x61077e18ad8425a66da02390aaba0ad8e45e557c7b62c3819cac395c75f5ac47", a1.Address.StringLong())

	_, err = NewMlDsa44AccountFromDerivationPath(abandonMnemonic, "m/44'/637'/0'/0'/0")
	require.Error(t, err, "non-hardened final segment must be rejected for ML-DSA-44")

	petra0, err := NewMlDsa44AccountFromMnemonic(petraMnemonic)
	require.NoError(t, err)
	assert.Equal(t, "0x615700dfe38d7d9d81e8a7e812039a33fcbd5348d09c6bbcda4459c68d74764a", petra0.Address.StringLong())

	petra1, err := NewMlDsa44AccountFromMnemonic(petraMnemonic, "m/44'/637'/1'/0'/0'")
	require.NoError(t, err)
	assert.Equal(t, "0x21b683818bf0dd39444ed9155643026c960c9ff334c3bc55e86a55be61937dac", petra1.Address.StringLong())

	// Whitespace and casing normalization must produce the same address.
	messy := "  " + strings.ReplaceAll(strings.ToUpper(petraMnemonic), " ", "   \t\n  ") + "  "
	normalized, err := NewMlDsa44AccountFromMnemonic(messy)
	require.NoError(t, err)
	assert.Equal(t, petra0.Address, normalized.Address)
}

func TestMlDsa44SignedTransaction(t *testing.T) {
	t.Parallel()
	sender, err := NewMlDsa44Account()
	require.NoError(t, err)
	receiver, err := NewEd25519Account()
	require.NoError(t, err)

	payload, err := CoinTransferPayload(nil, receiver.Address, 10_000)
	require.NoError(t, err)
	txn := RawTransaction{
		Sender:                     sender.Address,
		SequenceNumber:             1,
		Payload:                    TransactionPayload{Payload: payload},
		MaxGasAmount:               1000,
		GasUnitPrice:               2000,
		ExpirationTimestampSeconds: 1714158778,
		ChainId:                    4,
	}
	signedTxn, err := txn.SignedTransaction(sender)
	require.NoError(t, err)
	assert.Equal(t, TransactionAuthenticatorSingleSender, signedTxn.Authenticator.Variant)
	require.NoError(t, signedTxn.Verify())

	serialized, err := bcs.Serialize(signedTxn)
	require.NoError(t, err)
	deserialized := &SignedTransaction{}
	require.NoError(t, bcs.Deserialize(deserialized, serialized))
	require.NoError(t, deserialized.Verify())
	reserialized, err := bcs.Serialize(deserialized)
	require.NoError(t, err)
	assert.Equal(t, serialized, reserialized)

	// Simulation must use a 2,420-zero-byte placeholder signature so the BCS
	// transaction size matches a real signed transaction.
	simTxn, err := txn.SignedTransactionWithAuthenticator(sender.SimulationAuthenticator())
	require.NoError(t, err)
	simSerialized, err := bcs.Serialize(simTxn)
	require.NoError(t, err)
	assert.Len(t, simSerialized, len(serialized))
}
