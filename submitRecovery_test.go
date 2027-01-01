package aptos

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aptos-labs/aptos-go-sdk/bcs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func testSignedTransaction(t *testing.T, sequenceNumber uint64) (*SignedTransaction, string) {
	t.Helper()
	sender, err := NewEd25519Account()
	require.NoError(t, err)
	payload, err := CoinTransferPayload(nil, AccountOne, 1)
	require.NoError(t, err)
	rawTxn := &RawTransaction{Sender: sender.Address, SequenceNumber: sequenceNumber, Payload: TransactionPayload{Payload: payload}, ChainId: 4}
	signedTxn, err := rawTxn.SignedTransaction(sender)
	require.NoError(t, err)
	hash, err := signedTxn.Hash()
	require.NoError(t, err)
	return signedTxn, hash
}

func TestSubmitTransaction_AmbiguousOutcome(t *testing.T) {
	t.Parallel()
	lostConnection := func(http.ResponseWriter) { panic(http.ErrAbortHandler) }
	status := func(code int) func(http.ResponseWriter) {
		return func(w http.ResponseWriter) { w.WriteHeader(code) }
	}

	for name, test := range map[string]struct {
		submit    func(w http.ResponseWriter)
		known     string // Type of the transaction, if the node knows it
		ambiguous bool
	}{
		"lost connection, pending":   {lostConnection, "pending_transaction", true},
		"lost connection, committed": {lostConnection, "user_transaction", true},
		"lost connection, unknown":   {lostConnection, "", true},
		"504, committed":             {status(504), "user_transaction", true},
		"503, unknown":               {status(503), "", true},
		"408, pending":               {status(408), "pending_transaction", true},
		"400":                        {status(400), "user_transaction", false},
		"429":                        {status(429), "", false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			signedTxn, hash := testSignedTransaction(t, 7)
			var submits, lookups atomic.Int32
			client, server := newMockClient(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodPost {
					submits.Add(1)
					_, _ = io.Copy(io.Discard, r.Body)
					test.submit(w)
					return
				}
				assert.Equal(t, "/transactions/by_hash/"+hash, r.URL.Path)
				// The transaction may take a moment to show up
				if lookups.Add(1) < 2 || test.known == "" {
					w.WriteHeader(http.StatusNotFound)
					return
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"type": test.known, "hash": hash, "sequence_number": "7"})
			})
			defer server.Close()

			check := func(err error) {
				var unknown *UnknownSubmissionError
				switch {
				case test.ambiguous && test.known != "":
					require.NoError(t, err)
				case test.ambiguous:
					require.ErrorAs(t, err, &unknown)
					assert.Equal(t, []string{hash}, unknown.Hashes)
					require.ErrorContains(t, err, hash)
				default:
					require.Error(t, err)
					require.NotErrorAs(t, err, &unknown)
					assert.Zero(t, lookups.Load())
				}
				assert.Equal(t, int32(1), submits.Swap(0), "submits are never repeated")
			}

			response, err := client.SubmitTransaction(signedTxn)
			check(err)
			if err == nil {
				assert.Equal(t, hash, response.Hash)
				assert.Equal(t, uint64(7), response.SequenceNumber)
			}
			lookups.Store(0)
			batch, err := client.BatchSubmitTransaction([]*SignedTransaction{signedTxn})
			check(err)
			if err == nil {
				assert.Empty(t, batch.TransactionFailures)
			}
		})
	}
}

