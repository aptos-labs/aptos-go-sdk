package aptos

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeNode answers submissions with the given replies in order, and knows the
// transactions in known.
type fakeNode struct {
	mu       sync.Mutex
	replies  []func(w http.ResponseWriter)
	known    map[string]bool
	submits  atomic.Int32
	lookups  atomic.Int32
	simulate string
}

func (n *fakeNode) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	_, _ = io.Copy(io.Discard, r.Body)
	n.mu.Lock()
	defer n.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	if hash, ok := strings.CutPrefix(r.URL.Path, "/transactions/by_hash/"); ok {
		n.lookups.Add(1)
		if !n.known[hash] {
			reply(http.StatusNotFound, `{"message":"not found","error_code":"transaction_not_found"}`)(w)
			return
		}
		reply(http.StatusOK, `{"type":"pending_transaction","hash":"`+hash+`"}`)(w)
		return
	}
	if r.URL.Path == "/transactions/simulate" {
		_, _ = w.Write([]byte(n.simulate))
		return
	}
	submits := int(n.submits.Add(1))
	n.replies[min(submits, len(n.replies))-1](w)
}

func reply(status int, body string) func(w http.ResponseWriter) {
	return func(w http.ResponseWriter) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body)) //nolint:gosec // test server
	}
}

// dropConnection closes the connection instead of sending a response.
func dropConnection(http.ResponseWriter) { panic(http.ErrAbortHandler) }

const sequenceNumberTooOld = `{"message":"Invalid transaction: Type: Validation Code: SEQUENCE_NUMBER_TOO_OLD","error_code":"vm_error","vm_error_code":3}`

func testSignedTransaction(t *testing.T) (*SignedTransaction, string) {
	t.Helper()
	key, err := GenerateEd25519PrivateKey()
	require.NoError(t, err)
	signed, err := SignTransaction(key, makeRawTxn(AccountOne))
	require.NoError(t, err)
	hash, err := signed.Hash()
	require.NoError(t, err)
	return signed, hash
}

func TestSubmitTransaction_AmbiguousOutcome(t *testing.T) {
	t.Parallel()
	unavailable := reply(http.StatusServiceUnavailable, `{"message":"try later"}`)

	tests := map[string]struct {
		replies     []func(w http.ResponseWriter)
		retries     int
		known       bool
		wantSubmits int
		wantUnknown bool
		wantStatus  int // Of a plain APIError
	}{
		"connection error, accepted":        {replies: []func(http.ResponseWriter){dropConnection}, known: true, wantSubmits: 1},
		"connection error, unknown":         {replies: []func(http.ResponseWriter){dropConnection}, wantSubmits: 1, wantUnknown: true},
		"5xx, accepted":                     {replies: []func(http.ResponseWriter){unavailable}, known: true, wantSubmits: 1},
		"5xx, unknown":                      {replies: []func(http.ResponseWriter){unavailable}, wantSubmits: 1, wantUnknown: true},
		"rejected":                          {replies: []func(http.ResponseWriter){reply(http.StatusBadRequest, sequenceNumberTooOld)}, known: true, wantSubmits: 1, wantStatus: http.StatusBadRequest},
		"retry rejected, accepted before":   {replies: []func(http.ResponseWriter){unavailable, reply(http.StatusBadRequest, sequenceNumberTooOld)}, retries: 2, known: true, wantSubmits: 2},
		"retry rejected, unknown":           {replies: []func(http.ResponseWriter){dropConnection, reply(http.StatusBadRequest, sequenceNumberTooOld)}, retries: 2, wantSubmits: 2, wantUnknown: true},
		"retry after rate limit, rejected":  {replies: []func(http.ResponseWriter){reply(http.StatusTooManyRequests, ""), reply(http.StatusBadRequest, sequenceNumberTooOld)}, retries: 2, known: true, wantSubmits: 2, wantStatus: http.StatusBadRequest},
		"incomplete response, but accepted": {replies: []func(http.ResponseWriter){reply(http.StatusAccepted, `{"hash":`)}, known: true, wantSubmits: 1},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			signed, hash := testSignedTransaction(t)
			node := &fakeNode{replies: tt.replies, known: map[string]bool{hash: tt.known}}
			client := newRetryTestClient(t, node, WithRetry(tt.retries, time.Millisecond))

			result, err := client.SubmitTransaction(context.Background(), signed)

			assert.Equal(t, tt.wantSubmits, int(node.submits.Load()))
			var unknown *UnknownSubmissionError
			var apiErr *APIError
			switch {
			case tt.wantUnknown:
				require.ErrorAs(t, err, &unknown)
				assert.Equal(t, []string{hash}, unknown.Hashes)
				require.ErrorContains(t, err, hash)
			case tt.wantStatus != 0:
				require.ErrorAs(t, err, &apiErr)
				require.NotErrorAs(t, err, &unknown)
				assert.Equal(t, tt.wantStatus, apiErr.StatusCode)
				require.NotNil(t, apiErr.VMErrorCode)
				assert.Equal(t, uint64(3), *apiErr.VMErrorCode)
				assert.Zero(t, node.lookups.Load())
			default:
				require.NoError(t, err)
				assert.Equal(t, hash, result.Hash)
			}
		})
	}
}

