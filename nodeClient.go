package aptos

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/aptos-labs/aptos-go-sdk/api"
	"github.com/aptos-labs/aptos-go-sdk/bcs"
	"github.com/aptos-labs/aptos-go-sdk/crypto"
	"github.com/aptos-labs/aptos-go-sdk/internal/util"
)

const (
	DefaultMaxGasAmount      = uint64(2_000_000) // Default max gas amount in gas units (2 APT at default gas unit price)
	DefaultGasUnitPrice      = uint64(100)       // Default to min gas price
	DefaultExpirationSeconds = uint64(300)       // Default to 5 minutes
)

// For Content-Type header when POST-ing a Transaction

// ContentTypeAptosSignedTxnBcs header for sending BCS transaction payloads
const ContentTypeAptosSignedTxnBcs = "application/x.aptos.signed_transaction+bcs"

// ContentTypeAptosViewFunctionBcs header for sending BCS view function payloads
const ContentTypeAptosViewFunctionBcs = "application/x.aptos.view_function+bcs"

// NodeClient is a client for interacting with an Aptos node API
type NodeClient struct {
	client     *http.Client      // HTTP client to use for requests
	baseUrl    *url.URL          // Base URL of the node e.g. https://fullnode.testnet.aptoslabs.com/v1
	chainId    atomic.Uint32     // Chain ID of the network e.g. 2 for Testnet, 0 if not fetched yet
	headers    map[string]string // Headers to be added to every transaction
	headersMux sync.RWMutex      // Mutex to protect concurrent access to headers
}

// NewNodeClient creates a new client for interacting with an Aptos node API
func NewNodeClient(rpcUrl string, chainId uint8) (*NodeClient, error) {
	// Set cookie jar so cookie stickiness applies to connections
	// TODO Add appropriate suffix list
	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, err
	}
	defaultClient := &http.Client{
		Jar:     jar,
		Timeout: 60 * time.Second,
	}

	return NewNodeClientWithHttpClient(rpcUrl, chainId, defaultClient)
}

// NewNodeClientWithHttpClient creates a new client for interacting with an Aptos node API with a custom http.Client
func NewNodeClientWithHttpClient(rpcUrl string, chainId uint8, client *http.Client) (*NodeClient, error) {
	baseUrl, err := url.Parse(rpcUrl)
	if err != nil {
		return nil, fmt.Errorf("failed to parse RPC url '%s': %w", rpcUrl, err)
	}
	rc := &NodeClient{
		client:  client,
		baseUrl: baseUrl,
		headers: make(map[string]string),
	}
	rc.chainId.Store(uint32(chainId))
	return rc, nil
}

// SetTimeout adjusts the HTTP client timeout
//
//	client.SetTimeout(5 * time.Millisecond)
func (rc *NodeClient) SetTimeout(timeout time.Duration) {
	rc.client.Timeout = timeout
}

// SetHeader sets the header for all future requests
//
//	client.SetHeader("Authorization", "Bearer abcde")
func (rc *NodeClient) SetHeader(key string, value string) {
	rc.headersMux.Lock()
	defer rc.headersMux.Unlock()
	rc.headers[key] = value
}

// RemoveHeader removes the header from being automatically set all future requests.
//
//	client.RemoveHeader("Authorization")
func (rc *NodeClient) RemoveHeader(key string) {
	rc.headersMux.Lock()
	defer rc.headersMux.Unlock()
	delete(rc.headers, key)
}

// Info gets general information about the blockchain
func (rc *NodeClient) Info() (NodeInfo, error) {
	info, err := Get[NodeInfo](rc, rc.baseUrl.String())
	if err != nil {
		return info, fmt.Errorf("get node info api err: %w", err)
	}

	// Cache the ChainId for later calls, because performance
	rc.chainId.Store(uint32(info.ChainId))
	return info, err
}

// Account gets information about an account for a given address
//
// Optionally, a ledgerVersion can be given to get the account state at a specific ledger version
func (rc *NodeClient) Account(address AccountAddress, ledgerVersion ...uint64) (AccountInfo, error) {
	au := rc.baseUrl.JoinPath("accounts", address.String())
	if len(ledgerVersion) > 0 {
		params := url.Values{}
		params.Set("ledger_version", strconv.FormatUint(ledgerVersion[0], 10))
		au.RawQuery = params.Encode()
	}
	info, err := Get[AccountInfo](rc, au.String())
	if err != nil {
		return info, fmt.Errorf("get account info api err: %w", err)
	}
	return info, nil
}

// AccountResource fetches a resource for an account into a JSON-like map[string]any.
// Optionally, a ledgerVersion can be given to get the account state at a specific ledger version
//
// For fetching raw Move structs as BCS, See #AccountResourceBCS
func (rc *NodeClient) AccountResource(address AccountAddress, resourceType string, ledgerVersion ...uint64) (map[string]any, error) {
	au := rc.baseUrl.JoinPath("accounts", address.String(), "resource", resourceType)
	// TODO: offer a list of known-good resourceType string constants
	if len(ledgerVersion) > 0 {
		params := url.Values{}
		params.Set("ledger_version", strconv.FormatUint(ledgerVersion[0], 10))
		au.RawQuery = params.Encode()
	}
	data, err := Get[map[string]any](rc, au.String())
	if err != nil {
		return nil, fmt.Errorf("get resource api err: %w", err)
	}
	return data, nil
}

// AccountResources fetches resources for an account into a JSON-like map[string]any in AccountResourceInfo.Data
// Optionally, a ledgerVersion can be given to get the account state at a specific ledger version
// For fetching raw Move structs as BCS, See #AccountResourcesBCS
func (rc *NodeClient) AccountResources(address AccountAddress, ledgerVersion ...uint64) ([]AccountResourceInfo, error) {
	au := rc.baseUrl.JoinPath("accounts", address.String(), "resources")
	if len(ledgerVersion) > 0 {
		params := url.Values{}
		params.Set("ledger_version", strconv.FormatUint(ledgerVersion[0], 10))
		au.RawQuery = params.Encode()
	}
	resources, err := Get[[]AccountResourceInfo](rc, au.String())
	if err != nil {
		return nil, fmt.Errorf("get resources api err: %w", err)
	}
	return resources, err
}

