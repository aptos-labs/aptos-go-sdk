package aptos

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"
)

const (
	// maxPollBackoff bounds the time between polls after errors, unless the
	// poll interval is longer.
	maxPollBackoff = 2 * time.Second
	// finalPollTimeout bounds the last poll, which starts at the deadline.
	finalPollTimeout = 1 * time.Second

	submitLookupAttempts    = 3
	submitLookupInterval    = 250 * time.Millisecond
	submitLookupTimeout     = 5 * time.Second
	submitLookupConcurrency = 10
)

// UnknownSubmissionError is returned when it is not known whether the node
// accepted submitted transactions, for example because of a timeout. The
// transactions may still be committed until they expire.
//
// Look up the hashes before building a replacement, otherwise the same action
// can be executed twice. Submitting the same signed transaction again is safe.
type UnknownSubmissionError struct {
	// Hashes are the hashes of the transactions whose outcome is unknown.
	Hashes []string

	// Err is the error of the submission.
	Err error
}

// Error implements the error interface.
func (e *UnknownSubmissionError) Error() string {
	return fmt.Sprintf("aptos: unknown if transaction %s was submitted: %v", strings.Join(e.Hashes, ", "), e.Err)
}

// Unwrap returns the error of the submission.
func (e *UnknownSubmissionError) Unwrap() error {
	return e.Err
}

// retryTracker lets a request that isn't idempotent tell the retryHTTPClient how
// to handle ambiguous outcomes, and learn about them.
type retryTracker struct {
	// noAmbiguousRetry stops retries of requests that may have been executed.
	noAmbiguousRetry bool
	// ambiguous is set if a retried attempt may have been executed.
	ambiguous bool
}

type retryTrackerKey struct{}

func withRetryTracker(ctx context.Context, noAmbiguousRetry bool) (context.Context, *retryTracker) {
	tracker := &retryTracker{noAmbiguousRetry: noAmbiguousRetry}
	return context.WithValue(ctx, retryTrackerKey{}, tracker), tracker
}

func retryTrackerFrom(ctx context.Context) *retryTracker {
	tracker, _ := ctx.Value(retryTrackerKey{}).(*retryTracker)
	return tracker
}

// isAmbiguousStatus tells if a request with this response may have been executed.
func isAmbiguousStatus(statusCode int) bool {
	return statusCode == http.StatusRequestTimeout || statusCode >= http.StatusInternalServerError
}

func isAmbiguousOutcome(resp *http.Response, err error) bool {
	return err != nil || resp == nil || isAmbiguousStatus(resp.StatusCode)
}

// isAmbiguousError is isAmbiguousOutcome for the errors of the node client. Any
// error that isn't an APIError means that there was no complete response.
func isAmbiguousError(err error) bool {
	var apiErr *APIError
	return !errors.As(err, &apiErr) || isAmbiguousStatus(apiErr.StatusCode)
}

// isRetryablePollError tells if looking up a transaction can succeed later.
func isRetryablePollError(err error) bool {
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		return true
	}
	return apiErr.StatusCode == http.StatusNotFound || apiErr.StatusCode == http.StatusTooManyRequests ||
		isAmbiguousStatus(apiErr.StatusCode)
}

// lookupSubmitted tells for each hash if the node has the transaction, pending
// or committed.
func (c *nodeClient) lookupSubmitted(ctx context.Context, hashes []string) []bool {
	ctx, cancel := context.WithTimeout(ctx, submitLookupTimeout)
	defer cancel()

	found := make([]bool, len(hashes))
	slots := make(chan struct{}, submitLookupConcurrency)
	var wg sync.WaitGroup
	for i, hash := range hashes {
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			for attempt := range submitLookupAttempts {
				if attempt > 0 {
					select {
					case <-ctx.Done():
					case <-time.After(submitLookupInterval):
					}
				}
				if ctx.Err() != nil {
					return
				}
				if _, err := c.Transaction(ctx, hash); err == nil {
					found[i] = true
					return
				}
			}
		})
	}
	wg.Wait()
	return found
}

// lookupUnsubmitted gives the hashes of the transactions the node doesn't have.
func (c *nodeClient) lookupUnsubmitted(ctx context.Context, signed []*SignedTransaction) ([]string, error) {
	hashes := make([]string, len(signed))
	for i, txn := range signed {
		hash, err := txn.Hash()
		if err != nil {
			return nil, err
		}
		hashes[i] = hash
	}
	var unknown []string
	for i, found := range c.lookupSubmitted(ctx, hashes) {
		if !found {
			unknown = append(unknown, hashes[i])
		}
	}
	return unknown, nil
}

// dropSubmittedFailures removes the failures of transactions that the node has.
func (c *nodeClient) dropSubmittedFailures(ctx context.Context, signed []*SignedTransaction, result *BatchSubmitResult) error {
	hashes := make([]string, len(result.TransactionFailures))
	for i, failure := range result.TransactionFailures {
		if failure.TransactionIndex < 0 || failure.TransactionIndex >= len(signed) {
			return fmt.Errorf("invalid transaction index %d in batch response", failure.TransactionIndex)
		}
		hash, err := signed[failure.TransactionIndex].Hash()
		if err != nil {
			return err
		}
		hashes[i] = hash
	}
	var failures []BatchSubmitFailure
	for i, found := range c.lookupSubmitted(ctx, hashes) {
		if !found {
			failures = append(failures, result.TransactionFailures[i])
		}
	}
	result.TransactionFailures = failures
	return nil
}
