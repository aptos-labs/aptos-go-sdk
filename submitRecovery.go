package aptos

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/aptos-labs/aptos-go-sdk/api"
)

const (
	submitLookupAttempts = 3
	submitLookupInterval = 250 * time.Millisecond
	submitLookupTimeout  = 5 * time.Second
)

// UnknownSubmissionError is returned when it is not known whether the node accepted submitted transactions, for example
// because of a timeout. The transactions may still be committed until they expire.
//
// Look up the hashes before building a replacement, otherwise the same action can be executed twice. Submitting the same
// signed transaction again is safe.
type UnknownSubmissionError struct {
	Hashes []string // Hashes of the transactions whose outcome is unknown
	Err    error    // Err is the error of the submission
}

// Error returns a string representation of the UnknownSubmissionError
//
// Implements:
//   - [Error]
func (e *UnknownSubmissionError) Error() string {
	return fmt.Sprintf("unknown if transaction %s was submitted: %v", strings.Join(e.Hashes, ", "), e.Err)
}

// Unwrap returns the error of the submission
func (e *UnknownSubmissionError) Unwrap() error {
	return e.Err
}

// isAmbiguousSubmitError tells if the node may have accepted the transaction, despite the error
func isAmbiguousSubmitError(err error) bool {
	var httpErr *HttpError
	if !errors.As(err, &httpErr) {
		// No response, or not a complete one
		return true
	}
	return httpErr.StatusCode == http.StatusRequestTimeout || httpErr.StatusCode >= http.StatusInternalServerError
}

// lookupSubmitted looks for a submitted transaction, pending or committed. It returns nil if it could not be found.
func (rc *NodeClient) lookupSubmitted(hash string) *api.Transaction {
	ctx, cancel := context.WithTimeout(context.Background(), submitLookupTimeout)
	defer cancel()

	for i := range submitLookupAttempts {
		if i > 0 {
			time.Sleep(submitLookupInterval)
		}
		txn, err := getWithContext[*api.Transaction](ctx, rc, rc.baseUrl.JoinPath("transactions/by_hash", hash).String())
		if err == nil && txn != nil {
			return txn
		}
	}
	return nil
}

// lookupUnsubmitted gives the hashes of the transactions that the node doesn't know
func (rc *NodeClient) lookupUnsubmitted(signedTxns []*SignedTransaction) ([]string, error) {
	hashes := make([]string, len(signedTxns))
	for i, txn := range signedTxns {
		hash, err := txn.Hash()
		if err != nil {
			return nil, err
		}
		hashes[i] = hash
	}

	channels := make([]chan ConcResponse[*api.Transaction], len(hashes))
	for i, hash := range hashes {
		channels[i] = make(chan ConcResponse[*api.Transaction], 1)
		go fetch(func() (*api.Transaction, error) {
			return rc.lookupSubmitted(hash), nil
		}, channels[i])
	}
	var unknown []string
	for i, ch := range channels {
		if response := <-ch; response.Result == nil {
			unknown = append(unknown, hashes[i])
		}
	}
	return unknown, nil
}

// submitResponseFromTransaction builds the response of a submission from a transaction that was looked up
func submitResponseFromTransaction(txn *api.Transaction, hash string, signedTxn *SignedTransaction) *api.SubmitTransactionResponse {
	switch inner := txn.Inner.(type) {
	case *api.PendingTransaction:
		return inner
	case *api.UserTransaction:
		return &api.SubmitTransactionResponse{
			Hash:                    inner.Hash,
			Sender:                  inner.Sender,
			SequenceNumber:          inner.SequenceNumber,
			ReplayProtectionNonce:   inner.ReplayProtectionNonce,
			MaxGasAmount:            inner.MaxGasAmount,
			GasUnitPrice:            inner.GasUnitPrice,
			ExpirationTimestampSecs: inner.ExpirationTimestampSecs,
			Payload:                 inner.Payload,
			Signature:               inner.Signature,
		}
	default:
		raw := signedTxn.Transaction
		return &api.SubmitTransactionResponse{
			Hash:                    hash,
			Sender:                  &raw.Sender,
			SequenceNumber:          raw.SequenceNumber,
			MaxGasAmount:            raw.MaxGasAmount,
			GasUnitPrice:            raw.GasUnitPrice,
			ExpirationTimestampSecs: raw.ExpirationTimestampSeconds,
		}
	}
}