// AccountResourcesBCS fetches account resources as raw Move struct BCS blobs in AccountResourceRecord.Data []byte
// Optionally, a ledgerVersion can be given to get the account state at a specific ledger version
func (rc *NodeClient) AccountResourcesBCS(address AccountAddress, ledgerVersion ...uint64) ([]AccountResourceRecord, error) {
	au := rc.baseUrl.JoinPath("accounts", address.String(), "resources")
	if len(ledgerVersion) > 0 {
		params := url.Values{}
		params.Set("ledger_version", strconv.FormatUint(ledgerVersion[0], 10))
		au.RawQuery = params.Encode()
	}
	blob, err := rc.GetBCS(au.String())
	if err != nil {
		return nil, err
	}

	deserializer := bcs.NewDeserializer(blob)
	// See resource_test.go TestMoveResourceBCS
	resources := bcs.DeserializeSequence[AccountResourceRecord](deserializer)
	err = deserializer.Error()
	if err != nil {
		return nil, err
	}
	return resources, nil
}

// AccountModule fetches a single account module's bytecode and ABI from on-chain state.
func (rc *NodeClient) AccountModule(address AccountAddress, moduleName string, ledgerVersion ...uint64) (*api.MoveBytecode, error) {
	au := rc.baseUrl.JoinPath("accounts", address.String(), "module", moduleName)
	if len(ledgerVersion) > 0 {
		params := url.Values{}
		params.Set("ledger_version", strconv.FormatUint(ledgerVersion[0], 10))
		au.RawQuery = params.Encode()
	}
	data, err := Get[*api.MoveBytecode](rc, au.String())
	if err != nil {
		return nil, fmt.Errorf("get module api err: %w", err)
	}
	return data, nil
}

// EntryFunctionWithArgs generates an EntryFunction from on-chain Module ABI, and converts simple inputs to BCS encoded ones.
func (rc *NodeClient) EntryFunctionWithArgs(moduleAddress AccountAddress, moduleName string, functionName string, typeArgs []any, args []any, options ...any) (*EntryFunction, error) {
	// TODO: This should be cached / we should be able to take in an ABI
	module, err := rc.AccountModule(moduleAddress, moduleName)
	if err != nil {
		return nil, err
	}

	return EntryFunctionFromAbi(module.Abi, moduleAddress, moduleName, functionName, typeArgs, args, options...)
}

// BlockByVersion gets a block by a transaction's version number
//
// Note that this is not the same as a block's height.
//
// The function will fetch all transactions in the block if withTransactions is true.
func (rc *NodeClient) BlockByVersion(ledgerVersion uint64, withTransactions bool) (*api.Block, error) {
	restUrl := rc.baseUrl.JoinPath("blocks/by_version", strconv.FormatUint(ledgerVersion, 10))
	return rc.getBlockCommon(restUrl, withTransactions)
}

// BlockByHeight gets a block by block height
//
// The function will fetch all transactions in the block if withTransactions is true.
func (rc *NodeClient) BlockByHeight(blockHeight uint64, withTransactions bool) (*api.Block, error) {
	restUrl := rc.baseUrl.JoinPath("blocks/by_height", strconv.FormatUint(blockHeight, 10))
	return rc.getBlockCommon(restUrl, withTransactions)
}

// TransactionByHash gets info on a transaction
// The transaction may be pending or recently committed.  If the transaction is a [api.PendingTransaction], then it is
// still in the mempool.  If the transaction is any other type, it has been committed.
//
//	data, err := c.TransactionByHash("0xabcd")
//	if err != nil {
//		if httpErr, ok := err.(aptos.HttpError) {
//			if httpErr.StatusCode == 404 {
//				// if we're sure this has been submitted, assume it is still pending elsewhere in the mempool
//			}
//		}
//	} else {
//		if data["type"] == "pending_transaction" {
//			// known to local mempool, but not committed yet
//		}
//	}
func (rc *NodeClient) TransactionByHash(txnHash string) (*api.Transaction, error) {
	restUrl := rc.baseUrl.JoinPath("transactions/by_hash", txnHash)
	data, err := Get[*api.Transaction](rc, restUrl.String())
	if err != nil {
		return data, fmt.Errorf("get transaction api err: %w", err)
	}
	return data, nil
}

// WaitTransactionByHash waits for a transaction to be confirmed by its hash.
// This function allows you to monitor the status of a transaction until it is finalized.
func (rc *NodeClient) WaitTransactionByHash(txnHash string) (*api.Transaction, error) {
	restUrl := rc.baseUrl.JoinPath("transactions/wait_by_hash", txnHash)
	data, err := Get[*api.Transaction](rc, restUrl.String())
	if err != nil {
		return data, fmt.Errorf("get transaction api err: %w", err)
	}
	return data, nil
}

// TransactionByVersion gets info on a transaction by version number
// The transaction will have been committed.  The response will not be of the type [api.PendingTransaction].
func (rc *NodeClient) TransactionByVersion(version uint64) (*api.CommittedTransaction, error) {
	restUrl := rc.baseUrl.JoinPath("transactions/by_version", strconv.FormatUint(version, 10))
	data, err := Get[*api.CommittedTransaction](rc, restUrl.String())
	if err != nil {
		return data, fmt.Errorf("get transaction api err: %w", err)
	}
	return data, nil
}

// getBlockCommon is a helper function for fetching a block by version or height
//
// It will fetch all the transactions associated with the block if withTransactions is true.
func (rc *NodeClient) getBlockCommon(restUrl *url.URL, withTransactions bool) (*api.Block, error) {
	params := url.Values{}
	params.Set("with_transactions", strconv.FormatBool(withTransactions))
	restUrl.RawQuery = params.Encode()

	// Fetch block
	block, err := Get[*api.Block](rc, restUrl.String())
	if err != nil {
		return block, fmt.Errorf("get block api err: %w", err)
	}

	// Return early if we don't need transactions
	if !withTransactions {
		return block, nil
	}

	// Now, let's fill in any missing transactions in the block
	if block.Transactions == nil {
		block.Transactions = make([]*api.CommittedTransaction, 0)
	}

	// Now, let's fill in any missing transactions in the block
	numTransactions := block.LastVersion - block.FirstVersion + 1
	retrievedTransactions := uint64(len(block.Transactions))

	// TODO: I maybe should pull these concurrently, but not for now
	for retrievedTransactions < numTransactions {
		cursor := block.FirstVersion + retrievedTransactions
		numToPull := numTransactions - retrievedTransactions
		transactions, innerError := rc.Transactions(&cursor, &numToPull)
		if innerError != nil {
			// We will still return the block, since we did so much work for it
			return block, innerError
		}
		if len(transactions) == 0 {
			return block, fmt.Errorf("block %d is missing transactions from version %d", block.BlockHeight, cursor)
		}

		// Add transactions to the list
		block.Transactions = append(block.Transactions, transactions...)
		retrievedTransactions = uint64(len(block.Transactions))
	}
	return block, nil
}

