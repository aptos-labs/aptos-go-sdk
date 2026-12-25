package aptos

import (
	"bytes"
	"errors"
	"fmt"

	"github.com/aptos-labs/aptos-go-sdk/v2/internal/bcs"
	"github.com/aptos-labs/aptos-go-sdk/v2/internal/crypto"
)

// This file is the public BCS byte API for transactions. It lets callers move
// transactions between processes or machines — for example, build and sign on
// an air-gapped host, then submit the bytes from an online one — without
// importing the internal bcs package.
//
// Every *FromBytes parser is strict: it uses the bounded BCS decoders, rejects
// trailing bytes, and rejects any input that does not re-encode to exactly the
// same bytes (a non-canonical encoding), so for a successfully parsed value v,
// v.Bytes() always returns the original input and, for a SignedTransaction,
// v.Hash() is the hash of the input.

// ErrNonCanonicalBCS is returned by the *FromBytes parsers when the input
// decodes but does not re-encode to the same bytes.
var ErrNonCanonicalBCS = errors.New("bcs: non-canonical encoding")

// parseStrict decodes data into v and checks that it is the canonical
// encoding of v.
func parseStrict(what string, v bcs.Struct, data []byte) error {
	if err := bcs.Deserialize(v, data); err != nil {
		return fmt.Errorf("failed to parse %s: %w", what, err)
	}
	reencoded, err := bcs.Serialize(v)
	if err != nil {
		return fmt.Errorf("failed to parse %s: %w", what, err)
	}
	if !bytes.Equal(reencoded, data) {
		return fmt.Errorf("failed to parse %s: %w", what, ErrNonCanonicalBCS)
	}
	return nil
}

// Bytes returns the BCS encoding of the raw (unsigned) transaction.
//
// Use [RawTransactionFromBytes] to parse it back.
func (txn *RawTransaction) Bytes() ([]byte, error) {
	if txn == nil {
		return nil, errors.New("nil raw transaction")
	}
	return bcs.Serialize(txn)
}

// RawTransactionFromBytes parses a BCS-encoded raw transaction, as produced by
// [RawTransaction.Bytes].
//
// The input must be exactly one canonical encoding: trailing bytes and
// non-canonical encodings are rejected.
func RawTransactionFromBytes(data []byte) (*RawTransaction, error) {
	txn := &RawTransaction{}
	if err := parseStrict("raw transaction", txn, data); err != nil {
		return nil, err
	}
	return txn, nil
}

// Bytes returns the BCS encoding of the signed transaction. This is exactly
// the body the node's POST /transactions endpoint accepts with content type
// application/x.aptos.signed_transaction+bcs.
//
// Use [SignedTransactionFromBytes] to parse it back, then submit it with
// [Client.SubmitTransaction].
func (txn *SignedTransaction) Bytes() ([]byte, error) {
	if txn == nil {
		return nil, errors.New("nil signed transaction")
	}
	return bcs.Serialize(txn)
}

// MaxTransactionSizeBytes is the maximum size of a BCS-encoded [SignedTransaction]
// accepted by Aptos nodes (64 KiB).
const MaxTransactionSizeBytes = crypto.MaxTransactionSizeBytes

// ErrTransactionTooLarge is returned when a [SignedTransaction] would exceed
// [MaxTransactionSizeBytes] (e.g. a MultiKey authenticator with many post-quantum
// SLH-DSA or ML-DSA-44 signatures), or when a [MultiKeySigner]'s authenticator
// alone would.
var ErrTransactionTooLarge = crypto.ErrTransactionTooLarge

// checkSignedTransactionSize returns [ErrTransactionTooLarge] if size bytes
// exceeds [MaxTransactionSizeBytes].
func checkSignedTransactionSize(size int) error {
	if size > MaxTransactionSizeBytes {
		return fmt.Errorf("%w: signed transaction is %d bytes, maximum is %d bytes", ErrTransactionTooLarge, size, MaxTransactionSizeBytes)
	}
	return nil
}

// CheckSize returns an error wrapping [ErrTransactionTooLarge] if the
// BCS-encoded transaction exceeds [MaxTransactionSizeBytes], or the
// serialization error if it cannot be encoded. It is checked by
// [SignTransaction], the New*SignedTransaction constructors and on submit.
func (txn *SignedTransaction) CheckSize() error {
	txnBytes, err := txn.Bytes()
	if err != nil {
		return err
	}
	return checkSignedTransactionSize(len(txnBytes))
}

// enforceSignedTransactionSize is used by the signed transaction constructors:
// it rejects oversized transactions but leaves serialization errors (e.g.
// incomplete fields) to be reported when the transaction is encoded, as before.
func enforceSignedTransactionSize(txn *SignedTransaction) (*SignedTransaction, error) {
	txnBytes, err := txn.Bytes()
	if err != nil {
		return txn, nil //nolint:nilerr // serialization errors surface on encode/submit
	}
	if err := checkSignedTransactionSize(len(txnBytes)); err != nil {
		return nil, err
	}
	return txn, nil
}

// SignedTransactionFromBytes parses a BCS-encoded signed transaction, as
// produced by [SignedTransaction.Bytes] (or any other Aptos SDK).
//
// The input must be exactly one canonical encoding: trailing bytes and
// non-canonical encodings are rejected. Parsing does not verify signatures;
// call txn.Authenticator.Verify with the appropriate signing message for that.
func SignedTransactionFromBytes(data []byte) (*SignedTransaction, error) {
	txn := &SignedTransaction{}
	if err := parseStrict("signed transaction", txn, data); err != nil {
		return nil, err
	}
	return txn, nil
}

