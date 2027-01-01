package aptos

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/aptos-labs/aptos-go-sdk/api"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newPagedClient mocks a chain with the versions, events, and account sequence numbers from 0 up to count. The node
// returns at most 100 items per request, the latest ones if there is no start.
func newPagedClient(t *testing.T, count uint64) *Client {
	t.Helper()
	txn := func(version uint64) map[string]any {
		number := strconv.FormatUint(version, 10)
		return map[string]any{"type": "user_transaction", "version": number, "sequence_number": number, "hash": "0x" + number}
	}
	client, server := newMockClient(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/blocks/by_height/") {
			// A block of 250 transactions, with the last one being the latest
			transactions := make([]any, 0)
			for version := count - 250; version < count-150; version++ {
				transactions = append(transactions, txn(version))
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"block_height": "7", "block_hash": "0x1", "block_timestamp": "1", "transactions": transactions,
				"first_version": strconv.FormatUint(count-250, 10), "last_version": strconv.FormatUint(count-1, 10),
			})
			return
		}

		limit, err := strconv.ParseUint(r.URL.Query().Get("limit"), 10, 64)
		if !assert.NoError(t, err) || !assert.Positive(t, limit) {
			return
		}
		limit = min(limit, 100)
		start := count - min(count, limit)
		if value := r.URL.Query().Get("start"); value != "" {
			start, err = strconv.ParseUint(value, 10, 64)
			assert.NoError(t, err)
			assert.Less(t, start, count)
		}
		out := make([]any, 0)
		for i := start; i < min(start+limit, count); i++ {
			if strings.Contains(r.URL.Path, "/events/") {
				out = append(out, map[string]any{"type": "0x1::m::E", "sequence_number": strconv.FormatUint(i, 10), "data": map[string]any{}})
			} else {
				out = append(out, txn(i))
			}
		}
		_ = json.NewEncoder(w).Encode(out)
	})
	t.Cleanup(server.Close)
	return client
}

func sequence(from uint64, to uint64) []uint64 {
	out := make([]uint64, 0)
	for i := from; i < to; i++ {
		out = append(out, i)
	}
	return out
}

func TestPagination_Latest(t *testing.T) {
	t.Parallel()
	txnVersions := func(txns []*api.CommittedTransaction, err error) ([]uint64, error) {
		out := make([]uint64, len(txns))
		for i, txn := range txns {
			out[i] = txn.Version()
		}
		return out, err
	}
	eventNumbers := func(events []*api.Event, err error) ([]uint64, error) {
		out := make([]uint64, len(events))
		for i, event := range events {
			out[i] = event.SequenceNumber
		}
		return out, err
	}

	for name, list := range map[string]func(client *Client, start *uint64, limit *uint64) ([]uint64, error){
		"Transactions": func(client *Client, start *uint64, limit *uint64) ([]uint64, error) {
			return txnVersions(client.Transactions(start, limit))
		},
		"AccountTransactions": func(client *Client, start *uint64, limit *uint64) ([]uint64, error) {
			return txnVersions(client.AccountTransactions(AccountOne, start, limit))
		},
		"EventsByHandle": func(client *Client, start *uint64, limit *uint64) ([]uint64, error) {
			return eventNumbers(client.EventsByHandle(AccountOne, "0x1::m::S", "events", start, limit))
		},
		"EventsByCreationNumber": func(client *Client, start *uint64, limit *uint64) ([]uint64, error) {
			return eventNumbers(client.EventsByCreationNumber(AccountOne, "0", start, limit))
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for _, test := range []struct{ count, limit, first uint64 }{
				{count: 1000, limit: 50, first: 950},
				{count: 1000, limit: 100, first: 900},
				{count: 1000, limit: 101, first: 899},
				{count: 1000, limit: 250, first: 750},
				{count: 1000, limit: 350, first: 650},
				// Short histories
				{count: 1, limit: 250, first: 0},
				{count: 30, limit: 250, first: 0},
				{count: 100, limit: 250, first: 0},
				{count: 101, limit: 250, first: 0},
				{count: 102, limit: 101, first: 1},
				{count: 180, limit: 250, first: 0},
				{count: 250, limit: 250, first: 0},
				{count: 251, limit: 250, first: 1},
				{count: 0, limit: 250, first: 0},
			} {
				client := newPagedClient(t, test.count)
				actual, err := list(client, nil, &test.limit)
				require.NoError(t, err)
				assert.Equal(t, sequence(test.first, test.count), actual, "%+v", test)
			}

			// From the start of the history
			client := newPagedClient(t, 1000)
			for _, start := range []uint64{0, 1} {
				limit := uint64(250)
				actual, err := list(client, &start, &limit)
				require.NoError(t, err)
				assert.Equal(t, sequence(start, start+limit), actual)
			}
		})
	}
}

func TestBlock_AllTransactions(t *testing.T) {
	t.Parallel()
	block, err := newPagedClient(t, 1000).BlockByHeight(7, true)
	require.NoError(t, err)
	actual := make([]uint64, len(block.Transactions))
	for i, txn := range block.Transactions {
		actual[i] = txn.Version()
	}
	assert.Equal(t, sequence(750, 1000), actual)
}