func getTransactionPollOptions(defaultPeriod, defaultTimeout time.Duration, options ...any) (time.Duration, time.Duration, error) {
	period := defaultPeriod
	timeout := defaultTimeout
	for i, arg := range options {
		switch value := arg.(type) {
		case PollPeriod:
			period = time.Duration(value)
		case PollTimeout:
			timeout = time.Duration(value)
		default:
			return period, timeout, fmt.Errorf("PollForTransactions arg %d bad type %T", i+1, arg)
		}
	}
	return period, timeout, nil
}

// maxPollBackoff limits the time between polls while the node is returning errors
const maxPollBackoff = 2 * time.Second

// finalPollTimeout limits the last poll, which starts when the time to wait is over
const finalPollTimeout = time.Second

// isRetryablePollError tells if an error while polling a transaction can go away by itself. Notably, the node returns a
// 404 until it has seen the transaction.
func isRetryablePollError(err error) bool {
	var httpErr *HttpError
	if !errors.As(err, &httpErr) {
		// No usable response e.g. a connection error
		return true
	}
	switch httpErr.StatusCode {
	case http.StatusNotFound, http.StatusRequestTimeout, http.StatusTooManyRequests:
		return true
	default:
		return httpErr.StatusCode >= http.StatusInternalServerError
	}
}

// transactionPoller keeps the state of polling for transactions until a deadline
type transactionPoller struct {
	rc       *NodeClient
	deadline time.Time
	period   time.Duration
	backoff  time.Duration // Time to wait before the next poll
	final    bool          // The time is over, this is the last poll
	lastErr  error         // The last error returned by the node
}

func (rc *NodeClient) newTransactionPoller(options ...any) (*transactionPoller, error) {
	period, timeout, err := getTransactionPollOptions(100*time.Millisecond, 10*time.Second, options...)
	if err != nil {
		return nil, err
	}
	return &transactionPoller{rc: rc, deadline: time.Now().Add(timeout), period: period, backoff: period}, nil
}

// poll fetches a transaction. It returns nil if it is not committed yet, and an error if polling can't succeed.
func (p *transactionPoller) poll(endpoint string, hash string) (*api.Transaction, error) {
	deadline := p.deadline
	if p.final {
		deadline = time.Now().Add(finalPollTimeout)
	}
	ctx, cancel := context.WithDeadline(context.Background(), deadline)
	defer cancel()

	txn, err := getWithContext[*api.Transaction](ctx, p.rc, p.rc.baseUrl.JoinPath(endpoint, hash).String())
	if err != nil {
		if !isRetryablePollError(err) {
			return nil, fmt.Errorf("get transaction api err: %w", err)
		}
		// Our own deadline says nothing about why the transaction isn't there, keep the earlier error if there is one
		if ctx.Err() == nil || p.lastErr == nil {
			p.lastErr = err
		}
		var httpErr *HttpError
		if !errors.As(err, &httpErr) || httpErr.StatusCode != http.StatusNotFound {
			p.backoff = max(p.period, min(2*p.backoff, maxPollBackoff))
		}
		return nil, nil //nolint:nilnil // documented
	}
	p.backoff = p.period
	p.lastErr = nil
	if txn == nil || txn.Type == api.TransactionVariantPending {
		return nil, nil //nolint:nilnil // documented
	}
	return txn, nil
}

// sleep waits until the next poll, and returns false if there is none
func (p *transactionPoller) sleep() bool {
	if p.final {
		return false
	}
	remaining := time.Until(p.deadline)
	p.final = remaining <= p.backoff
	time.Sleep(min(p.backoff, remaining))
	return true
}

func (p *transactionPoller) timeoutError(name string, hashes ...string) error {
	if p.lastErr != nil {
		return fmt.Errorf("%s timeout, transaction %s is not known to be committed: %w", name, strings.Join(hashes, ", "), p.lastErr)
	}
	return fmt.Errorf("%s timeout, transaction %s is still pending", name, strings.Join(hashes, ", "))
}

// PollForTransaction waits up to 10 seconds for a transaction to be done, polling at 10Hz
// Accepts options PollPeriod and PollTimeout which should wrap time.Duration values.
// Not just a degenerate case of PollForTransactions, it may return additional information for the single transaction polled.
//
// Errors that can go away by themselves, such as 429s, 5xxs, and connection errors, are retried until the timeout. Any
// other error is returned right away.
//
// If the transaction was committed but failed, it returns both the transaction and a [TransactionFailedError].
//
// Note that after a timeout, the transaction may still be committed until it expires.
func (rc *NodeClient) PollForTransaction(hash string, options ...any) (*api.UserTransaction, error) {
	poller, err := rc.newTransactionPoller(options...)
	if err != nil {
		return nil, err
	}

	// Start with a request that the node holds for a while, if the transaction is pending
	endpoint := "transactions/wait_by_hash"
	for {
		txn, err := poller.poll(endpoint, hash)
		if err != nil {
			return nil, err
		}
		if txn != nil {
			slog.Debug("txn done", "hash", hash)
			userTxn, err := txn.UserTransaction()
			if err != nil {
				return nil, err
			}
			return userTxn, transactionFailure(hash, txn)
		}
		endpoint = "transactions/by_hash"
		if !poller.sleep() {
			return nil, poller.timeoutError("PollForTransaction", hash)
		}
	}
}

// PollForTransactions waits up to 10 seconds for transactions to be done, polling at 10Hz
// Accepts options PollPeriod and PollTimeout which should wrap time.Duration values.
//
// Errors are handled as in [NodeClient.PollForTransaction]. If transactions were committed but failed, it still waits for
// the others, and then returns a [TransactionFailedError] for each of them, joined with [errors.Join].
func (rc *NodeClient) PollForTransactions(txnHashes []string, options ...any) error {
	poller, err := rc.newTransactionPoller(options...)
	if err != nil {
		return err
	}

	var failures []error
	pending := slices.Clone(txnHashes)
	for len(pending) > 0 {
		if !poller.sleep() {
			return errors.Join(append(failures, poller.timeoutError("PollForTransactions", pending...))...)
		}
		remaining := pending[:0]
		for _, hash := range pending {
			txn, err := poller.poll("transactions/by_hash", hash)
			if err != nil {
				return errors.Join(append(failures, err)...)
			}
			if txn == nil {
				remaining = append(remaining, hash)
				continue
			}
			slog.Debug("txn done", "hash", hash)
			if failure := transactionFailure(hash, txn); failure != nil {
				failures = append(failures, failure)
			}
		}
		pending = remaining
	}
	return errors.Join(failures...)
}

// WaitForTransaction does a long-GET for one transaction and wait for it to complete.
// Initially poll at 10 Hz for up to 1 second if node replies with 404 (wait for txn to propagate).
//
// If the transaction was committed but failed, it returns both the transaction and a [TransactionFailedError].
//
// Optional arguments:
//   - PollPeriod: time.Duration, how often to poll for the transaction. Default 100ms.
//   - PollTimeout: time.Duration, how long to wait for the transaction. Default 10s.
func (rc *NodeClient) WaitForTransaction(txnHash string, options ...any) (*api.UserTransaction, error) {
	return rc.PollForTransaction(txnHash, options...)
}

