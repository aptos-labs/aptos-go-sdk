package aptos

import (
	"crypto/sha3"
	"encoding/json"
	"fmt"
	"sync"

	"github.com/aptos-labs/aptos-go-sdk/bcs"
	"github.com/aptos-labs/aptos-go-sdk/crypto"
)

// region RawTransaction
var (
	rawTransactionPrehash         []byte
	rawTransactionWithPrehashOnce sync.Once
)

const rawTransactionPrehashStr = "APTOS::RawTransaction"

// RawTransactionPrehash Return the sha3-256 prehash for RawTransaction
// Do not write to the []byte returned
func RawTransactionPrehash() []byte {
	// Cache the prehash
	rawTransactionWithPrehashOnce.Do(func() {
		b32 := sha3.Sum256([]byte(rawTransactionPrehashStr))
		rawTransactionPrehash = b32[:]
	})
	return rawTransactionPrehash
}

type RawTransactionImpl interface {
	bcs.Struct

	// SigningMessage creates a raw signing message for the transaction
	// Note that this should only be used externally if signing transactions outside the SDK.  Otherwise, use Sign.
	SigningMessage() (message []byte, err error)

	// Sign signs a transaction and returns the associated AccountAuthenticator, it will underneath sign the SigningMessage
	Sign(signer crypto.Signer) (*crypto.AccountAuthenticator, error)
}

// RawTransaction representation of a transaction's parts prior to signing
// Implements crypto.MessageSigner, crypto.Signer, bcs.Struct
type RawTransaction struct {
	Sender         AccountAddress
	SequenceNumber uint64
	Payload        TransactionPayload
	MaxGasAmount   uint64
	GasUnitPrice   uint64

	// ExpirationTimestampSeconds is seconds since Unix epoch
	ExpirationTimestampSeconds uint64

	ChainId uint8
}

func (txn *RawTransaction) SignedTransaction(sender crypto.Signer) (*SignedTransaction, error) {
	auth, err := txn.Sign(sender)
	if err != nil {
		return nil, err
	}
	return txn.SignedTransactionWithAuthenticator(auth)
}

// SignedTransactionWithAuthenticator signs the sender only signed transaction
//
// Returns an error wrapping [ErrTransactionTooLarge] if the signed transaction would exceed
// [MaxTransactionSizeBytes].
func (txn *RawTransaction) SignedTransactionWithAuthenticator(auth *crypto.AccountAuthenticator) (*SignedTransaction, error) {
	txnAuth, err := NewTransactionAuthenticator(auth)
	if err != nil {
		return nil, err
	}
	signed := &SignedTransaction{
		Transaction:   txn,
		Authenticator: txnAuth,
	}
	// Only the size is enforced here; serialization errors (e.g. incomplete fields)
	// are reported when the transaction is encoded, as before.
	if txnBytes, err := bcs.Serialize(signed); err == nil {
		if err := checkSignedTransactionSize(len(txnBytes)); err != nil {
			return nil, err
		}
	}
	return signed, nil
}

// region RawTransaction bcs.Struct
func (txn *RawTransaction) MarshalBCS(ser *bcs.Serializer) {
	txn.Sender.MarshalBCS(ser)
	ser.U64(txn.SequenceNumber)
	txn.Payload.MarshalBCS(ser)
	ser.U64(txn.MaxGasAmount)
	ser.U64(txn.GasUnitPrice)
	ser.U64(txn.ExpirationTimestampSeconds)
	ser.U8(txn.ChainId)
}

func (txn *RawTransaction) UnmarshalBCS(des *bcs.Deserializer) {
	txn.Sender.UnmarshalBCS(des)
	txn.SequenceNumber = des.U64()
	txn.Payload.UnmarshalBCS(des)
	txn.MaxGasAmount = des.U64()
	txn.GasUnitPrice = des.U64()
	txn.ExpirationTimestampSeconds = des.U64()
	txn.ChainId = des.U8()
}

// endregion

// region RawTransaction MessageSigner

