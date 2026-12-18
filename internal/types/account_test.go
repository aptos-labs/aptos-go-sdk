package types

import (
	"errors"
	"testing"

	"github.com/aptos-labs/aptos-go-sdk/crypto"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	defaultMetadata = "0x2ebb2ccac5e027a87fa0e2e5f656a3a4238d6a48d93ec9b610d570fc0aa0df12"
	defaultStore    = "0x8a9d57692a9d4deb1680eaf107b83c152436e10f7bb521143fa403fa95ef76a"
	defaultOwner    = "0xc67545d6f3d36ed01efc9b28cbfd0c1ae326d5d262dd077a29539bcee0edce9e"
)

func TestGenerateEd25519Account(t *testing.T) {
	t.Parallel()
	message := []byte{0x12, 0x34}
	account, err := NewEd25519Account()
	require.NoError(t, err)
	output, err := account.Sign(message)
	require.NoError(t, err)
	assert.Equal(t, crypto.AccountAuthenticatorEd25519, output.Variant)
	assert.True(t, output.Auth.Verify(message))
}

func TestGenerateSingleSignerEd25519Account(t *testing.T) {
	t.Parallel()
	message := []byte{0x12, 0x34}
	account, err := NewEd25519SingleSignerAccount()
	require.NoError(t, err)
	output, err := account.Sign(message)
	require.NoError(t, err)
	assert.Equal(t, crypto.AccountAuthenticatorSingleSender, output.Variant)
	assert.True(t, output.Auth.Verify(message))
}

func TestGenerateSecp256k1Account(t *testing.T) {
	t.Parallel()
	message := []byte{0x12, 0x34}
	account, err := NewSecp256k1Account()
	require.NoError(t, err)
	output, err := account.Sign(message)
	require.NoError(t, err)
	assert.Equal(t, crypto.AccountAuthenticatorSingleSender, output.Variant)
	assert.True(t, output.Auth.Verify(message))
}

func TestNewAccountFromSigner(t *testing.T) {
	t.Parallel()
	message := []byte{0x12, 0x34}
	key, err := crypto.GenerateEd25519PrivateKey()
	require.NoError(t, err)

	account, err := NewAccountFromSigner(key)
	require.NoError(t, err)
	output, err := account.Sign(message)
	require.NoError(t, err)
	assert.Equal(t, crypto.AccountAuthenticatorEd25519, output.Variant)
	assert.True(t, output.Auth.Verify(message))

	authKey := key.AuthKey()
	assert.Equal(t, authKey[:], account.Address[:])
}

func TestNewAccountFromSignerWithAddress(t *testing.T) {
	t.Parallel()
	message := []byte{0x12, 0x34}
	key, err := crypto.GenerateEd25519PrivateKey()
	require.NoError(t, err)

	account, err := NewAccountFromSigner(key, AccountZero)
	require.NoError(t, err)
	output, err := account.Sign(message)
	require.NoError(t, err)
	assert.Equal(t, crypto.AccountAuthenticatorEd25519, output.Variant)
	assert.True(t, output.Auth.Verify(message))

	outputSig, err := account.SignMessage(message)
	require.NoError(t, err)
	assert.True(t, account.Signer.PubKey().Verify(message, outputSig))

	assert.Equal(t, AccountZero, account.Address)
	assert.Equal(t, AccountZero, account.AccountAddress())
	assert.Equal(t, key.AuthKey(), account.AuthKey())
	assert.Equal(t, key.PubKey(), account.PubKey())
}

func TestNewAccountFromSignerWithAddressMulti(t *testing.T) {
	t.Parallel()
	key, err := crypto.GenerateEd25519PrivateKey()
	require.NoError(t, err)

	_, err = NewAccountFromSigner(key, AccountZero, AccountOne)
	require.Error(t, err)
}

type WrapperSigner struct {
	signer crypto.Signer
}

