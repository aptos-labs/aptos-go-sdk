package aptos

import (
	"github.com/aptos-labs/aptos-go-sdk/crypto"
	"github.com/aptos-labs/aptos-go-sdk/internal/types"
)

// Re-export types so that way the user experience doesn't change

// AccountAddress is a 32 byte address on the Aptos blockchain
// It can represent an Object, an Account, and much more.
type AccountAddress = types.AccountAddress

// Account is a wrapper for a signer, handling the AccountAddress and signing
type Account = types.Account

// AccountZero represents the 0x0 address
var AccountZero = types.AccountZero

// AccountOne represents the 0x1 address
var AccountOne = types.AccountOne

// AccountTwo represents the 0x2 address
var AccountTwo = types.AccountTwo

// AccountThree represents the 0x3 address
var AccountThree = types.AccountThree

// AccountFour represents the 0x4 address
var AccountFour = types.AccountFour

// AccountTen represents the 0xA address
var AccountTen = types.AccountTen

// NewAccountFromSigner creates an account from a Signer, which is most commonly a private key
func NewAccountFromSigner(signer crypto.Signer, accountAddress ...AccountAddress) (*Account, error) {
	return types.NewAccountFromSigner(signer, accountAddress...)
}

// NewEd25519Account creates a legacy Ed25519 account, this is most commonly used in wallets
func NewEd25519Account() (*Account, error) {
	return types.NewEd25519Account()
}

// NewEd25519SingleSenderAccount creates a single signer Ed25519 account
func NewEd25519SingleSenderAccount() (*Account, error) {
	return types.NewEd25519SingleSignerAccount()
}

// NewSecp256k1Account creates a Secp256k1 account
func NewSecp256k1Account() (*Account, error) {
	return types.NewSecp256k1Account()
}

// NewSlhDsaSha2128sAccount creates an SLH-DSA-SHA2-128s (post-quantum) SingleKey account
func NewSlhDsaSha2128sAccount() (*Account, error) {
	return types.NewSlhDsaSha2128sAccount()
}

// NewSlhDsaSha2128sAccountFromMnemonic creates an SLH-DSA-SHA2-128s account from a BIP-39 mnemonic.
// When path is omitted, the default Aptos path m/44'/637'/0'/0'/0' is used.
func NewSlhDsaSha2128sAccountFromMnemonic(mnemonic string, path ...string) (*Account, error) {
	return types.NewSlhDsaSha2128sAccountFromMnemonic(mnemonic, path...)
}

// NewSlhDsaSha2128sAccountFromDerivationPath creates an SLH-DSA-SHA2-128s account from a mnemonic and fully hardened path.
func NewSlhDsaSha2128sAccountFromDerivationPath(mnemonic, path string) (*Account, error) {
	return types.NewSlhDsaSha2128sAccountFromDerivationPath(mnemonic, path)
}

// NewMlDsa44Account creates an ML-DSA-44 (post-quantum, FIPS 204) SingleKey account
func NewMlDsa44Account() (*Account, error) {
	return types.NewMlDsa44Account()
}

// NewMlDsa44AccountFromMnemonic creates an ML-DSA-44 account from a BIP-39 mnemonic.
// When path is omitted, the default Aptos path m/44'/637'/0'/0'/0' is used.
func NewMlDsa44AccountFromMnemonic(mnemonic string, path ...string) (*Account, error) {
	return types.NewMlDsa44AccountFromMnemonic(mnemonic, path...)
}

// NewMlDsa44AccountFromDerivationPath creates an ML-DSA-44 account from a mnemonic and fully hardened path.
func NewMlDsa44AccountFromDerivationPath(mnemonic, path string) (*Account, error) {
	return types.NewMlDsa44AccountFromDerivationPath(mnemonic, path)
}

// NewEd25519AccountFromMnemonic creates a legacy Ed25519 account from a BIP-39 mnemonic.
// When path is omitted, the default Aptos path m/44'/637'/0'/0'/0' is used.
func NewEd25519AccountFromMnemonic(mnemonic string, path ...string) (*Account, error) {
	return types.NewEd25519AccountFromMnemonic(mnemonic, path...)
}

// NewEd25519AccountFromDerivationPath creates a legacy Ed25519 account from a mnemonic and path.
func NewEd25519AccountFromDerivationPath(mnemonic, path string) (*Account, error) {
	return types.NewEd25519AccountFromDerivationPath(mnemonic, path)
}