// SigningMessage generates the bytes needed to be signed by a signer
func (txn *RawTransaction) SigningMessage() ([]byte, error) {
	txnBytes, err := bcs.Serialize(txn)
	if err != nil {
		return nil, err
	}
	prehash := RawTransactionPrehash()
	message := make([]byte, len(prehash)+len(txnBytes))
	copy(message, prehash)
	copy(message[len(prehash):], txnBytes)
	return message, nil
}

// endregion

// region RawTransaction Signer
func (txn *RawTransaction) Sign(signer crypto.Signer) (*crypto.AccountAuthenticator, error) {
	message, err := txn.SigningMessage()
	if err != nil {
		return nil, err
	}
	return signer.Sign(message)
}

// String returns a JSON formatted string representation of the RawTransaction
func (txn *RawTransaction) String() string {
	jsonBytes, err := json.MarshalIndent(txn, "", "  ")
	if err != nil {
		return fmt.Sprintf("Error marshaling RawTransaction: %v", err)
	}
	return string(jsonBytes)
}

// endregion
// endregion

// region RawTransactionWithData
var (
	rawTransactionWithDataPrehash     []byte
	rawTransactionWithDataPrehashOnce sync.Once
)

const rawTransactionWithDataPrehashStr = "APTOS::RawTransactionWithData"

// RawTransactionWithDataPrehash Return the sha3-256 prehash for RawTransactionWithData
// Do not write to the []byte returned
func RawTransactionWithDataPrehash() []byte {
	// Cache the prehash
	rawTransactionWithDataPrehashOnce.Do(func() {
		b32 := sha3.Sum256([]byte(rawTransactionWithDataPrehashStr))
		rawTransactionWithDataPrehash = b32[:]
	})
	return rawTransactionWithDataPrehash
}

type RawTransactionWithDataVariant uint32

const (
	MultiAgentRawTransactionWithDataVariant             RawTransactionWithDataVariant = 0
	MultiAgentWithFeePayerRawTransactionWithDataVariant RawTransactionWithDataVariant = 1
)

type RawTransactionWithDataImpl interface {
	bcs.Struct
}

// RawTransactionWithData is a [RawTransaction] together with the additional signer
// addresses that multi-agent and fee-payer transactions sign over. Create one with
// [NewMultiAgentRawTransactionWithData], [NewFeePayerRawTransactionWithData] or
// [NodeClient.BuildTransactionMultiAgent].
type RawTransactionWithData struct {
	Variant RawTransactionWithDataVariant
	Inner   RawTransactionWithDataImpl
}

// NewMultiAgentRawTransactionWithData wraps rawTxn for a multi-agent transaction with
// the given secondary signer addresses, without contacting a node (e.g. for offline
// signing).
func NewMultiAgentRawTransactionWithData(rawTxn *RawTransaction, secondarySigners []AccountAddress) *RawTransactionWithData {
	return &RawTransactionWithData{
		Variant: MultiAgentRawTransactionWithDataVariant,
		Inner: &MultiAgentRawTransactionWithData{
			RawTxn:           rawTxn,
			SecondarySigners: secondarySigners,
		},
	}
}

// NewFeePayerRawTransactionWithData wraps rawTxn for a fee-payer (sponsored) transaction
// paid by feePayer, with optional secondary signer addresses, without contacting a node
// (e.g. for offline signing). Sign it with [RawTransactionWithData.Sign] for the sender,
// every secondary signer and the fee payer, then assemble it with
// [RawTransactionWithData.ToFeePayerSignedTransaction].
func NewFeePayerRawTransactionWithData(rawTxn *RawTransaction, feePayer AccountAddress, secondarySigners []AccountAddress) *RawTransactionWithData {
	return &RawTransactionWithData{
		Variant: MultiAgentWithFeePayerRawTransactionWithDataVariant,
		Inner: &MultiAgentWithFeePayerRawTransactionWithData{
			RawTxn:           rawTxn,
			FeePayer:         &feePayer,
			SecondarySigners: secondarySigners,
		},
	}
}