// Transactions Get recent transactions.
//
// Arguments:
//   - start is a version number. Nil for most recent transactions.
//   - limit is a number of transactions to return. 'about a hundred' by default.
func (rc *NodeClient) Transactions(start *uint64, limit *uint64) ([]*api.CommittedTransaction, error) {
	return rc.handleTransactions(start, limit, func(txns *[]*api.CommittedTransaction) (uint64, bool) {
		if len(*txns) == 0 {
			return 0, false
		}
		first := (*txns)[0].Version()
		for _, txn := range *txns {
			first = min(first, txn.Version())
		}
		return first, true
	}, func(start *uint64, limit *uint64) ([]*api.CommittedTransaction, error) {
		return rc.transactionsInner(start, limit)
	})
}

// AccountTransactions Get recent transactions for an account
//
// Arguments:
//   - start is an account sequence number (REST query parameter `start`). Nil for most recent transactions.
//   - limit is a number of transactions to return. 'about a hundred' by default.
func (rc *NodeClient) AccountTransactions(account AccountAddress, start *uint64, limit *uint64) ([]*api.CommittedTransaction, error) {
	return rc.handleTransactions(start, limit, func(txns *[]*api.CommittedTransaction) (uint64, bool) {
		if len(*txns) == 0 {
			return 0, false
		}
		first := uint64(math.MaxUint64)
		for _, txn := range *txns {
			// It will always be a UserTransaction, no other type will come from the API
			if userTxn, err := txn.UserTransaction(); err == nil {
				first = min(first, userTxn.SequenceNumber)
			}
		}
		return first, first != math.MaxUint64
	}, func(start *uint64, limit *uint64) ([]*api.CommittedTransaction, error) {
		return rc.accountTransactionsInner(account, start, limit)
	})
}

// EventsByHandle retrieves events by event handle and field name for a given account.
//
// Arguments:
//   - account - The account address to get events for
//   - eventHandle - The event handle struct tag
//   - fieldName - The field in the event handle struct
//   - start - The starting sequence number. nil for most recent events
//   - limit - The number of events to return, 100 by default
func (rc *NodeClient) EventsByHandle(
	account AccountAddress,
	eventHandle string,
	fieldName string,
	start *uint64,
	limit *uint64,
) ([]*api.Event, error) {
	basePath := fmt.Sprintf("accounts/%s/events/%s/%s",
		account.String(),
		eventHandle,
		fieldName)

	baseUrl := rc.baseUrl.JoinPath(basePath)

	return rc.eventsPaged(baseUrl, start, limit)
}

// EventsByCreationNumber retrieves events by creation number for a given account.
//
// Arguments:
//   - account - The account address to get events for
//   - creationNumber - The creation number of the event
//   - start - The starting sequence number. nil for most recent events
//   - limit - The number of events to return, 100 by default
func (rc *NodeClient) EventsByCreationNumber(
	account AccountAddress,
	creationNumber string,
	start *uint64,
	limit *uint64,
) ([]*api.Event, error) {
	basePath := fmt.Sprintf("accounts/%s/events/%s",
		account.String(),
		creationNumber)

	baseUrl := rc.baseUrl.JoinPath(basePath)

	return rc.eventsPaged(baseUrl, start, limit)
}

// eventsPage fetches a single page of events
func (rc *NodeClient) eventsPage(baseUrl *url.URL, start *uint64, limit uint64) ([]*api.Event, error) {
	params := url.Values{}
	if start != nil {
		params.Set("start", strconv.FormatUint(*start, 10))
	}
	params.Set("limit", strconv.FormatUint(limit, 10))

	requestUrl := *baseUrl
	requestUrl.RawQuery = params.Encode()

	events, err := Get[[]*api.Event](rc, requestUrl.String())
	if err != nil {
		return nil, fmt.Errorf("get events api err: %w", err)
	}
	return events, nil
}

// eventsPaged fetches events, in concurrent pages if the limit is greater than the page size
func (rc *NodeClient) eventsPaged(baseUrl *url.URL, start *uint64, limit *uint64) ([]*api.Event, error) {
	const eventsPageSize = 100
	effectiveLimit := uint64(eventsPageSize)
	if limit != nil {
		effectiveLimit = *limit
	}

	if effectiveLimit <= eventsPageSize {
		return rc.eventsPage(baseUrl, start, effectiveLimit)
	}

	events := make([]*api.Event, 0)
	var firstEvent uint64
	if start != nil {
		firstEvent = *start
	} else {
		// The position of the most recent events isn't known, so the last page has to be pulled first
		latest, err := rc.eventsPage(baseUrl, nil, eventsPageSize)
		if err != nil || len(latest) == 0 {
			return latest, err
		}
		events = latest
		firstSequenceNumber := latest[0].SequenceNumber
		for _, event := range latest {
			firstSequenceNumber = min(firstSequenceNumber, event.SequenceNumber)
		}
		firstEvent, effectiveLimit = previousRange(firstSequenceNumber, effectiveLimit-min(effectiveLimit, uint64(len(latest))))
	}

	pages := (effectiveLimit + eventsPageSize - 1) / eventsPageSize
	channels := make([]chan ConcResponse[[]*api.Event], pages)
	for i := range pages {
		channels[i] = make(chan ConcResponse[[]*api.Event], 1)
		pageStart := firstEvent + i*eventsPageSize
		pageLimit := min(eventsPageSize, effectiveLimit-i*eventsPageSize)
		go fetch(func() ([]*api.Event, error) {
			return rc.eventsPage(baseUrl, &pageStart, pageLimit)
		}, channels[i])
	}

	for _, ch := range channels {
		response := <-ch
		if response.Err != nil {
			return nil, response.Err
		}
		events = append(events, response.Result...)
	}

	sort.Slice(events, func(i, j int) bool {
		return events[i].SequenceNumber < events[j].SequenceNumber
	})

	return events, nil
}

// previousRange gives the range of up to count items right before first, stopping at 0
func previousRange(first uint64, count uint64) (uint64, uint64) {
	count = min(first, count)
	return first - count, count
}