func (w *WrapperSigner) Sign(_ []byte) (*crypto.AccountAuthenticator, error) {
	return nil, errors.New("not implemented")
}

func (w *WrapperSigner) SignMessage(_ []byte) (crypto.Signature, error) {
	return nil, errors.New("not implemented")
}

func (w *WrapperSigner) SimulationAuthenticator() *crypto.AccountAuthenticator {
	return nil
}

func (w *WrapperSigner) AuthKey() *crypto.AuthenticationKey {
	return &crypto.AuthenticationKey{}
}

func (w *WrapperSigner) PubKey() crypto.PublicKey {
	// Note this is just for testing
	return &crypto.Ed25519PublicKey{}
}

func TestAccount_ExtractMessageSigner(t *testing.T) {
	t.Parallel()
	ed25519PrivateKey, err := crypto.GenerateEd25519PrivateKey()
	require.NoError(t, err)
	ed25519Account, err := NewAccountFromSigner(ed25519PrivateKey)
	require.NoError(t, err)

	ed25519Out, ok := ed25519Account.MessageSigner()
	assert.True(t, ok)
	assert.Equal(t, ed25519PrivateKey, ed25519Out)

	ed25519SingleSignerAccount, err := NewAccountFromSigner(crypto.NewSingleSigner(ed25519PrivateKey))
	require.NoError(t, err)

	ed25519Out, ok = ed25519SingleSignerAccount.MessageSigner()
	assert.True(t, ok)
	assert.Equal(t, ed25519PrivateKey, ed25519Out)

	secp256k1PrivateKey, err := crypto.GenerateSecp256k1Key()
	require.NoError(t, err)
	secp256k1SingleSignerAccount, err := NewAccountFromSigner(crypto.NewSingleSigner(secp256k1PrivateKey))
	require.NoError(t, err)

	secp256k1Out, ok := secp256k1SingleSignerAccount.MessageSigner()
	assert.True(t, ok)
	assert.Equal(t, secp256k1PrivateKey, secp256k1Out)

	wrapperSigner := &WrapperSigner{signer: secp256k1SingleSignerAccount}
	customAccount, err := NewAccountFromSigner(wrapperSigner)
	require.NoError(t, err)
	out, ok := customAccount.MessageSigner()
	assert.False(t, ok)
	assert.Nil(t, out)
}

func TestAccount_ExtractPrivateKeyString(t *testing.T) {
	t.Parallel()
	ed25519PrivateKey, err := crypto.GenerateEd25519PrivateKey()
	require.NoError(t, err)
	ed25519Account, err := NewAccountFromSigner(ed25519PrivateKey)
	require.NoError(t, err)

	ed25519KeyString, err := ed25519Account.PrivateKeyString()
	require.NoError(t, err)
	expectedEd25519String, err := ed25519PrivateKey.ToAIP80()
	require.NoError(t, err)
	assert.Equal(t, expectedEd25519String, ed25519KeyString)

	ed25519SingleSignerAccount, err := NewAccountFromSigner(crypto.NewSingleSigner(ed25519PrivateKey))
	require.NoError(t, err)

	ed25519SingleSignerKeyString, err := ed25519SingleSignerAccount.PrivateKeyString()
	require.NoError(t, err)
	assert.Equal(t, expectedEd25519String, ed25519SingleSignerKeyString)

	secp256k1PrivateKey, err := crypto.GenerateSecp256k1Key()
	require.NoError(t, err)
	secp256k1SingleSignerAccount, err := NewAccountFromSigner(crypto.NewSingleSigner(secp256k1PrivateKey))
	require.NoError(t, err)

	expectedSecp256k1String, err := secp256k1PrivateKey.ToAIP80()
	require.NoError(t, err)
	secp256k1SingleSignerKeyString, err := secp256k1SingleSignerAccount.PrivateKeyString()
	require.NoError(t, err)
	assert.Equal(t, expectedSecp256k1String, secp256k1SingleSignerKeyString)

	wrapperSigner := &WrapperSigner{signer: secp256k1SingleSignerAccount}
	customAccount, err := NewAccountFromSigner(wrapperSigner)
	require.NoError(t, err)
	out, err := customAccount.PrivateKeyString()
	require.Error(t, err)
	assert.Empty(t, out)
}