func TestBatchSubmitTransaction_AmbiguousOutcome(t *testing.T) {
	t.Parallel()
	failures := `{"transaction_failures":[
		{"error":{"message":"SEQUENCE_NUMBER_TOO_OLD","error_code":"vm_error","vm_error_code":3},"transaction_index":0},
		{"error":{"message":"INVALID_SIGNATURE","error_code":"vm_error","vm_error_code":1},"transaction_index":1}]}`
	first, firstHash := testSignedTransaction(t)
	second, secondHash := testSignedTransaction(t)
	batch := []*SignedTransaction{first, second}

	t.Run("retried batch drops failures of accepted transactions", func(t *testing.T) {
		t.Parallel()
		node := &fakeNode{replies: []func(http.ResponseWriter){dropConnection, reply(http.StatusPartialContent, failures)}, known: map[string]bool{firstHash: true}}
		client := newRetryTestClient(t, node, WithRetry(1, time.Millisecond))
		result, err := client.BatchSubmitTransaction(context.Background(), batch)
		require.NoError(t, err)
		require.Len(t, result.TransactionFailures, 1)
		assert.Equal(t, 1, result.TransactionFailures[0].TransactionIndex)
	})
	t.Run("first response is not changed", func(t *testing.T) {
		t.Parallel()
		node := &fakeNode{replies: []func(http.ResponseWriter){reply(http.StatusPartialContent, failures)}, known: map[string]bool{firstHash: true}}
		result, err := newRetryTestClient(t, node).BatchSubmitTransaction(context.Background(), batch)
		require.NoError(t, err)
		require.Len(t, result.TransactionFailures, 2)
	})
	t.Run("unknown", func(t *testing.T) {
		t.Parallel()
		node := &fakeNode{replies: []func(http.ResponseWriter){dropConnection}, known: map[string]bool{firstHash: true}}
		_, err := newRetryTestClient(t, node).BatchSubmitTransaction(context.Background(), batch)
		var unknown *UnknownSubmissionError
		require.ErrorAs(t, err, &unknown)
		assert.Equal(t, []string{secondHash}, unknown.Hashes)
	})
	t.Run("all accepted", func(t *testing.T) {
		t.Parallel()
		node := &fakeNode{replies: []func(http.ResponseWriter){dropConnection}, known: map[string]bool{firstHash: true, secondHash: true}}
		result, err := newRetryTestClient(t, node).BatchSubmitTransaction(context.Background(), batch)
		require.NoError(t, err)
		assert.Empty(t, result.TransactionFailures)
	})
}

// A mint may have been executed unless the faucet refused it with a 429.
func TestFund_RetriesOnlyRateLimits(t *testing.T) {
	t.Parallel()
	tests := map[string]struct {
		first       func(w http.ResponseWriter)
		wantSubmits int
	}{
		"server error":     {reply(http.StatusServiceUnavailable, ""), 1},
		"connection error": {dropConnection, 1},
		"rate limit":       {reply(http.StatusTooManyRequests, ""), 2},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			node := &fakeNode{replies: []func(http.ResponseWriter){tt.first, reply(http.StatusOK, "[]")}}
			client := newRetryTestClient(t, node, WithRetry(3, time.Millisecond))
			client.config.network.FaucetURL = client.config.network.NodeURL

			err := client.Fund(context.Background(), AccountOne, 1)
			assert.Equal(t, tt.wantSubmits, int(node.submits.Load()))
			assert.Equal(t, tt.wantSubmits == 1, err != nil)
		})
	}
}