// handleTransactions is a helper function for fetching transactions
//
// It will fetch the transactions from the node in a single request if possible, otherwise it will fetch them concurrently.
func (rc *NodeClient) handleTransactions(
	start *uint64,
	limit *uint64,
	getFirst func(txns *[]*api.CommittedTransaction) (first uint64, ok bool),
	getTxns func(start *uint64, limit *uint64) ([]*api.CommittedTransaction, error),
) ([]*api.CommittedTransaction, error) {
	// Can only pull everything in parallel if a start and a limit is handled
	if start != nil && limit != nil {
		return rc.transactionsConcurrent(*start, *limit, getTxns)
	} else if limit != nil {
		// If we don't know the start, we can only pull one page first, then handle the rest
		// Note that, this actually pulls the last page first, then goes backwards
		actualLimit := *limit
		txns, err := getTxns(nil, limit)
		if err != nil {
			return nil, err
		}

		// If we have enough transactions, return otherwise, pull the rest
		numTxns := uint64(len(txns))
		if numTxns >= actualLimit {
			return txns, nil
		}

		first, ok := getFirst(&txns)
		if !ok {
			return txns, nil
		}
		newStart, newLength := previousRange(first, actualLimit-numTxns)
		if newLength == 0 {
			return txns, nil
		}
		extra, err := rc.transactionsConcurrent(newStart, newLength, getTxns)
		if err != nil {
			return nil, err
		}

		return append(extra, txns...), nil
	}

	// If we know the start, just pull one page
	return getTxns(start, nil)
}

// transactionsConcurrent fetches the transactions from the node concurrently
//
// It will fetch the transactions concurrently if the limit is greater than the page size, otherwise it will fetch them in a single request.
func (rc *NodeClient) transactionsConcurrent(
	start uint64,
	limit uint64,
	getTxns func(start *uint64, limit *uint64) ([]*api.CommittedTransaction, error),
) ([]*api.CommittedTransaction, error) {
	const transactionsPageSize = 100
	// If the limit is  greater than the page size, we need to fetch concurrently, otherwise not
	if limit > transactionsPageSize {
		numChannels := limit / transactionsPageSize
		if limit%transactionsPageSize > 0 {
			numChannels++
		}

		// Concurrently fetch all the transactions by the page size
		channels := make([]chan ConcResponse[[]*api.CommittedTransaction], numChannels)
		for i := uint64(0); i*transactionsPageSize < limit; i++ {
			channels[i] = make(chan ConcResponse[[]*api.CommittedTransaction], 1)
			st := start + i*100 // TODO: allow page size to be configured
			li := min(transactionsPageSize, limit-i*transactionsPageSize)
			go fetch(func() ([]*api.CommittedTransaction, error) {
				return rc.transactionsConcurrent(st, li, getTxns)
			}, channels[i])
		}

		// Collect all the responses
		responses := make([]*api.CommittedTransaction, 0)
		for i, ch := range channels {
			response := <-ch
			if response.Err != nil {
				return nil, response.Err
			}
			responses = append(responses, response.Result...)
			close(channels[i])
		}

		// Sort to keep ordering
		sort.Slice(responses, func(i, j int) bool {
			return responses[i].Version() < responses[j].Version()
		})
		return responses, nil
	}

	response, err := getTxns(&start, &limit)
	if err != nil {
		return nil, err
	}

	return response, nil
}

// transactionsInner fetches the transactions from the node in a single request
func (rc *NodeClient) transactionsInner(start *uint64, limit *uint64) ([]*api.CommittedTransaction, error) {
	au := rc.baseUrl.JoinPath("transactions")
	params := url.Values{}
	if start != nil {
		params.Set("start", strconv.FormatUint(*start, 10))
	}
	if limit != nil {
		params.Set("limit", strconv.FormatUint(*limit, 10))
	}
	if len(params) != 0 {
		au.RawQuery = params.Encode()
	}
	data, err := Get[[]*api.CommittedTransaction](rc, au.String())
	if err != nil {
		return data, fmt.Errorf("get transactions api err: %w", err)
	}
	return data, nil
}

// accountTransactionsInner fetches the transactions from the node in a single request for a single account
func (rc *NodeClient) accountTransactionsInner(account AccountAddress, start *uint64, limit *uint64) ([]*api.CommittedTransaction, error) {
	au := rc.baseUrl.JoinPath(fmt.Sprintf("accounts/%s/transactions", account.String()))
	params := url.Values{}
	if start != nil {
		params.Set("start", strconv.FormatUint(*start, 10))
	}
	if limit != nil {
		params.Set("limit", strconv.FormatUint(*limit, 10))
	}
	if len(params) != 0 {
		au.RawQuery = params.Encode()
	}

	data, err := Get[[]*api.CommittedTransaction](rc, au.String())
	if err != nil {
		return data, fmt.Errorf("get account transactions api err: %w", err)
	}
	return data, nil
}

// SubmitTransaction submits a signed transaction to the network
//
// If the outcome is ambiguous, for example because the connection was lost, it looks up the transaction by its hash. If
// the node doesn't know the transaction either, it returns an [UnknownSubmissionError] with the hash.
func (rc *NodeClient) SubmitTransaction(signedTxn *SignedTransaction) (*api.SubmitTransactionResponse, error) {
	sblob, err := bcs.Serialize(signedTxn)
	if err != nil {
		return nil, err
	}
	if err := checkSignedTransactionSize(len(sblob)); err != nil {
		return nil, err
	}
	bodyReader := bytes.NewReader(sblob)
	au := rc.baseUrl.JoinPath("transactions")
	data, err := Post[*api.SubmitTransactionResponse](rc, au.String(), ContentTypeAptosSignedTxnBcs, bodyReader)
	if err != nil {
		err = fmt.Errorf("submit transaction api err: %w", err)
		if !isAmbiguousSubmitError(err) {
			return nil, err
		}
		hash, hashErr := signedTxn.Hash()
		if hashErr != nil {
			return nil, errors.Join(err, hashErr)
		}
		txn := rc.lookupSubmitted(hash)
		if txn == nil {
			return nil, &UnknownSubmissionError{Hashes: []string{hash}, Err: err}
		}
		return submitResponseFromTransaction(txn, hash, signedTxn), nil
	}
	return data, nil
}

// BatchSubmitTransaction submits a collection of signed transactions to the network in a single request
//
// It will return the responses in the same order as the input transactions that failed.  If the response is empty, then
// all transactions succeeded.
//
// Ambiguous outcomes are handled as in [NodeClient.SubmitTransaction].
func (rc *NodeClient) BatchSubmitTransaction(signedTxns []*SignedTransaction) (*api.BatchSubmitTransactionResponse, error) {
	for i, txn := range signedTxns {
		if err := txn.CheckSize(); err != nil {
			return nil, fmt.Errorf("transaction %d: %w", i, err)
		}
	}
	sblob, err := bcs.SerializeSequenceOnly(signedTxns)
	if err != nil {
		return nil, err
	}
	bodyReader := bytes.NewReader(sblob)
	au := rc.baseUrl.JoinPath("transactions/batch")
	response, err := Post[*api.BatchSubmitTransactionResponse](rc, au.String(), ContentTypeAptosSignedTxnBcs, bodyReader)
	if err != nil {
		err = fmt.Errorf("submit transaction api err: %w", err)
		if !isAmbiguousSubmitError(err) {
			return nil, err
		}
		unknown, hashErr := rc.lookupUnsubmitted(signedTxns)
		if hashErr != nil {
			return nil, errors.Join(err, hashErr)
		}
		if len(unknown) > 0 {
			return nil, &UnknownSubmissionError{Hashes: unknown, Err: err}
		}
		return &api.BatchSubmitTransactionResponse{}, nil
	}
	return response, nil
}