// AccountAuthenticatorFromBytes parses a BCS-encoded account authenticator, as
// produced by [AccountAuthenticator.Bytes]. Use it to collect individual
// signatures (sender, secondary signers, fee payer) from other parties when
// assembling a multi-agent or fee-payer transaction.
//
// The input must be exactly one canonical encoding: trailing bytes and
// non-canonical encodings are rejected.
func AccountAuthenticatorFromBytes(data []byte) (*AccountAuthenticator, error) {
	auth := &AccountAuthenticator{}
	if err := parseStrict("account authenticator", auth, data); err != nil {
		return nil, err
	}
	return auth, nil
}

// RawTransactionWithData variants.
const (
	rawTransactionWithDataMultiAgent = 0
	rawTransactionWithDataFeePayer   = 1
)

// Bytes returns the BCS encoding of the multi-agent RawTransactionWithData
// (the bytes that follow the signing-message prehash).
//
// Use [MultiAgentTransactionFromBytes] to parse it back.
func (txn *MultiAgentTransaction) Bytes() ([]byte, error) {
	if txn == nil {
		return nil, errors.New("nil multi-agent transaction")
	}
	return bcs.Serialize(txn)
}

// UnmarshalBCS deserializes a MultiAgentTransaction (a RawTransactionWithData
// with the MultiAgent variant).
func (txn *MultiAgentTransaction) UnmarshalBCS(des *bcs.Deserializer) {
	if v := des.U8(); des.Error() == nil && v != rawTransactionWithDataMultiAgent {
		des.SetError(fmt.Errorf("expected MultiAgent RawTransactionWithData variant %d, got %d", rawTransactionWithDataMultiAgent, v))
		return
	}
	txn.RawTxn = &RawTransaction{}
	txn.RawTxn.UnmarshalBCS(des)
	txn.SecondarySigners = deserializeAddresses(des)
}

// MultiAgentTransactionFromBytes parses a BCS-encoded multi-agent
// RawTransactionWithData, as produced by [MultiAgentTransaction.Bytes].
//
// The input must be exactly one canonical encoding: trailing bytes and
// non-canonical encodings are rejected.
func MultiAgentTransactionFromBytes(data []byte) (*MultiAgentTransaction, error) {
	txn := &MultiAgentTransaction{}
	if err := parseStrict("multi-agent transaction", txn, data); err != nil {
		return nil, err
	}
	return txn, nil
}

// Bytes returns the BCS encoding of the fee-payer RawTransactionWithData
// (the bytes that follow the signing-message prehash).
//
// Use [FeePayerTransactionFromBytes] to parse it back.
func (txn *FeePayerTransaction) Bytes() ([]byte, error) {
	if txn == nil {
		return nil, errors.New("nil fee payer transaction")
	}
	return bcs.Serialize(txn)
}

// UnmarshalBCS deserializes a FeePayerTransaction (a RawTransactionWithData
// with the MultiAgentWithFeePayer variant).
func (txn *FeePayerTransaction) UnmarshalBCS(des *bcs.Deserializer) {
	if v := des.U8(); des.Error() == nil && v != rawTransactionWithDataFeePayer {
		des.SetError(fmt.Errorf("expected FeePayer RawTransactionWithData variant %d, got %d", rawTransactionWithDataFeePayer, v))
		return
	}
	txn.RawTxn = &RawTransaction{}
	txn.RawTxn.UnmarshalBCS(des)
	txn.SecondarySigners = deserializeAddresses(des)
	txn.FeePayer.UnmarshalBCS(des)
}

// FeePayerTransactionFromBytes parses a BCS-encoded fee-payer
// RawTransactionWithData, as produced by [FeePayerTransaction.Bytes].
//
// The input must be exactly one canonical encoding: trailing bytes and
// non-canonical encodings are rejected.
func FeePayerTransactionFromBytes(data []byte) (*FeePayerTransaction, error) {
	txn := &FeePayerTransaction{}
	if err := parseStrict("fee payer transaction", txn, data); err != nil {
		return nil, err
	}
	return txn, nil
}

// deserializeAddresses reads a length-prefixed sequence of addresses with the
// bounded sequence decoder.
func deserializeAddresses(des *bcs.Deserializer) []AccountAddress {
	return bcs.DeserializeSequenceFunc(des, func(des *bcs.Deserializer) AccountAddress {
		var addr AccountAddress
		addr.UnmarshalBCS(des)
		return addr
	})
}

// deserializeAccountAuthenticators reads a length-prefixed sequence of account
// authenticators with the bounded sequence decoder.
func deserializeAccountAuthenticators(des *bcs.Deserializer) []*AccountAuthenticator {
	return bcs.DeserializeSequenceFunc(des, func(des *bcs.Deserializer) *AccountAuthenticator {
		auth := &AccountAuthenticator{}
		auth.UnmarshalBCS(des)
		return auth
	})
}

// deserializeTypeTags reads a length-prefixed sequence of type tags with the
// bounded sequence decoder.
func deserializeTypeTags(des *bcs.Deserializer) []TypeTag {
	return bcs.DeserializeSequenceFunc(des, func(des *bcs.Deserializer) TypeTag {
		var tt TypeTag
		tt.UnmarshalBCS(des)
		return tt
	})
}
