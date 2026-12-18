package types

import (
	"errors"
	"fmt"

	"github.com/aptos-labs/aptos-go-sdk/crypto"
)

// -----
// Note that all of these are re-exported, and are only internal to prevent circular dependencies
// -----

// Account represents an on-chain account, with an associated signer, which must be a [crypto.Signer]
//
// Implements:
//   - [crypto.Signer]
type Account struct {
	Address AccountAddress
	Signer  crypto.Signer
}

// NewAccountFromSigner creates an account from a [crypto.Signer] with an optional [crypto.AuthenticationKey]
//
// Trust model: for the SDK's own signers (SingleSigner, Ed25519PrivateKey,
// MultiKeySigner) the authentication key is re-derived from the public key and
// nil / uninitialized keys are rejected. Any other (custom) Signer implementation is trusted to
// return its own correct authentication key: only a nil AuthKey() is rejected,
// and the value is not checked against PubKey(). This keeps HSM / remote
// signers and test stubs that only implement AuthKey() working.
func NewAccountFromSigner(signer crypto.Signer, address ...AccountAddress) (*Account, error) {
	out := &Account{}
	switch len(address) {
	case 0:
		if signer == nil {
			return nil, errors.New("signer is nil")
		}
		authKey, err := deriveSignerAuthKey(signer)
		if err != nil {
			return nil, err
		}
		copy(out.Address[:], authKey[:])
	case 1:
		copy(out.Address[:], address[0][:])
	default:
		return nil, errors.New("must only provide one auth key")
	}
	out.Signer = signer
	return out, nil
}

// deriveSignerAuthKey returns the signer's authentication key. For the SDK's own
// signers it rejects nil / uninitialized keys instead of deriving a bogus address
// that no private key controls. Custom [crypto.Signer] implementations are trusted
// to return their own authentication key.
func deriveSignerAuthKey(signer crypto.Signer) (*crypto.AuthenticationKey, error) {
	switch signer.(type) {
	case *crypto.SingleSigner, *crypto.Ed25519PrivateKey, *crypto.MultiKeySigner:
		if _, err := crypto.DeriveAuthenticationKey(signer.PubKey()); err != nil {
			return nil, fmt.Errorf("invalid signer: %w", err)
		}
		authKey := signer.AuthKey()
		if authKey == nil || *authKey == (crypto.AuthenticationKey{}) {
			return nil, errors.New("invalid signer: authentication key is empty")
		}
		return authKey, nil
	default:
		authKey := signer.AuthKey()
		if authKey == nil {
			return nil, errors.New("invalid signer: authentication key is nil")
		}
		return authKey, nil
	}
}

// NewEd25519Account creates an account with a new random Ed25519 private key
func NewEd25519Account() (*Account, error) {
	privateKey, err := crypto.GenerateEd25519PrivateKey()
	if err != nil {
		return nil, err
	}
	return NewAccountFromSigner(privateKey)
}

// NewEd25519SingleSignerAccount creates a new random Ed25519 account
func NewEd25519SingleSignerAccount() (*Account, error) {
	privateKey, err := crypto.GenerateEd25519PrivateKey()
	if err != nil {
		return nil, err
	}
	signer := &crypto.SingleSigner{Signer: privateKey}
	return NewAccountFromSigner(signer)
}

// NewSecp256k1Account creates an account with a new random Secp256k1 private key
func NewSecp256k1Account() (*Account, error) {
	privateKey, err := crypto.GenerateSecp256k1Key()
	if err != nil {
		return nil, err
	}
	signer := crypto.NewSingleSigner(privateKey)
	return NewAccountFromSigner(signer)
}

// NewSlhDsaSha2128sAccount creates an account with a new random SLH-DSA-SHA2-128s
// (post-quantum, AIP-137) private key, wrapped as a SingleKey signer.
//
// SLH-DSA-SHA2-128s signing is slow (roughly hundreds of milliseconds to seconds
// per signature) and is only accepted on networks with on-chain feature flag 107
// (SLH_DSA_SHA2_128S_SIGNATURE) enabled.
func NewSlhDsaSha2128sAccount() (*Account, error) {
	privateKey, err := crypto.GenerateSlhDsaSha2128sPrivateKey()
	if err != nil {
		return nil, err
	}
	signer := crypto.NewSingleSigner(privateKey)
	return NewAccountFromSigner(signer)
}

// NewSlhDsaSha2128sAccountFromMnemonic creates an SLH-DSA-SHA2-128s account from
// a BIP-39 mnemonic. When path is omitted, the default Aptos path
// m/44'/637'/0'/0'/0' is used. Only fully hardened paths are supported.
func NewSlhDsaSha2128sAccountFromMnemonic(mnemonic string, path ...string) (*Account, error) {
	if len(path) > 1 {
		return nil, errors.New("only one derivation path may be provided")
	}
	derivationPath := crypto.DefaultDerivationPath
	if len(path) > 0 {
		derivationPath = path[0]
	}
	return NewSlhDsaSha2128sAccountFromDerivationPath(mnemonic, derivationPath)
}