// SimulateTransaction simulates a transaction
func (rc *NodeClient) SimulateTransaction(rawTxn *RawTransaction, sender TransactionSigner, options ...any) ([]*api.UserTransaction, error) {
	// build authenticator for simulation
	auth := sender.SimulationAuthenticator()

	// generate signed transaction for simulation (with zero signature)
	signedTxn, err := rawTxn.SignedTransactionWithAuthenticator(auth)
	if err != nil {
		return nil, err
	}

	return rc.simulateTransactionInner(signedTxn, options...)
}

// SimulateTransactionMultiAgent simulates a transaction as fee payer or multi agent
func (rc *NodeClient) SimulateTransactionMultiAgent(rawTxn *RawTransactionWithData, sender TransactionSigner, options ...any) ([]*api.UserTransaction, error) {
	var feePayer *AccountAddress
	var additionalSigners []AccountAddress

	for _, option := range options {
		switch ovalue := option.(type) {
		case FeePayer:
			feePayer = ovalue
		case AdditionalSigners:
			additionalSigners = ovalue
		default:
			// Silently ignore unknown arguments, as there are types that are passed down further
		}
	}

	var signedTxn *SignedTransaction
	var ok bool
	if feePayer != nil {
		senderAuth := sender.SimulationAuthenticator()
		feePayerAuth := crypto.NoAccountAuthenticator()
		additionalSignersAuth := make([]crypto.AccountAuthenticator, len(additionalSigners))
		for i := range additionalSigners {
			additionalSignersAuth[i] = *crypto.NoAccountAuthenticator()
		}
		signedTxn, ok = rawTxn.ToFeePayerSignedTransaction(senderAuth, feePayerAuth, additionalSignersAuth)
		if !ok {
			return nil, errors.New("failed to convert fee payer signer to signed transaction")
		}
	} else {
		senderAuth := sender.SimulationAuthenticator()
		additionalSignersAuth := make([]crypto.AccountAuthenticator, len(additionalSigners))
		for i := range additionalSigners {
			additionalSignersAuth[i] = *crypto.NoAccountAuthenticator()
		}
		signedTxn, ok = rawTxn.ToMultiAgentSignedTransaction(senderAuth, additionalSignersAuth)
		if !ok {
			return nil, errors.New("failed to convert multi agent signer to signed transaction")
		}
	}

	return rc.simulateTransactionInner(signedTxn, options...)
}

func (rc *NodeClient) simulateTransactionInner(signedTxn *SignedTransaction, options ...any) ([]*api.UserTransaction, error) {
	sblob, err := bcs.Serialize(signedTxn)
	if err != nil {
		return nil, err
	}
	bodyReader := bytes.NewReader(sblob)
	au := rc.baseUrl.JoinPath("transactions/simulate")

	// parse simulate tx options
	params := url.Values{}
	for _, arg := range options {
		switch value := arg.(type) {
		case EstimateGasUnitPrice:
			params.Set("estimate_gas_unit_price", strconv.FormatBool(bool(value)))
		case EstimateMaxGasAmount:
			params.Set("estimate_max_gas_amount", strconv.FormatBool(bool(value)))
		case EstimatePrioritizedGasUnitPrice:
			params.Set("estimate_prioritized_gas_unit_price", strconv.FormatBool(bool(value)))
		default:
			// Silently ignore unknown arguments, as there are multiple intakes
		}
	}
	if len(params) != 0 {
		au.RawQuery = params.Encode()
	}

	data, err := Post[[]*api.UserTransaction](rc, au.String(), ContentTypeAptosSignedTxnBcs, bodyReader)
	if err != nil {
		return nil, fmt.Errorf("simulate transaction api err: %w", err)
	}

	return data, nil
}

// GetChainId gets the chain ID of the network
func (rc *NodeClient) GetChainId() (uint8, error) {
	chainId, ok := rc.cachedChainId()
	if !ok {
		// Calling Info will cache the ChainId
		info, err := rc.Info()
		if err != nil {
			return 0, err
		}
		return info.ChainId, nil
	}
	return chainId, nil
}

// cachedChainId gives the chain ID, if it was configured or fetched before
func (rc *NodeClient) cachedChainId() (uint8, bool) {
	chainId := rc.chainId.Load()
	return uint8(chainId), chainId != 0 //nolint:gosec // only ever stored from a uint8
}

// BuildTransaction builds a raw transaction for signing for a single signer
//
// For MultiAgent and FeePayer transactions use [NodeClient.BuildTransactionMultiAgent]
//
// Accepts options:
//   - [MaxGasAmount]
//   - [GasUnitPrice]
//   - [ExpirationSeconds]
//   - [SequenceNumber]
//   - [ChainIdOption]
func (rc *NodeClient) BuildTransaction(sender AccountAddress, payload TransactionPayload, options ...any) (*RawTransaction, error) {
	maxGasAmount := DefaultMaxGasAmount
	gasUnitPrice := DefaultGasUnitPrice
	expirationSeconds := DefaultExpirationSeconds
	sequenceNumber := uint64(0)
	haveSequenceNumber := false
	chainId := uint8(0)
	haveChainId := false
	haveGasUnitPrice := false

	for opti, option := range options {
		switch ovalue := option.(type) {
		case MaxGasAmount:
			maxGasAmount = uint64(ovalue)
		case GasUnitPrice:
			gasUnitPrice = uint64(ovalue)
			haveGasUnitPrice = true
		case ExpirationSeconds:
			expirationSeconds = uint64(ovalue)
		case SequenceNumber:
			sequenceNumber = uint64(ovalue)
			haveSequenceNumber = true
		case ChainIdOption:
			chainId = uint8(ovalue)
			haveChainId = true
		default:
			return nil, fmt.Errorf("BuildTransaction arg [%d] unknown option type %T", opti+4, option)
		}
	}

	return rc.buildTransactionInner(sender, payload, maxGasAmount, gasUnitPrice, haveGasUnitPrice, expirationSeconds, sequenceNumber, haveSequenceNumber, chainId, haveChainId)
}