func TestWaitForTransaction_Errors(t *testing.T) {
	t.Parallel()
	poll := []PollOption{WithPollInterval(time.Millisecond), WithPollTimeout(5 * time.Second)}

	t.Run("retries until committed", func(t *testing.T) {
		t.Parallel()
		node := &fakeNode{replies: []func(http.ResponseWriter){
			reply(http.StatusNotFound, ""), reply(http.StatusTooManyRequests, ""), reply(http.StatusRequestTimeout, ""),
			reply(http.StatusServiceUnavailable, ""), dropConnection,
			reply(http.StatusOK, `{"type":"pending_transaction"}`), reply(http.StatusOK, `{"type":"user_transaction","success":true}`),
		}}
		txn, err := newRetryTestClient(t, anyPath(node)).WaitForTransaction(context.Background(), "0x1", poll...)
		require.NoError(t, err)
		assert.True(t, txn.Success)
	})
	t.Run("failed execution is an error, with the transaction", func(t *testing.T) {
		t.Parallel()
		node := &fakeNode{replies: []func(http.ResponseWriter){
			reply(http.StatusOK, `{"type":"user_transaction","success":false,"vm_status":"Out of gas","gas_used":"7"}`),
		}}
		txn, err := newRetryTestClient(t, anyPath(node)).WaitForTransaction(context.Background(), "0x1", poll...)
		require.ErrorIs(t, err, ErrTransactionFailed)
		var failure *TransactionError
		require.ErrorAs(t, err, &failure)
		assert.Equal(t, "0x1", failure.Hash)
		require.ErrorContains(t, err, "Out of gas")
		require.NotNil(t, txn)
		assert.Equal(t, uint64(7), txn.GasUsed)
	})
	t.Run("other 4xx is returned right away", func(t *testing.T) {
		t.Parallel()
		node := &fakeNode{replies: []func(http.ResponseWriter){reply(http.StatusBadRequest, "")}}
		_, err := newRetryTestClient(t, anyPath(node)).WaitForTransaction(context.Background(), "0x1", poll...)
		require.ErrorIs(t, err, ErrInvalidArgument)
		assert.Equal(t, 1, int(node.submits.Load()))
	})
}

// anyPath makes the node use its replies for every path
func anyPath(node *fakeNode) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.URL.Path = "/"
		node.ServeHTTP(w, r)
	})
}

func TestWaitForTransaction_Deadline(t *testing.T) {
	t.Parallel()
	const timeout = 200 * time.Millisecond

	t.Run("bounds requests", func(t *testing.T) {
		t.Parallel()
		release := make(chan struct{})
		client := newRetryTestClient(t, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))
		t.Cleanup(func() { close(release) })
		start := time.Now()
		_, err := client.WaitForTransaction(context.Background(), "0xabc", WithPollTimeout(timeout))
		require.ErrorIs(t, err, ErrTimeout)
		require.ErrorContains(t, err, "0xabc")
		assert.Less(t, time.Since(start), timeout+finalPollTimeout+2*time.Second)
	})
	t.Run("bounds sleeps, polls at the deadline, and has the last error", func(t *testing.T) {
		t.Parallel()
		node := &fakeNode{replies: []func(http.ResponseWriter){reply(http.StatusServiceUnavailable, `{"message":"overloaded"}`)}}
		start := time.Now()
		_, err := newRetryTestClient(t, anyPath(node)).WaitForTransaction(context.Background(), "0xabc", WithPollTimeout(timeout), WithPollInterval(time.Hour))
		require.ErrorIs(t, err, ErrTimeout)
		require.ErrorContains(t, err, "0xabc")
		require.ErrorContains(t, err, "overloaded")
		assert.Equal(t, 2, int(node.submits.Load()))
		assert.GreaterOrEqual(t, time.Since(start), timeout)
		assert.Less(t, time.Since(start), timeout+2*time.Second)
	})
	t.Run("respects the context", func(t *testing.T) {
		t.Parallel()
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		_, err := newRetryTestClient(t, anyPath(&fakeNode{replies: []func(http.ResponseWriter){reply(http.StatusNotFound, "")}})).WaitForTransaction(ctx, "0xabc")
		require.ErrorIs(t, err, context.DeadlineExceeded)
		require.NotErrorIs(t, err, ErrTimeout)
	})
}

type addressSigner struct {
	Signer
	address AccountAddress
}

func (s addressSigner) Address() AccountAddress { return s.address }

