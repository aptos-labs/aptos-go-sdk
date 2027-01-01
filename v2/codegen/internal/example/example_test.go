package example

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"

	aptos "github.com/aptos-labs/aptos-go-sdk/v2"
	"github.com/aptos-labs/aptos-go-sdk/v2/internal/bcs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// encodeArgs gives the BCS of each argument, as the node gets them.
func encodeArgs(t *testing.T, payload *aptos.EntryFunctionPayload, err error) [][]byte {
	t.Helper()
	require.NoError(t, err)
	data, err := bcs.Serialize(&aptos.RawTransaction{Payload: payload})
	require.NoError(t, err)
	decoded := &aptos.RawTransaction{}
	require.NoError(t, bcs.Deserialize(decoded, data))
	entry, ok := decoded.Payload.(*aptos.EntryFunctionPayload)
	require.True(t, ok)
	assert.Equal(t, ModuleAddress, entry.Module.Address)
	args := make([][]byte, len(entry.Args))
	for i, arg := range entry.Args {
		raw, ok := arg.(aptos.RawArg)
		require.True(t, ok)
		args[i] = raw
	}
	return args
}

// le is a little endian integer with the given size
func le(value byte, size int) []byte {
	return append([]byte{value}, make([]byte, size-1)...)
}

func TestEntryFunctions(t *testing.T) {
	t.Parallel()
	payload, err := Integers(1, 2, 3, 4, big.NewInt(5), big.NewInt(6), -1, 8, 9, 10, big.NewInt(-1), big.NewInt(12))
	assert.Equal(t, [][]byte{
		{1},
		le(2, 2), le(3, 4), le(4, 8), le(5, 16), le(6, 32),
		{0xff},
		le(8, 2), le(9, 4), le(10, 8), bytes.Repeat([]byte{0xff}, 16), le(12, 32),
	}, encodeArgs(t, payload, err))

	payload, err = Others(true, "hi", []byte{7}, aptos.AccountTwo)
	assert.Equal(t, [][]byte{{1}, {2, 'h', 'i'}, {1, 7}, aptos.AccountTwo[:]}, encodeArgs(t, payload, err))

	payload, err = Vectors([]uint64{1}, []*big.Int{big.NewInt(2)}, []string{"a", "b"}, [][]byte{{1, 2}, {}}, [][]*big.Int{{big.NewInt(3)}, nil})
	assert.Equal(t, [][]byte{
		append([]byte{1}, le(1, 8)...), append([]byte{1}, le(2, 16)...),
		{2, 1, 'a', 1, 'b'},
		{2, 2, 1, 2, 0},
		append(append([]byte{2, 1}, le(3, 32)...), 0),
	}, encodeArgs(t, payload, err))

	n, number := big.NewInt(2), uint64(4)
	payload, err = Options(nil, &n, &[]uint64{3}, []*uint64{nil, &number})
	assert.Equal(t, [][]byte{
		{0}, append([]byte{1}, le(2, 16)...), append([]byte{1, 1}, le(3, 8)...), append([]byte{2, 0, 1}, le(4, 8)...),
	}, encodeArgs(t, payload, err))

	payload, err = Generic(nil, aptos.RawArg{9}, nil, aptos.TypeTag{}, aptos.TypeTag{})
	require.NoError(t, err)
	assert.Len(t, payload.TypeArgs, 2)
	_, err = Generic(nil, aptos.RawArg{9}, nil)
	require.ErrorContains(t, err, "expected 2 type arguments")
}

// viewClient returns a client that answers views with result, and the arguments
// of the last view.
func viewClient(t *testing.T, result string) (aptos.Client, *string) {
	t.Helper()
	args := new(string)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var request struct {
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(body, &request); err != nil {
			t.Error(err)
		}
		*args = string(request.Arguments)
		_, _ = w.Write([]byte(result))
	}))
	t.Cleanup(server.Close)
	client, err := aptos.NewClient(aptos.NetworkConfig{NodeURL: server.URL, ChainID: 4})
	require.NoError(t, err)
	return client, args
}

func TestViewFunctions(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	client, args := viewClient(t, `[{"vec":["340282366920938463463374607431768211455"]}]`)
	name := "abc"
	supply, err := SupplyView(ctx, client, big.NewInt(5), &name, []byte{1, 2})
	require.NoError(t, err)
	require.NotNil(t, supply)
	assert.Equal(t, "340282366920938463463374607431768211455", (*supply).String())
	assert.JSONEq(t, `["5",{"vec":["abc"]},"0x0102"]`, *args)

	client, args = viewClient(t, `[{"vec":[]}]`)
	supply, err = SupplyView(ctx, client, big.NewInt(5), nil, nil)
	require.NoError(t, err)
	assert.Nil(t, supply)
	assert.JSONEq(t, `["5",{"vec":[]},"0x"]`, *args)

	client, _ = viewClient(t, `[255,65535,4294967295,"18446744073709551615","5","6",-1,-2,-3,"-4","-5","-6"]`)
	u8, u16, u32, u64, u128, u256, i8, i16, i32, i64, i128, i256, err := AllIntegers(ctx, client)
	require.NoError(t, err)
	assert.Equal(
		t,
		[]any{uint8(255), uint16(65535), uint32(4294967295), uint64(18446744073709551615), big.NewInt(5), big.NewInt(6), int8(-1), int16(-2), int32(-3), int64(-4), big.NewInt(-5), big.NewInt(-6)},
		[]any{u8, u16, u32, u64, u128, u256, i8, i16, i32, i64, i128, i256},
	)

	client, _ = viewClient(t, `[true,"text","0x1","0x0102",{"inner":"0x2"},{"current":"5"},[{"vec":[["0x3"]]},{"vec":[]}]]`)
	boolean, text, address, data, object, supplyStruct, nested, err := AllOthers(ctx, client)
	require.NoError(t, err)
	assert.Equal(
		t,
		[]any{true, "text", aptos.AccountOne, []byte{1, 2}, aptos.AccountTwo, map[string]any{"current": "5"}, []*[]aptos.AccountAddress{{aptos.AccountThree}, nil}},
		[]any{boolean, text, address, data, object, supplyStruct, nested},
	)

	require.NoError(t, Nothing(ctx, client))

	for _, unexpected := range []string{`[]`, `[1,2]`, `[null]`, `[-1]`, `[1.5]`, `["18446744073709551616"]`, `[{}]`} {
		client, _ = viewClient(t, unexpected)
		_, err = Balance(ctx, client, aptos.AccountOne, aptos.TypeTag{})
		require.Error(t, err, unexpected)
	}
}