// BuildTransactionMultiAgent builds a raw transaction for signing with fee payer or multi-agent
//
// For single signer transactions use [NodeClient.BuildTransaction]
//
// Accepts options:
//   - [MaxGasAmount]
//   - [GasUnitPrice]
//   - [ExpirationSeconds]
//   - [SequenceNumber]
//   - [ChainIdOption]
//   - [FeePayer]
//   - [AdditionalSigners]
func (rc *NodeClient) BuildTransactionMultiAgent(sender AccountAddress, payload TransactionPayload, options ...any) (*RawTransactionWithData, error) {
	maxGasAmount := DefaultMaxGasAmount
	gasUnitPrice := DefaultGasUnitPrice
	expirationSeconds := DefaultExpirationSeconds
	sequenceNumber := uint64(0)
	haveSequenceNumber := false
	chainId := uint8(0)
	haveChainId := false
	haveGasUnitPrice := false

	var feePayer *AccountAddress
	var additionalSigners []AccountAddress

	for opti, option := range options {
		switch ovalue := option.(type) {
		case MaxGasAmount:
			maxGasAmount = uint64(ovalue)
		case GasUnitPrice:
			gasUnitPrice = uint64(ovalue)
			haveGasUnitPrice = true
		case ExpirationSeconds:
			expirationSeconds = uint64(ovalue)
		case SequenceNumber:
			sequenceNumber = uint64(ovalue)
			haveSequenceNumber = true
		case ChainIdOption:
			chainId = uint8(ovalue)
			haveChainId = true
		case FeePayer:
			feePayer = ovalue
		case AdditionalSigners:
			additionalSigners = ovalue
		default:
			return nil, fmt.Errorf("APTTransferTransaction arg [%d] unknown option type %T", opti+4, option)
		}
	}

	// Build the base raw transaction
	rawTxn, err := rc.buildTransactionInner(sender, payload, maxGasAmount, gasUnitPrice, haveGasUnitPrice, expirationSeconds, sequenceNumber, haveSequenceNumber, chainId, haveChainId)
	if err != nil {
		return nil, err
	}

	// Based on the options, choose which to use
	if feePayer != nil {
		return &RawTransactionWithData{
			Variant: MultiAgentWithFeePayerRawTransactionWithDataVariant,
			Inner: &MultiAgentWithFeePayerRawTransactionWithData{
				RawTxn:           rawTxn,
				FeePayer:         feePayer,
				SecondarySigners: additionalSigners,
			},
		}, nil
	}

	return &RawTransactionWithData{
		Variant: MultiAgentRawTransactionWithDataVariant,
		Inner: &MultiAgentRawTransactionWithData{
			RawTxn:           rawTxn,
			SecondarySigners: additionalSigners,
		},
	}, nil
}

func (rc *NodeClient) buildTransactionInner(
	sender AccountAddress,
	payload TransactionPayload,
	maxGasAmount uint64,
	gasUnitPrice uint64,
	haveGasUnitPrice bool,
	expirationSeconds uint64,
	sequenceNumber uint64,
	haveSequenceNumber bool,
	chainId uint8,
	haveChainId bool,
) (*RawTransaction, error) {
	// Fetch requirements concurrently, and then consume them

	// Fetch GasUnitPrice which may be cached
	var gasPriceErrChannel chan error
	if !haveGasUnitPrice {
		gasPriceErrChannel = make(chan error, 1)
		go func() {
			gasPriceEstimation, innerErr := rc.EstimateGasPrice()
			if innerErr != nil {
				gasPriceErrChannel <- innerErr
			} else {
				gasUnitPrice = gasPriceEstimation.GasEstimate
				gasPriceErrChannel <- nil
			}
			close(gasPriceErrChannel)
		}()
	}

	// Fetch ChainId which may be cached
	var chainIdErrChannel chan error
	if !haveChainId {
		cachedChainId, ok := rc.cachedChainId()
		if !ok {
			chainIdErrChannel = make(chan error, 1)
			go func() {
				chain, innerErr := rc.GetChainId()
				if innerErr != nil {
					chainIdErrChannel <- innerErr
				} else {
					chainId = chain
					chainIdErrChannel <- nil
				}
				close(chainIdErrChannel)
			}()
		} else {
			chainId = cachedChainId
		}
	}

	// Fetch sequence number unless provided
	var accountErrChannel chan error
	if !haveSequenceNumber {
		accountErrChannel = make(chan error, 1)
		go func() {
			account, innerErr := rc.Account(sender)
			if innerErr != nil {
				accountErrChannel <- innerErr
				close(accountErrChannel)
				return
			}
			seqNo, innerErr := account.SequenceNumber()
			if innerErr != nil {
				accountErrChannel <- innerErr
				close(accountErrChannel)
				return
			}
			sequenceNumber = seqNo
			accountErrChannel <- nil
			close(accountErrChannel)
		}()
	}

	// TODO: optionally simulate for max gas
	// Wait on the errors
	if chainIdErrChannel != nil {
		chainIdErr := <-chainIdErrChannel
		if chainIdErr != nil {
			return nil, chainIdErr
		}
	}
	if accountErrChannel != nil {
		accountErr := <-accountErrChannel
		if accountErr != nil {
			return nil, accountErr
		}
	}
	if gasPriceErrChannel != nil {
		gasPriceErr := <-gasPriceErrChannel
		if gasPriceErr != nil {
			return nil, gasPriceErr
		}
	}

	now, err := util.IntToU64(int(time.Now().Unix()))
	if err != nil {
		return nil, err
	}
	expirationTimestampSeconds := now + expirationSeconds

	// Base raw transaction used for all requests
	return &RawTransaction{
		Sender:                     sender,
		SequenceNumber:             sequenceNumber,
		Payload:                    payload,
		MaxGasAmount:               maxGasAmount,
		GasUnitPrice:               gasUnitPrice,
		ExpirationTimestampSeconds: expirationTimestampSeconds,
		ChainId:                    chainId,
	}, nil
}

// View calls a view function on the blockchain and returns the return value of the function
func (rc *NodeClient) View(payload *ViewPayload, ledgerVersion ...uint64) ([]any, error) {
	serializer := bcs.Serializer{}
	payload.MarshalBCS(&serializer)
	err := serializer.Error()
	if err != nil {
		return nil, err
	}
	sblob := serializer.ToBytes()
	bodyReader := bytes.NewReader(sblob)
	au := rc.baseUrl.JoinPath("view")
	if len(ledgerVersion) > 0 {
		params := url.Values{}
		params.Set("ledger_version", strconv.FormatUint(ledgerVersion[0], 10))
		au.RawQuery = params.Encode()
	}

	data, err := Post[[]any](rc, au.String(), ContentTypeAptosViewFunctionBcs, bodyReader)
	if err != nil {
		return nil, fmt.Errorf("view function api err: %w", err)
	}
	return data, nil
}