func TestAccount_SimulationAuthenticator(t *testing.T) {
	t.Parallel()
	account, err := NewEd25519Account()
	require.NoError(t, err)

	simAuth := account.SimulationAuthenticator()
	require.NotNil(t, simAuth)
	assert.Equal(t, crypto.AccountAuthenticatorEd25519, simAuth.Variant)
}

func TestAccount_AccountAddress(t *testing.T) {
	t.Parallel()
	account, err := NewEd25519Account()
	require.NoError(t, err)

	addr := account.AccountAddress()
	assert.Equal(t, account.Address, addr)
}

func TestAccount_PubKey(t *testing.T) {
	t.Parallel()
	account, err := NewEd25519Account()
	require.NoError(t, err)

	pubKey := account.PubKey()
	assert.NotNil(t, pubKey)
}

func TestAccount_AuthKey(t *testing.T) {
	t.Parallel()
	account, err := NewEd25519Account()
	require.NoError(t, err)

	authKey := account.AuthKey()
	require.NotNil(t, authKey)
	assert.Len(t, authKey[:], 32)
}

func TestAccount_Sign(t *testing.T) {
	t.Parallel()
	account, err := NewEd25519Account()
	require.NoError(t, err)

	message := []byte("test message for signing")
	authenticator, err := account.Sign(message)
	require.NoError(t, err)
	require.NotNil(t, authenticator)
	assert.Equal(t, crypto.AccountAuthenticatorEd25519, authenticator.Variant)
	assert.True(t, authenticator.Auth.Verify(message))
}

func TestAccount_SignMessage(t *testing.T) {
	t.Parallel()
	account, err := NewEd25519Account()
	require.NoError(t, err)

	message := []byte("test message for signing")
	signature, err := account.SignMessage(message)
	require.NoError(t, err)
	assert.NotNil(t, signature)
	assert.True(t, account.PubKey().Verify(message, signature))
}

func TestNewEd25519AccountFromMnemonic(t *testing.T) {
	t.Parallel()
	const mnemonic = "abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about"
	account, err := NewEd25519AccountFromMnemonic(mnemonic)
	require.NoError(t, err)
	assert.Equal(t, "0xeb663b681209e7087d681c5d3eed12aaa8e1915e7c87794542c3f96e94b3d3bf", account.Address.String())
}

func TestNewEd25519AccountFromDerivationPath(t *testing.T) {
	t.Parallel()
	const mnemonic = "abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about"
	account, err := NewEd25519AccountFromDerivationPath(mnemonic, crypto.DefaultDerivationPath)
	require.NoError(t, err)
	assert.Equal(t, "0xeb663b681209e7087d681c5d3eed12aaa8e1915e7c87794542c3f96e94b3d3bf", account.Address.String())
}

func TestNewEd25519AccountFromMnemonicCustomPath(t *testing.T) {
	t.Parallel()
	const mnemonic = "abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about"
	account, err := NewEd25519AccountFromMnemonic(mnemonic, "m/44'/637'/1'/0'/0'")
	require.NoError(t, err)
	assert.Equal(t, "0xf867372dfec13fb6c0740d4b574363685e10e6f243e9554ffa8f6e698e940efa", account.Address.String())
}

func TestNewEd25519AccountFromMnemonicMultiplePaths(t *testing.T) {
	t.Parallel()
	const mnemonic = "abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about"
	_, err := NewEd25519AccountFromMnemonic(mnemonic, crypto.DefaultDerivationPath, "m/44'/637'/1'/0'/0'")
	require.Error(t, err)
}