func TestPollForTransaction_Errors(t *testing.T) {
	t.Parallel()
	const hash = "0xdeadbeef"
	poll := func(t *testing.T, timeout time.Duration, responses ...int) (bool, int32, error) {
		t.Helper()
		var requests atomic.Int32
		client, server := newMockClient(t, func(w http.ResponseWriter, _ *http.Request) {
			code := responses[min(int(requests.Add(1)), len(responses))-1]
			switch code {
			case 0:
				panic(http.ErrAbortHandler)
			case http.StatusOK:
				_ = json.NewEncoder(w).Encode(map[string]any{"type": "user_transaction", "hash": hash, "success": true})
			case http.StatusAccepted:
				_ = json.NewEncoder(w).Encode(map[string]any{"type": "pending_transaction", "hash": hash})
			default:
				w.WriteHeader(code)
				_, _ = fmt.Fprintf(w, `{"message":"failure %d"}`, code)
			}
		})
		defer server.Close()

		txn, err := client.WaitForTransaction(hash, PollPeriod(time.Millisecond), PollTimeout(timeout))
		single := requests.Load()
		requests.Store(0)
		multipleErr := client.PollForTransactions([]string{hash}, PollPeriod(time.Millisecond), PollTimeout(timeout))
		assert.Equal(t, err == nil, multipleErr == nil, "%v", multipleErr)
		return txn != nil, single, err
	}

	found, _, err := poll(t, time.Minute, 404, 408, 429, 500, 502, 503, 0, 202, 200)
	require.NoError(t, err)
	assert.True(t, found)

	for _, code := range []int{400, 401, 403} {
		_, requests, err := poll(t, time.Minute, code)
		var httpErr *HttpError
		require.ErrorAs(t, err, &httpErr)
		assert.Equal(t, code, httpErr.StatusCode)
		assert.Equal(t, int32(1), requests)
	}

	_, _, err = poll(t, 20*time.Millisecond, 503)
	require.ErrorContains(t, err, "timeout")
	require.ErrorContains(t, err, hash)
	require.ErrorContains(t, err, "failure 503")

	_, _, err = poll(t, 20*time.Millisecond, 202)
	require.ErrorContains(t, err, "pending")
}

func TestPollForTransaction_FailedExecution(t *testing.T) {
	t.Parallel()
	const vmStatus = "Move abort in 0x1::coin: EINSUFFICIENT_BALANCE(0x10006)"
	var lateRequests atomic.Int32
	client, server := newMockClient(t, func(w http.ResponseWriter, r *http.Request) {
		hash := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
		if hash == "0xlate" && lateRequests.Add(1) < 3 {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		failed := strings.HasPrefix(hash, "0xbad")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"type": "user_transaction", "hash": hash, "success": !failed, "vm_status": vmStatus,
		})
	})
	defer server.Close()

	txn, err := client.WaitForTransaction("0xbad1")
	var failure *TransactionFailedError
	require.ErrorAs(t, err, &failure)
	assert.Equal(t, "0xbad1", failure.Hash)
	assert.Equal(t, vmStatus, failure.VmStatus)
	require.ErrorContains(t, err, vmStatus)
	require.NotNil(t, txn, "the transaction is returned with the error")
	assert.False(t, txn.Success)

	// Every transaction is waited for, and every failure is reported
	err = client.PollForTransactions([]string{"0xbad1", "0xlate", "0xbad2"}, PollPeriod(time.Millisecond))
	require.ErrorAs(t, err, &failure)
	require.ErrorContains(t, err, "0xbad1")
	require.ErrorContains(t, err, "0xbad2")
	require.NotContains(t, err.Error(), "0xlate")
	assert.Equal(t, int32(3), lateRequests.Load())

	require.NoError(t, client.PollForTransactions([]string{"0xgood"}, PollPeriod(time.Millisecond)))
}

func TestPollForTransaction_Deadline(t *testing.T) {
	t.Parallel()
	release := make(chan struct{})
	var committed atomic.Bool
	client, server := newMockClient(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "wait_by_hash") {
			select {
			case <-release:
			case <-r.Context().Done():
			}
			committed.Store(true)
			return
		}
		if !committed.Load() {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"type": "user_transaction", "hash": "0x1", "success": true})
	})
	defer server.Close()
	defer close(release)

	// The first request hangs for the whole time, the poll at the deadline finds the transaction
	start := time.Now()
	_, err := client.WaitForTransaction("0x1", PollTimeout(200*time.Millisecond))
	require.NoError(t, err)
	assert.Less(t, time.Since(start), 2*time.Second)
}