// EstimateGasPrice estimates the gas price given on-chain data
// TODO: add caching for some period of time
func (rc *NodeClient) EstimateGasPrice() (EstimateGasInfo, error) {
	au := rc.baseUrl.JoinPath("estimate_gas_price")
	info, err := Get[EstimateGasInfo](rc, au.String())
	if err != nil {
		return info, fmt.Errorf("estimate gas price err: %w", err)
	}
	return info, nil
}

// AccountAPTBalance fetches the balance of an account of APT.  Response is in octas or 1/10^8 APT.
func (rc *NodeClient) AccountAPTBalance(account AccountAddress, ledgerVersion ...uint64) (uint64, error) {
	accountBytes, err := bcs.Serialize(&account)
	if err != nil {
		return 0, err
	}
	values, err := rc.View(&ViewPayload{
		Module: ModuleId{
			Address: AccountOne,
			Name:    "coin",
		},
		Function: "balance",
		ArgTypes: []TypeTag{AptosCoinTypeTag},
		Args:     [][]byte{accountBytes},
	}, ledgerVersion...)
	if err != nil {
		return 0, err
	}
	str, ok := values[0].(string)
	if !ok {
		return 0, errors.New("account balance err: could not convert account bytes")
	}
	return StrToUint64(str)
}

// NodeAPIHealthCheck performs a health check on the node
//
// Returns a HealthCheckResponse if successful, returns error if not.
func (rc *NodeClient) NodeAPIHealthCheck(durationSecs ...uint64) (api.HealthCheckResponse, error) {
	au := rc.baseUrl.JoinPath("-/healthy")
	if len(durationSecs) > 0 {
		params := url.Values{}
		params.Set("duration_secs", strconv.FormatUint(durationSecs[0], 10))
		au.RawQuery = params.Encode()
	}
	return Get[api.HealthCheckResponse](rc, au.String())
}

// NodeHealthCheck performs a health check on the node
//
// Returns a HealthCheckResponse if successful, returns error if not.
//
// Deprecated: Use NodeAPIHealthCheck instead
func (rc *NodeClient) NodeHealthCheck(durationSecs ...uint64) (api.HealthCheckResponse, error) {
	return rc.NodeAPIHealthCheck(durationSecs...)
}

// BuildSignAndSubmitTransaction builds, signs, and submits a transaction to the network
func (rc *NodeClient) BuildSignAndSubmitTransaction(sender TransactionSigner, payload TransactionPayload, options ...any) (*api.SubmitTransactionResponse, error) {
	rawTxn, err := rc.BuildTransaction(sender.AccountAddress(), payload, options...)
	if err != nil {
		return nil, err
	}
	signedTxn, err := rawTxn.SignedTransaction(sender)
	if err != nil {
		return nil, err
	}
	return rc.SubmitTransaction(signedTxn)
}

// setHeaders safely copies headers from the NodeClient to the request
func (rc *NodeClient) setHeaders(req *http.Request) {
	rc.headersMux.RLock()
	defer rc.headersMux.RUnlock()
	for key, value := range rc.headers {
		req.Header.Set(key, value)
	}
}

// Get makes a GET request to the endpoint and parses the response into the given type with JSON
func Get[T any](rc *NodeClient, getUrl string) (T, error) {
	return getWithContext[T](context.Background(), rc, getUrl)
}

// getWithContext is [Get], with a context to limit the time the request takes
func getWithContext[T any](ctx context.Context, rc *NodeClient, getUrl string) (T, error) {
	var out T
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, getUrl, nil)
	if err != nil {
		return out, err
	}
	req.Header.Set(ClientHeader, ClientHeaderValue)

	// Set all preset headers
	rc.setHeaders(req)

	response, err := rc.client.Do(req) //nolint:gosec // URL is provided by SDK user via configuration
	if err != nil {
		err = fmt.Errorf("GET %s, %w", getUrl, err)
		return out, err
	}
	defer response.Body.Close()

	if response.StatusCode >= 400 {
		err = NewHttpError(response)
		return out, err
	}
	blob, err := io.ReadAll(response.Body)
	if err != nil {
		return out, fmt.Errorf("error getting response data, %w", err)
	}
	err = json.Unmarshal(blob, &out)
	if err != nil {
		return out, err
	}
	return out, nil
}

// GetBCS makes a GET request to the endpoint and parses the response into the given type with BCS
func (rc *NodeClient) GetBCS(getUrl string) ([]byte, error) {
	req, err := http.NewRequest(http.MethodGet, getUrl, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/x-bcs")
	req.Header.Set(ClientHeader, ClientHeaderValue)

	// Set all preset headers
	rc.setHeaders(req)

	response, err := rc.client.Do(req) //nolint:gosec // URL is provided by SDK user via configuration
	if err != nil {
		return nil, fmt.Errorf("GET %s, %w", getUrl, err)
	}
	defer response.Body.Close()
	if response.StatusCode >= 400 {
		return nil, NewHttpError(response)
	}
	blob, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, fmt.Errorf("error getting response data, %w", err)
	}
	return blob, nil
}

// Post makes a POST request to the endpoint with the given body and parses the response into the given type with JSON
func Post[T any](rc *NodeClient, postUrl string, contentType string, body io.Reader) (T, error) {
	var data T
	if body == nil {
		body = http.NoBody
	}
	req, err := http.NewRequest(http.MethodPost, postUrl, body)
	if err != nil {
		return data, err
	}
	req.Header.Set("Content-Type", contentType)
	req.Header.Set(ClientHeader, ClientHeaderValue)

	// Set all preset headers
	rc.setHeaders(req)

	response, err := rc.client.Do(req) //nolint:gosec // URL is provided by SDK user via configuration
	if err != nil {
		err = fmt.Errorf("POST %s, %w", postUrl, err)
		return data, err
	}
	defer response.Body.Close()
	if response.StatusCode >= 400 {
		err = NewHttpError(response)
		return data, err
	}
	blob, err := io.ReadAll(response.Body)
	if err != nil {
		err = fmt.Errorf("error getting response data, %w", err)
		return data, err
	}

	err = json.Unmarshal(blob, &data)
	return data, err
}

// ConcResponse is a concurrent response wrapper as a return type for all APIs.  It is meant to specifically be used in channels.
type ConcResponse[T any] struct {
	Result T
	Err    error
}

// fetch is a helper function to fetch data concurrently with a channel and support error and value together
// TODO: Support multiple output channels?
func fetch[T any](inner func() (T, error), result chan ConcResponse[T]) {
	response, err := inner()
	if err != nil {
		result <- ConcResponse[T]{Err: err}
	} else {
		result <- ConcResponse[T]{Result: response}
	}
}