func TestGenerateSlhDsaSha2128sAccount(t *testing.T) {
	t.Parallel()
	message := []byte{0x12, 0x34}
	account, err := NewSlhDsaSha2128sAccount()
	require.NoError(t, err)
	output, err := account.Sign(message)
	require.NoError(t, err)
	assert.Equal(t, crypto.AccountAuthenticatorSingleSender, output.Variant)
	assert.True(t, output.Auth.Verify(message))
	assert.Equal(t, account.AuthKey()[:], account.Address[:])

	// MessageSigner and PrivateKeyString must expose the SLH-DSA key.
	inner, ok := account.MessageSigner()
	require.True(t, ok)
	slhKey, ok := inner.(*crypto.SlhDsaSha2128sPrivateKey)
	require.True(t, ok)
	assert.Len(t, slhKey.Bytes(), crypto.SlhDsaSha2128sPrivateKeyLength)

	privStr, err := account.PrivateKeyString()
	require.NoError(t, err)
	expected, err := slhKey.ToAIP80()
	require.NoError(t, err)
	assert.Equal(t, expected, privStr)
	assert.Contains(t, privStr, "slh-dsa-sha2-128s-priv-0x")
}

func TestNewSlhDsaSha2128sAccountFromMnemonic(t *testing.T) {
	t.Parallel()
	const mnemonic = "abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about"
	account, err := NewSlhDsaSha2128sAccountFromMnemonic(mnemonic)
	require.NoError(t, err)

	byPath, err := NewSlhDsaSha2128sAccountFromDerivationPath(mnemonic, crypto.DefaultDerivationPath)
	require.NoError(t, err)
	assert.Equal(t, byPath.Address, account.Address)

	custom, err := NewSlhDsaSha2128sAccountFromMnemonic(mnemonic, "m/44'/637'/1'/0'/0'")
	require.NoError(t, err)
	assert.NotEqual(t, account.Address, custom.Address)

	output, err := custom.Sign([]byte{0x12, 0x34})
	require.NoError(t, err)
	assert.True(t, output.Auth.Verify([]byte{0x12, 0x34}))

	// Cross-SDK mnemonic vector matching aptos-ts-sdk#1003.
	const tsMnemonic = "shoot island position soft burden budget tooth cruel issue economy destroy above"
	const wantAddr = "0x4d089392ed14c4f0636ea625c114ea40318fc0df6e7a52a489d783b7acd6a589"
	tsAccount, err := NewSlhDsaSha2128sAccountFromMnemonic(tsMnemonic)
	require.NoError(t, err)
	assert.Equal(t, wantAddr, tsAccount.Address.StringLong())
}

func TestNewSlhDsaSha2128sAccountFromMnemonicErrors(t *testing.T) {
	t.Parallel()
	const mnemonic = "abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about"
	_, err := NewSlhDsaSha2128sAccountFromMnemonic(mnemonic, crypto.DefaultDerivationPath, "m/44'/637'/1'/0'/0'")
	require.Error(t, err, "multiple paths must be rejected")

	_, err = NewSlhDsaSha2128sAccountFromMnemonic("not a valid mnemonic phrase")
	require.Error(t, err, "invalid mnemonic must be rejected")

	_, err = NewSlhDsaSha2128sAccountFromDerivationPath(mnemonic, "m/44'/637'/0'/0'/0")
	require.Error(t, err, "non-hardened path must be rejected for SLH-DSA")

	_, err = NewSlhDsaSha2128sAccountFromDerivationPath("not a valid mnemonic phrase", crypto.DefaultDerivationPath)
	require.Error(t, err)
}