func TestBuildSignAndSubmitTransactions_BuildFailure(t *testing.T) {
	t.Parallel()
	sender, err := NewEd25519Account()
	require.NoError(t, err)
	payload, err := CoinTransferPayload(nil, AccountOne, 1)
	require.NoError(t, err)

	var mutex sync.Mutex
	estimates := 0
	submitted := make([]uint64, 0)
	client, server := newMockClient(t, func(w http.ResponseWriter, r *http.Request) {
		mutex.Lock()
		defer mutex.Unlock()
		switch {
		case r.URL.Path == "/estimate_gas_price":
			estimates++
			if estimates == 2 {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"gas_estimate": 100})
		case r.Method == http.MethodPost:
			body, _ := io.ReadAll(r.Body)
			var txn SignedTransaction
			assert.NoError(t, bcs.Deserialize(&txn, body))
			submitted = append(submitted, txn.Transaction.SequenceNumber)
			_ = json.NewEncoder(w).Encode(map[string]any{"hash": "0x1"})
		default:
			_ = json.NewEncoder(w).Encode(map[string]any{"sequence_number": "10", "authentication_key": "0x1"})
		}
	})
	defer server.Close()

	payloads := make(chan TransactionBuildPayload)
	responses := make(chan TransactionSubmissionResponse)
	go client.BuildSignAndSubmitTransactions(sender, payloads, responses)
	go func() {
		defer close(payloads)
		for id := uint64(100); id < 105; id++ {
			payloads <- TransactionBuildPayload{Id: id, Inner: TransactionPayload{Payload: payload}}
		}
		payloads <- TransactionBuildPayload{Id: 105, Type: 99}
	}()

	failures := make(map[uint64]bool)
	for response := range responses {
		assert.NotContains(t, failures, response.Id)
		failures[response.Id] = response.Err != nil
	}
	assert.Equal(t, map[uint64]bool{100: false, 101: true, 102: false, 103: false, 104: false, 105: true}, failures)
	assert.ElementsMatch(t, []uint64{10, 11, 12, 13}, submitted, "no gaps")
}

func TestBuildTransactions_AccountFailure(t *testing.T) {
	t.Parallel()
	client, server := newMockClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	})
	defer server.Close()

	payloads := make(chan TransactionBuildPayload)
	responses := make(chan TransactionBuildResponse, 3)
	go client.BuildTransactions(AccountOne, payloads, responses, make(chan uint64))
	for id := uint64(1); id <= 3; id++ {
		select {
		case payloads <- TransactionBuildPayload{Id: id}:
		case <-time.After(10 * time.Second):
			require.Fail(t, "the producer is blocked")
		}
	}
	close(payloads)

	ids := make([]uint64, 0)
	for response := range responses {
		var httpErr *HttpError
		require.ErrorAs(t, response.Err, &httpErr)
		ids = append(ids, response.Id)
	}
	assert.Equal(t, []uint64{1, 2, 3}, ids)
}

func TestBuildTransactions_DoesNotChangeOptions(t *testing.T) {
	t.Parallel()
	client, server := newMockClient(t, func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"sequence_number": "10", "authentication_key": "0x1"})
	})
	defer server.Close()

	options := []any{MaxGasAmount(5), GasUnitPrice(100), "untouched"}
	payloads := make(chan TransactionBuildPayload)
	close(payloads)
	responses := make(chan TransactionBuildResponse)
	client.BuildTransactions(AccountOne, payloads, responses, make(chan uint64), options[:2]...)
	assert.Equal(t, "untouched", options[2])
}

// Run with -race
func TestConcurrentUse_NoDataRace(t *testing.T) {
	t.Parallel()
	client, server := newMockClient(t, func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"sequence_number": "1", "authentication_key": "0x1", "gas_estimate": 100})
	})
	defer server.Close()
	// The chain id is not known in advance
	nodeClient, err := NewNodeClient(client.nodeClient.baseUrl.String()+"/", 0)
	require.NoError(t, err)
	signedTxn, _ := testSignedTransaction(t, 1)

	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			rawTxn, err := nodeClient.BuildTransaction(AccountOne, signedTxn.Transaction.Payload)
			if assert.NoError(t, err) {
				assert.Equal(t, uint8(4), rawTxn.ChainId)
			}
			chainId, err := nodeClient.GetChainId()
			require.NoError(t, err)
			assert.Equal(t, uint8(4), chainId)
			_, err = signedTxn.Hash()
			assert.NoError(t, err)
		})
	}
	wg.Wait()
}