func TestSignAndSubmitTransaction_Options(t *testing.T) {
	t.Parallel()
	key, err := GenerateEd25519PrivateKey()
	require.NoError(t, err)
	account := addressSigner{key, AccountOne}
	payload := makeRawTxn(AccountOne).Payload
	accepted := reply(http.StatusAccepted, `{"hash":"0xsubmitted"}`)

	tests := map[string]struct {
		opts        []TransactionOption
		simulate    string
		wantErr     string
		wantSubmits int
	}{
		"simulation succeeds":  {opts: []TransactionOption{WithSimulation()}, simulate: `[{"success":true,"vm_status":"Executed successfully"}]`, wantSubmits: 1},
		"simulation fails":     {opts: []TransactionOption{WithSimulation()}, simulate: `[{"success":false,"vm_status":"Move abort in 0x1::coin"}]`, wantErr: "Move abort in 0x1::coin"},
		"simulation errors":    {opts: []TransactionOption{WithSimulation()}, simulate: `[]`, wantErr: "failed to simulate"},
		"fee payer":            {opts: []TransactionOption{WithFeePayer(AccountTwo)}, wantErr: "sponsored.SignAndSubmitSponsoredTransaction"},
		"secondary signers":    {opts: []TransactionOption{WithSecondarySigners(AccountTwo)}, wantErr: "SignMultiAgentTransaction"},
		"no secondary signers": {opts: []TransactionOption{WithSecondarySigners()}, wantSubmits: 1},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			node := &fakeNode{replies: []func(http.ResponseWriter){accepted}, simulate: tt.simulate}
			client := newRetryTestClient(t, node)
			_, err := client.SignAndSubmitTransaction(context.Background(), account, payload, append(tt.opts, WithSequenceNumber(1))...)
			if tt.wantErr == "" {
				require.NoError(t, err)
			} else {
				require.ErrorContains(t, err, tt.wantErr)
			}
			assert.Equal(t, tt.wantSubmits, int(node.submits.Load()))
		})
	}

	_, err = newRetryTestClient(t, &fakeNode{}).BuildTransaction(context.Background(), AccountOne, payload, WithSequenceNumber(1), WithSimulation())
	require.ErrorContains(t, err, "SimulateTransaction")
}

func TestTransactionsIter_EndsAtLatest(t *testing.T) {
	t.Parallel()
	const latest = 149
	client := newRetryTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var start int
		_, _ = fmt.Sscan(r.URL.Query().Get("start"), &start)
		if start > latest {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = fmt.Fprintf(w, `{"message":"Given start value (%d) is higher than the current ledger version, it must be < %d","error_code":"invalid_input","vm_error_code":null}`, start, latest)
			return
		}
		var page []map[string]string
		for v := start; v <= latest && len(page) < 100; v++ {
			page = append(page, map[string]string{"type": "state_checkpoint_transaction", "version": strconv.Itoa(v)})
		}
		_ = json.NewEncoder(w).Encode(page)
	}))

	start := uint64(20)
	next := start
	for txn, err := range client.TransactionsIter(context.Background(), &start) {
		require.NoError(t, err)
		assert.Equal(t, next, txn.Version)
		next++
	}
	assert.Equal(t, uint64(latest+1), next)

	other := newRetryTestClient(t, reply400("something else"))
	count := 0
	for _, err := range other.TransactionsIter(context.Background(), &start) {
		require.Error(t, err)
		count++
	}
	assert.Equal(t, 1, count)
}

func reply400(message string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		reply(http.StatusBadRequest, `{"message":"`+message+`"}`)(w)
	})
}

func TestBatchSubmitFailure_VMErrorCode(t *testing.T) {
	t.Parallel()
	var result BatchSubmitResult
	require.NoError(t, json.Unmarshal([]byte(`{"transaction_failures":[
		{"error":{"message":"a","error_code":"vm_error","vm_error_code":3},"transaction_index":0},
		{"error":{"message":"b","error_code":"invalid_input","vm_error_code":null},"transaction_index":1}]}`), &result))

	failure := result.TransactionFailures[0].Error
	require.NotNil(t, failure.VMErrorCode)
	assert.Equal(t, uint64(3), *failure.VMErrorCode)
	assert.Equal(t, "3", failure.VMStatus)
	assert.Nil(t, result.TransactionFailures[1].Error.VMErrorCode)
	assert.Empty(t, result.TransactionFailures[1].Error.VMStatus)
}

func TestChainID_ConcurrentUse(t *testing.T) {
	t.Parallel()
	client := newRetryTestClient(t, jsonHandler(map[string]any{"chain_id": 7}), func(c *ClientConfig) { c.network.ChainID = 0 })
	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() {
			chainID, err := client.ChainID(context.Background())
			assert.Equal(t, uint8(7), chainID, err)
		})
	}
	wg.Wait()
}