func TestNewAccountFromSignerRejectsUninitializedKeys(t *testing.T) {
	t.Parallel()
	_, err := NewAccountFromSigner(crypto.NewSingleSigner(&crypto.SlhDsaSha2128sPrivateKey{}))
	require.Error(t, err)

	cleared, err := crypto.GenerateSlhDsaSha2128sPrivateKey()
	require.NoError(t, err)
	cleared.Clear()
	_, err = NewAccountFromSigner(crypto.NewSingleSigner(cleared))
	require.Error(t, err)

	_, err = NewAccountFromSigner(crypto.NewSingleSigner(&crypto.MlDsa44PrivateKey{}))
	require.Error(t, err)

	clearedMl, err := crypto.GenerateMlDsa44PrivateKey()
	require.NoError(t, err)
	clearedMl.Clear()
	_, err = NewAccountFromSigner(crypto.NewSingleSigner(clearedMl))
	require.Error(t, err)

	_, err = NewAccountFromSigner(nil)
	require.Error(t, err)

	// An explicit address is still accepted as-is (e.g. after key rotation).
	_, err = NewAccountFromSigner(crypto.NewSingleSigner(&crypto.SlhDsaSha2128sPrivateKey{}), AccountOne)
	require.NoError(t, err)
}

func TestGenerateMlDsa44Account(t *testing.T) {
	t.Parallel()
	message := []byte{0x12, 0x34}
	account, err := NewMlDsa44Account()
	require.NoError(t, err)
	output, err := account.Sign(message)
	require.NoError(t, err)
	assert.Equal(t, crypto.AccountAuthenticatorSingleSender, output.Variant)
	assert.True(t, output.Auth.Verify(message))
	assert.Equal(t, account.AuthKey()[:], account.Address[:])

	inner, ok := account.MessageSigner()
	require.True(t, ok)
	mlKey, ok := inner.(*crypto.MlDsa44PrivateKey)
	require.True(t, ok)
	assert.Len(t, mlKey.Bytes(), crypto.MlDsa44PrivateKeyLength)

	privStr, err := account.PrivateKeyString()
	require.NoError(t, err)
	expected, err := mlKey.ToAIP80()
	require.NoError(t, err)
	assert.Equal(t, expected, privStr)
	assert.Contains(t, privStr, "ml-dsa-44-priv-0x")
}

func TestNewMlDsa44AccountFromMnemonicErrors(t *testing.T) {
	t.Parallel()
	const mnemonic = "abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about"
	_, err := NewMlDsa44AccountFromMnemonic(mnemonic, crypto.DefaultDerivationPath, "m/44'/637'/1'/0'/0'")
	require.Error(t, err)
	_, err = NewMlDsa44AccountFromMnemonic("not a valid mnemonic phrase")
	require.Error(t, err)
	_, err = NewMlDsa44AccountFromDerivationPath(mnemonic, "m/44'/637'/0'/0'/0")
	require.Error(t, err)
	_, err = NewMlDsa44AccountFromDerivationPath("not a valid mnemonic phrase", crypto.DefaultDerivationPath)
	require.Error(t, err)
}

// customAuthKeySigner is a custom crypto.Signer (not one of the SDK's own signers)
// that reports a fixed authentication key.
type customAuthKeySigner struct {
	crypto.Signer
	authKey *crypto.AuthenticationKey
}

func (c *customAuthKeySigner) AuthKey() *crypto.AuthenticationKey { return c.authKey }

func TestNewAccountFromCustomSigner(t *testing.T) {
	t.Parallel()
	key, err := crypto.GenerateEd25519PrivateKey()
	require.NoError(t, err)

	// Custom signers are trusted to report their own authentication key.
	authKey := &crypto.AuthenticationKey{}
	authKey[31] = 0x42
	account, err := NewAccountFromSigner(&customAuthKeySigner{Signer: key, authKey: authKey})
	require.NoError(t, err)
	assert.Equal(t, AccountAddress(*authKey), account.Address)

	// ... but a nil authentication key is rejected.
	_, err = NewAccountFromSigner(&customAuthKeySigner{Signer: key})
	require.ErrorContains(t, err, "authentication key is nil")
}