// NewSlhDsaSha2128sAccountFromDerivationPath creates an SLH-DSA-SHA2-128s account
// from a mnemonic and a fully hardened derivation path.
func NewSlhDsaSha2128sAccountFromDerivationPath(mnemonic, path string) (*Account, error) {
	privateKey, err := crypto.SlhDsaSha2128sPrivateKeyFromDerivationPath(mnemonic, path, "")
	if err != nil {
		return nil, err
	}
	return NewAccountFromSigner(crypto.NewSingleSigner(privateKey))
}

// NewMlDsa44Account creates an account with a new random ML-DSA-44 (FIPS 204
// post-quantum) private key, wrapped as a SingleKey signer.
func NewMlDsa44Account() (*Account, error) {
	privateKey, err := crypto.GenerateMlDsa44PrivateKey()
	if err != nil {
		return nil, err
	}
	signer := crypto.NewSingleSigner(privateKey)
	return NewAccountFromSigner(signer)
}

// NewMlDsa44AccountFromMnemonic creates an ML-DSA-44 account from a BIP-39
// mnemonic. When path is omitted, the default Aptos path m/44'/637'/0'/0'/0'
// is used. Only fully hardened paths are supported.
func NewMlDsa44AccountFromMnemonic(mnemonic string, path ...string) (*Account, error) {
	if len(path) > 1 {
		return nil, errors.New("only one derivation path may be provided")
	}
	derivationPath := crypto.DefaultDerivationPath
	if len(path) > 0 {
		derivationPath = path[0]
	}
	return NewMlDsa44AccountFromDerivationPath(mnemonic, derivationPath)
}

// NewMlDsa44AccountFromDerivationPath creates an ML-DSA-44 account from a
// mnemonic and a fully hardened derivation path.
func NewMlDsa44AccountFromDerivationPath(mnemonic, path string) (*Account, error) {
	privateKey, err := crypto.MlDsa44PrivateKeyFromDerivationPath(mnemonic, path, "")
	if err != nil {
		return nil, err
	}
	return NewAccountFromSigner(crypto.NewSingleSigner(privateKey))
}

// NewEd25519AccountFromMnemonic creates a legacy Ed25519 account from a BIP-39 mnemonic.
// When path is omitted, the default Aptos path m/44'/637'/0'/0'/0' is used.
func NewEd25519AccountFromMnemonic(mnemonic string, path ...string) (*Account, error) {
	if len(path) > 1 {
		return nil, errors.New("only one derivation path may be provided")
	}
	derivationPath := crypto.DefaultDerivationPath
	if len(path) > 0 {
		derivationPath = path[0]
	}
	return NewEd25519AccountFromDerivationPath(mnemonic, derivationPath)
}

// NewEd25519AccountFromDerivationPath creates a legacy Ed25519 account from a mnemonic and path.
func NewEd25519AccountFromDerivationPath(mnemonic, path string) (*Account, error) {
	privateKey, err := crypto.Ed25519PrivateKeyFromDerivationPath(mnemonic, path, "")
	if err != nil {
		return nil, err
	}
	return NewAccountFromSigner(privateKey)
}

// MessageSigner extracts the message signer from the account for
func (account *Account) MessageSigner() (crypto.MessageSigner, bool) {
	ed25519PrivateKey, ok := account.Signer.(*crypto.Ed25519PrivateKey)
	if ok {
		return ed25519PrivateKey, ok
	}
	singleSigner, ok := account.Signer.(*crypto.SingleSigner)
	if ok {
		return singleSigner.Signer, ok
	}
	return nil, false
}

// PrivateKeyString extracts the private key as an AIP-80 compliant string
func (account *Account) PrivateKeyString() (string, error) {
	// Handle the key by itself
	ed25519PrivateKey, ok := account.Signer.(*crypto.Ed25519PrivateKey)
	if ok {
		return ed25519PrivateKey.ToAIP80()
	}

	// Handle key in single signer
	singleSigner, ok := account.Signer.(*crypto.SingleSigner)
	if ok {
		switch innerSigner := singleSigner.Signer.(type) {
		case *crypto.Ed25519PrivateKey:
			return innerSigner.ToAIP80()
		case *crypto.Secp256k1PrivateKey:
			return innerSigner.ToAIP80()
		case *crypto.SlhDsaSha2128sPrivateKey:
			return innerSigner.ToAIP80()
		case *crypto.MlDsa44PrivateKey:
			return innerSigner.ToAIP80()
		}
	}

	return "", errors.New("signer is not a private key")
}

// Sign signs a message, returning an appropriate authenticator for the signer
func (account *Account) Sign(message []byte) (*crypto.AccountAuthenticator, error) {
	return account.Signer.Sign(message)
}

// SignMessage signs a message and returns the raw signature without a public key for verification
func (account *Account) SignMessage(message []byte) (crypto.Signature, error) {
	return account.Signer.SignMessage(message)
}

// SimulationAuthenticator creates a new authenticator for simulation purposes
func (account *Account) SimulationAuthenticator() *crypto.AccountAuthenticator {
	return account.Signer.SimulationAuthenticator()
}

// PubKey retrieves the public key for signature verification
func (account *Account) PubKey() crypto.PublicKey {
	return account.Signer.PubKey()
}

// AuthKey retrieves the authentication key associated with the signer
func (account *Account) AuthKey() *crypto.AuthenticationKey {
	return account.Signer.AuthKey()
}

// AccountAddress retrieves the account address
func (account *Account) AccountAddress() AccountAddress {
	return account.Address
}
