package aptos

import (
	"errors"
	"fmt"

	"github.com/aptos-labs/aptos-go-sdk/bcs"
	"github.com/aptos-labs/aptos-go-sdk/crypto"
)

// SignedTransactionVariant is the variant for a signed transaction
type SignedTransactionVariant uint8

// TransactionSigner is a generic interface for a way to sign transactions.  The default implementation is Account
//
// Note that AccountAddress is needed to be the correct on-chain value for proper signing.  This may differ from the
// AuthKey provided by the crypto.Signer
type TransactionSigner interface {
	crypto.Signer

	// AccountAddress returns the address of the signer, this may differ from the AuthKey derived from the inner signer
	AccountAddress() AccountAddress
}

// region SignedTransaction

// MaxTransactionSizeBytes is the maximum size of a BCS-encoded [SignedTransaction] accepted
// by Aptos nodes (64 KiB).
const MaxTransactionSizeBytes = crypto.MaxTransactionSizeBytes

// ErrTransactionTooLarge is returned when a [SignedTransaction] would exceed
// [MaxTransactionSizeBytes] (e.g. a MultiKey authenticator with many post-quantum
// SLH-DSA or ML-DSA-44 signatures).
var ErrTransactionTooLarge = crypto.ErrTransactionTooLarge

// checkSignedTransactionSize returns [ErrTransactionTooLarge] if size bytes exceeds
// [MaxTransactionSizeBytes].
func checkSignedTransactionSize(size int) error {
	if size > MaxTransactionSizeBytes {
		return fmt.Errorf("%w: signed transaction is %d bytes, maximum is %d bytes", ErrTransactionTooLarge, size, MaxTransactionSizeBytes)
	}
	return nil
}

// CheckSize returns an error wrapping [ErrTransactionTooLarge] if the BCS-encoded
// transaction exceeds [MaxTransactionSizeBytes], or the serialization error if it cannot
// be encoded. It is checked when building single-sender signed transactions and when
// submitting; call it yourself for multi-agent / fee-payer transactions built offline.
func (txn *SignedTransaction) CheckSize() error {
	txnBytes, err := bcs.Serialize(txn)
	if err != nil {
		return err
	}
	return checkSignedTransactionSize(len(txnBytes))
}

// UserTransactionVariant is the variant for a transaction submitted by a user.  For now, we don't support any others,
// because they can't be submitted.
const UserTransactionVariant SignedTransactionVariant = 0

// SignedTransaction a raw transaction plus its authenticator for a fully verifiable message
type SignedTransaction struct {
	Transaction   *RawTransaction           // The transaction here is always a [RawTransaction], the rest of the information is in the authenticator
	Authenticator *TransactionAuthenticator // The authenticator for a transaction (can't be be a standalone [crypto.AccountAuthenticator])
}

// Verify checks a signed transaction's signatures against the message each signer
// signed, following the on-chain rules: single-signer authenticators sign the
// [RawTransaction], multi-agent and fee-payer authenticators sign the
// [RawTransactionWithData]. For fee-payer transactions the sender and secondary
// signers may sign over either the fee payer address or the zero address, while
// the fee payer must sign over its own address.
func (txn *SignedTransaction) Verify() error {
	if txn.Transaction == nil || txn.Authenticator == nil || txn.Authenticator.Auth == nil {
		return errors.New("signed transaction is incomplete")
	}
	switch auth := txn.Authenticator.Auth.(type) {
	case *MultiAgentTransactionAuthenticator:
		bytes, err := NewMultiAgentRawTransactionWithData(txn.Transaction, auth.SecondarySignerAddresses).SigningMessage()
		if err != nil {
			return err
		}
		if auth.Verify(bytes) {
			return nil
		}
	case *FeePayerTransactionAuthenticator:
		return verifyFeePayer(txn.Transaction, auth)
	default:
		bytes, err := txn.Transaction.SigningMessage()
		if err != nil {
			return err
		}
		if txn.Authenticator.Verify(bytes) {
			return nil
		}
	}
	return errors.New("signature is invalid")
}

// verifyFeePayer mirrors aptos-core TransactionAuthenticator::verify for FeePayer.
func verifyFeePayer(rawTxn *RawTransaction, auth *FeePayerTransactionAuthenticator) error {
	if auth.Sender == nil || auth.FeePayer == nil || auth.FeePayerAuthenticator == nil {
		return errors.New("fee payer authenticator is incomplete")
	}
	withFeePayer, err := NewFeePayerRawTransactionWithData(rawTxn, *auth.FeePayer, auth.SecondarySignerAddresses).SigningMessage()
	if err != nil {
		return err
	}
	withZero, err := NewFeePayerRawTransactionWithData(rawTxn, AccountZero, auth.SecondarySignerAddresses).SigningMessage()
	if err != nil {
		return err
	}
	signers := make([]*crypto.AccountAuthenticator, 0, 1+len(auth.SecondarySigners))
	signers = append(signers, auth.Sender)
	for i := range auth.SecondarySigners {
		signers = append(signers, &auth.SecondarySigners[i])
	}
	for _, signer := range signers {
		if !signer.Verify(withZero) && !signer.Verify(withFeePayer) {
			return errors.New("signature is invalid")
		}
	}
	if !auth.FeePayerAuthenticator.Verify(withFeePayer) {
		return errors.New("fee payer signature is invalid")
	}
	return nil
}

// TransactionPrefix is a cached hash prefix for taking transaction hashes
//
// It is set at startup, and must not be changed while transactions are hashed.
var TransactionPrefix = transactionPrefix()

func transactionPrefix() *[]byte {
	hash := Sha3256Hash([][]byte{[]byte("APTOS::Transaction")})
	return &hash
}

// Hash takes the hash of the SignedTransaction
//
// Note: At the moment, this assumes that the transaction is a UserTransaction
func (txn *SignedTransaction) Hash() (string, error) {
	prefix := TransactionPrefix
	if prefix == nil {
		prefix = transactionPrefix()
	}

	txnBytes, err := bcs.Serialize(txn)
	if err != nil {
		return "", err
	}

	// Transaction signature is defined as, the domain separated prefix based on struct (Transaction)
	// Then followed by the type of the transaction for the enum, UserTransaction is 0
	// Then followed by BCS encoded bytes of the signed transaction
	hashBytes := Sha3256Hash([][]byte{*prefix, {byte(UserTransactionVariant)}, txnBytes})
	return BytesToHex(hashBytes), nil
}

// region SignedTransaction bcs.Struct
func (txn *SignedTransaction) MarshalBCS(ser *bcs.Serializer) {
	txn.Transaction.MarshalBCS(ser)
	txn.Authenticator.MarshalBCS(ser)
}

func (txn *SignedTransaction) UnmarshalBCS(des *bcs.Deserializer) {
	txn.Transaction = &RawTransaction{}
	txn.Transaction.UnmarshalBCS(des)
	txn.Authenticator = &TransactionAuthenticator{}
	txn.Authenticator.UnmarshalBCS(des)
}

// endregion
// endregion