func (txn *RawTransactionWithData) SetFeePayer(
	feePayer AccountAddress,
) bool {
	if inner, ok := txn.Inner.(*MultiAgentWithFeePayerRawTransactionWithData); ok {
		inner.FeePayer = &feePayer
		return true
	}

	return false
}

func (txn *RawTransactionWithData) ToMultiAgentSignedTransaction(
	sender *crypto.AccountAuthenticator,
	additionalSigners []crypto.AccountAuthenticator,
) (*SignedTransaction, bool) {
	switch multiAgent := txn.Inner.(type) {
	case *MultiAgentRawTransactionWithData:
		return &SignedTransaction{
			Transaction: multiAgent.RawTxn,
			Authenticator: &TransactionAuthenticator{
				Variant: TransactionAuthenticatorMultiAgent,
				Auth: &MultiAgentTransactionAuthenticator{
					Sender:                   sender,
					SecondarySignerAddresses: multiAgent.SecondarySigners,
					SecondarySigners:         additionalSigners,
				},
			},
		}, true
	default:
		return nil, false
	}
}

func (txn *RawTransactionWithData) ToFeePayerSignedTransaction(
	sender *crypto.AccountAuthenticator,
	feePayerAuthenticator *crypto.AccountAuthenticator,
	additionalSigners []crypto.AccountAuthenticator,
) (*SignedTransaction, bool) {
	switch feePayerTxn := txn.Inner.(type) {
	case *MultiAgentWithFeePayerRawTransactionWithData:
		return &SignedTransaction{
			Transaction: feePayerTxn.RawTxn,
			Authenticator: &TransactionAuthenticator{
				Variant: TransactionAuthenticatorFeePayer,
				Auth: &FeePayerTransactionAuthenticator{
					Sender:                   sender,
					SecondarySignerAddresses: feePayerTxn.SecondarySigners,
					SecondarySigners:         additionalSigners,
					FeePayer:                 feePayerTxn.FeePayer,
					FeePayerAuthenticator:    feePayerAuthenticator,
				},
			},
		}, true
	default:
		return nil, false
	}
}

// MarshalTypeScriptBCS converts to RawTransactionWithData to the TypeScript type MultiAgentTransaction
func (txn *RawTransactionWithData) MarshalTypeScriptBCS(ser *bcs.Serializer) {
	switch inner := txn.Inner.(type) {
	case *MultiAgentRawTransactionWithData:
		ser.Struct(inner.RawTxn)
		bcs.SerializeSequence(inner.SecondarySigners, ser)
		ser.Bool(false)
	case *MultiAgentWithFeePayerRawTransactionWithData:
		ser.Struct(inner.RawTxn)
		bcs.SerializeSequence(inner.SecondarySigners, ser)
		ser.Bool(true)
		ser.Struct(inner.FeePayer)
	}
}

// UnmarshalTypeScriptBCS converts to RawTransactionWithData from the TypeScript type MultiAgentTransaction
func (txn *RawTransactionWithData) UnmarshalTypeScriptBCS(des *bcs.Deserializer) {
	rawTxn := &RawTransaction{}
	des.Struct(rawTxn)
	secondarySigners := bcs.DeserializeSequence[AccountAddress](des)
	feePayer := bcs.DeserializeOption(des, func(des *bcs.Deserializer, out *AccountAddress) {
		des.Struct(out)
	})
	if des.Error() != nil {
		return
	}

	if feePayer == nil {
		txn.Variant = MultiAgentRawTransactionWithDataVariant
		txn.Inner = &MultiAgentRawTransactionWithData{
			RawTxn:           rawTxn,
			SecondarySigners: secondarySigners,
		}
	} else {
		txn.Variant = MultiAgentWithFeePayerRawTransactionWithDataVariant
		txn.Inner = &MultiAgentWithFeePayerRawTransactionWithData{
			RawTxn:           rawTxn,
			SecondarySigners: secondarySigners,
			FeePayer:         feePayer,
		}
	}
}

