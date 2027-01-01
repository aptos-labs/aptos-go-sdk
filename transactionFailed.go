package aptos

import (
	"fmt"

	"github.com/aptos-labs/aptos-go-sdk/api"
)

// TransactionFailedError is returned when a transaction was committed, but its execution failed. The sender still paid
// for gas, and the sequence number is used.
type TransactionFailedError struct {
	Hash        string           // Hash of the transaction
	VmStatus    string           // VmStatus is the reason of the failure, empty if it is unknown
	Transaction *api.Transaction // Transaction is the committed transaction
}

// Error returns a string representation of the TransactionFailedError
//
// Implements:
//   - [Error]
func (e *TransactionFailedError) Error() string {
	return fmt.Sprintf("transaction %s was committed, but failed: %s", e.Hash, e.VmStatus)
}

// transactionFailure gives a [TransactionFailedError] if the execution of a committed transaction failed
func transactionFailure(hash string, txn *api.Transaction) error {
	if success := txn.Success(); success == nil || *success {
		return nil
	}
	failure := &TransactionFailedError{Hash: hash, Transaction: txn}
	if userTxn, err := txn.UserTransaction(); err == nil {
		failure.VmStatus = userTxn.VmStatus
	}
	return failure
}
