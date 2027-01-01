package ans

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	aptos "github.com/aptos-labs/aptos-go-sdk/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newRouter returns a client for a node with the ANS router. Like a real node, it
// only accepts {"vec":[...]} for the Option<String> of the subdomain.
func newRouter(t *testing.T, expiration func(w http.ResponseWriter)) *Client {
	t.Helper()
	targets := map[string]string{"alice": "0x1", "www.alice": "0x2"}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Function  string            `json:"function"`
			Arguments []json.RawMessage `json:"arguments"`
		}
		if !assert.NoError(t, json.NewDecoder(r.Body).Decode(&request)) || !assert.Len(t, request.Arguments, 2) {
			return
		}
		var name string
		var subdomain struct {
			Vec []string `json:"vec"`
		}
		err := json.Unmarshal(request.Arguments[0], &name)
		if err == nil {
			err = json.Unmarshal(request.Arguments[1], &subdomain)
		}
		if err != nil || subdomain.Vec == nil {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"message":"parse arguments[1] failed. Expecting a JSON Map for struct.","error_code":"invalid_input"}`))
			return
		}
		if len(subdomain.Vec) == 1 {
			name = subdomain.Vec[0] + "." + name
		}

		target, exists := targets[name]
		switch request.Function {
		case RouterAddress.String() + "::router::get_target_addr":
			if exists {
				_, _ = w.Write([]byte(`[{"vec":["` + target + `"]}]`))
			} else {
				_, _ = w.Write([]byte(`[{"vec":[]}]`))
			}
		case RouterAddress.String() + "::router::get_expiration":
			expiration(w)
		case RouterAddress.String() + "::router::can_register":
			_, _ = w.Write([]byte("[" + strconv.FormatBool(!exists) + "]"))
		default:
			t.Errorf("unexpected function %s", request.Function)
		}
	}))
	t.Cleanup(server.Close)
	client, err := aptos.NewClient(aptos.NetworkConfig{NodeURL: server.URL, ChainID: 1})
	require.NoError(t, err)
	return NewClient(client)
}

func expiresAt(at time.Time) func(w http.ResponseWriter) {
	return func(w http.ResponseWriter) {
		_, _ = w.Write([]byte(`["` + strconv.FormatInt(at.Unix(), 10) + `"]`))
	}
}

func TestClient_Resolve(t *testing.T) {
	t.Parallel()
	valid := expiresAt(time.Now().Add(time.Hour))

	for name, want := range map[string]aptos.AccountAddress{"alice.apt": aptos.AccountOne, "www.alice.apt": aptos.AccountTwo} {
		address, err := newRouter(t, valid).Resolve(context.Background(), name)
		require.NoError(t, err)
		assert.Equal(t, want, address)
	}

	_, err := newRouter(t, valid).Resolve(context.Background(), "nobody.apt")
	require.ErrorIs(t, err, ErrNameNotFound)

	// The router returns the target address of expired names
	_, err = newRouter(t, expiresAt(time.Now().Add(-time.Hour))).Resolve(context.Background(), "alice.apt")
	require.ErrorIs(t, err, ErrNameExpired)
}

func TestClient_Resolve_UnknownExpiration(t *testing.T) {
	t.Parallel()
	client := newRouter(t, func(w http.ResponseWriter) { w.WriteHeader(http.StatusServiceUnavailable) })
	_, err := client.Resolve(context.Background(), "alice.apt")
	require.ErrorIs(t, err, aptos.ErrUnavailable)
}

func TestClient_IsAvailable(t *testing.T) {
	t.Parallel()
	client := newRouter(t, expiresAt(time.Now()))
	for name, want := range map[string]bool{"alice.apt": false, "www.alice.apt": false, "nobody.apt": true} {
		available, err := client.IsAvailable(context.Background(), name)
		require.NoError(t, err)
		assert.Equal(t, want, available, name)
	}
}