// region RawTransactionWithData Signer
func (txn *RawTransactionWithData) Sign(signer crypto.Signer) (*crypto.AccountAuthenticator, error) {
	message, err := txn.SigningMessage()
	if err != nil {
		return nil, err
	}
	return signer.Sign(message)
}

// endregion

// region RawTransactionWithData MessageSigner
func (txn *RawTransactionWithData) SigningMessage() ([]byte, error) {
	txnBytes, err := bcs.Serialize(txn)
	if err != nil {
		return nil, err
	}
	prehash := RawTransactionWithDataPrehash()
	message := make([]byte, len(prehash)+len(txnBytes))
	copy(message, prehash)
	copy(message[len(prehash):], txnBytes)
	return message, nil
}

// endregion

// region RawTransactionWithData bcs.Struct
func (txn *RawTransactionWithData) MarshalBCS(ser *bcs.Serializer) {
	ser.Uleb128(uint32(txn.Variant))
	ser.Struct(txn.Inner)
}

func (txn *RawTransactionWithData) UnmarshalBCS(des *bcs.Deserializer) {
	txn.Variant = RawTransactionWithDataVariant(des.Uleb128())
	switch txn.Variant {
	case MultiAgentRawTransactionWithDataVariant:
		txn.Inner = &MultiAgentRawTransactionWithData{}
	case MultiAgentWithFeePayerRawTransactionWithDataVariant:
		txn.Inner = &MultiAgentWithFeePayerRawTransactionWithData{}
	default:
		des.SetError(fmt.Errorf("unknown RawTransactionWithData variant %d", txn.Variant))
		return
	}
	des.Struct(txn.Inner)
}

// endregion
// endregion

// region MultiAgentRawTransactionWithData
type MultiAgentRawTransactionWithData struct {
	RawTxn           *RawTransaction
	SecondarySigners []AccountAddress
}

// region MultiAgentRawTransactionWithData bcs.Struct
func (txn *MultiAgentRawTransactionWithData) MarshalBCS(ser *bcs.Serializer) {
	ser.Struct(txn.RawTxn)
	bcs.SerializeSequence(txn.SecondarySigners, ser)
}

func (txn *MultiAgentRawTransactionWithData) UnmarshalBCS(des *bcs.Deserializer) {
	txn.RawTxn = &RawTransaction{}
	des.Struct(txn.RawTxn)
	txn.SecondarySigners = bcs.DeserializeSequence[AccountAddress](des)
}

// String returns a JSON formatted string representation of the RawTransactionWithData
func (txn *RawTransactionWithData) String() string {
	jsonBytes, err := json.MarshalIndent(txn, "", "  ")
	if err != nil {
		return fmt.Sprintf("Error marshaling RawTransactionWithData: %v", err)
	}
	return string(jsonBytes)
}

// endregion
// endregion

// region MultiAgentWithFeePayerRawTransactionWithData
type MultiAgentWithFeePayerRawTransactionWithData struct {
	RawTxn           *RawTransaction
	SecondarySigners []AccountAddress
	FeePayer         *AccountAddress
}

// region MultiAgentWithFeePayerRawTransactionWithData bcs.Struct
func (txn *MultiAgentWithFeePayerRawTransactionWithData) MarshalBCS(ser *bcs.Serializer) {
	ser.Struct(txn.RawTxn)
	bcs.SerializeSequence(txn.SecondarySigners, ser)
	ser.Struct(txn.FeePayer)
}

func (txn *MultiAgentWithFeePayerRawTransactionWithData) UnmarshalBCS(des *bcs.Deserializer) {
	txn.RawTxn = &RawTransaction{}
	des.Struct(txn.RawTxn)
	txn.SecondarySigners = bcs.DeserializeSequence[AccountAddress](des)
	txn.FeePayer = &AccountAddress{}
	des.Struct(txn.FeePayer)
}

// endregion
// endregion
