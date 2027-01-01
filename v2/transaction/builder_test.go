package transaction

import (
	"context"
	"testing"
	"time"

	aptos "github.com/aptos-labs/aptos-go-sdk/v2"
	"github.com/aptos-labs/aptos-go-sdk/v2/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuilder_Validate(t *testing.T) {
	t.Run("empty builder fails", func(t *testing.T) {
		b := New()
		err := b.Validate()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "sender is required")
	})

	t.Run("missing payload fails", func(t *testing.T) {
		b := New().Sender(aptos.AccountOne)
		err := b.Validate()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "payload is required")
	})

	t.Run("valid builder passes", func(t *testing.T) {
		b := New().
			Sender(aptos.AccountOne).
			EntryFunction("0x1::coin::transfer", nil)
		err := b.Validate()
		assert.NoError(t, err)
	})
}

func TestBuilder_EntryFunction(t *testing.T) {
	t.Run("parses full address", func(t *testing.T) {
		b := New().
			Sender(aptos.AccountOne).
			EntryFunction("0x1::coin::transfer", nil)
		require.NoError(t, b.Validate())
		assert.IsType(t, &aptos.EntryFunctionPayload{}, b.payload)

		payload, ok := b.payload.(*aptos.EntryFunctionPayload)
		require.True(t, ok, "expected EntryFunctionPayload")
		assert.Equal(t, aptos.AccountOne, payload.Module.Address)
		assert.Equal(t, "coin", payload.Module.Name)
		assert.Equal(t, "transfer", payload.Function)
	})

	t.Run("invalid format", func(t *testing.T) {
		b := New().
			Sender(aptos.AccountOne).
			EntryFunction("invalid", nil)
		err := b.Validate()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "invalid")
	})

	t.Run("with type args and args", func(t *testing.T) {
		b := New().
			Sender(aptos.AccountOne).
			EntryFunction("0x1::coin::transfer", []aptos.TypeTag{}, "arg1", uint64(100))
		require.NoError(t, b.Validate())

		payload, ok := b.payload.(*aptos.EntryFunctionPayload)
		require.True(t, ok, "expected EntryFunctionPayload")
		assert.Len(t, payload.Args, 2)
	})
}

func TestBuilder_Options(t *testing.T) {
	t.Run("max gas", func(t *testing.T) {
		b := New().
			Sender(aptos.AccountOne).
			EntryFunction("0x1::coin::transfer", nil).
			MaxGas(50000)
		assert.NotNil(t, b.maxGasAmount)
		assert.Equal(t, uint64(50000), *b.maxGasAmount)
	})

	t.Run("gas price", func(t *testing.T) {
		b := New().
			Sender(aptos.AccountOne).
			EntryFunction("0x1::coin::transfer", nil).
			GasPrice(100)
		assert.NotNil(t, b.gasUnitPrice)
		assert.Equal(t, uint64(100), *b.gasUnitPrice)
	})

	t.Run("sequence number", func(t *testing.T) {
		b := New().
			Sender(aptos.AccountOne).
			EntryFunction("0x1::coin::transfer", nil).
			SequenceNumber(42)
		assert.NotNil(t, b.sequenceNum)
		assert.Equal(t, uint64(42), *b.sequenceNum)
	})

	t.Run("expiration", func(t *testing.T) {
		b := New().
			Sender(aptos.AccountOne).
			EntryFunction("0x1::coin::transfer", nil).
			Expiration(60 * time.Second)
		assert.NotNil(t, b.expiration)
		assert.Equal(t, 60*time.Second, *b.expiration)
	})

	t.Run("estimate gas", func(t *testing.T) {
		b := New().
			Sender(aptos.AccountOne).
			EntryFunction("0x1::coin::transfer", nil).
			EstimateGas()
		assert.True(t, b.estimateGas)
		assert.False(t, b.prioritizedGas)
	})

	t.Run("prioritized gas", func(t *testing.T) {
		b := New().
			Sender(aptos.AccountOne).
			EntryFunction("0x1::coin::transfer", nil).
			PrioritizedGas()
		assert.True(t, b.estimateGas)
		assert.True(t, b.prioritizedGas)
	})

	t.Run("simulate first", func(t *testing.T) {
		b := New().
			Sender(aptos.AccountOne).
			EntryFunction("0x1::coin::transfer", nil).
			SimulateFirst()
		assert.True(t, b.simulateBeforeSubmit)
	})
}

func TestBuilder_MultiAgent(t *testing.T) {
	t.Run("adds secondary signers", func(t *testing.T) {
		b := New().
			Sender(aptos.AccountOne).
			SecondarySigners(aptos.AccountTwo, aptos.AccountThree).
			EntryFunction("0x1::multisig::execute", nil)

		assert.True(t, b.IsMultiAgent())
		assert.Len(t, b.secondarySigners, 2)
		assert.Equal(t, aptos.AccountTwo, b.secondarySigners[0])
		assert.Equal(t, aptos.AccountThree, b.secondarySigners[1])
	})

	t.Run("chained secondary signers", func(t *testing.T) {
		b := New().
			Sender(aptos.AccountOne).
			SecondarySigners(aptos.AccountTwo).
			SecondarySigners(aptos.AccountThree).
			EntryFunction("0x1::multisig::execute", nil)

		assert.Len(t, b.secondarySigners, 2)
	})
}

func TestBuilder_FeePayer(t *testing.T) {
	t.Run("sets fee payer", func(t *testing.T) {
		b := New().
			Sender(aptos.AccountOne).
			FeePayer(aptos.AccountTwo).
			EntryFunction("0x1::coin::transfer", nil)

		assert.True(t, b.IsFeePayer())
		assert.Equal(t, aptos.AccountTwo, *b.feePayer)
	})
}

func TestBuilder_Script(t *testing.T) {
	t.Run("sets script payload", func(t *testing.T) {
		bytecode := []byte{0x01, 0x02, 0x03}
		b := New().
			Sender(aptos.AccountOne).
			Script(bytecode, nil, "arg1")

		require.NoError(t, b.Validate())
		assert.IsType(t, &aptos.ScriptPayload{}, b.payload)

		payload, ok := b.payload.(*aptos.ScriptPayload)
		require.True(t, ok, "expected ScriptPayload")
		assert.Equal(t, bytecode, payload.Code)
		assert.Len(t, payload.Args, 1)
	})
}

func TestBuilder_ExpirationTimestamp(t *testing.T) {
	t.Run("future timestamp", func(t *testing.T) {
		futureTime := time.Now().Add(1 * time.Hour)
		b := New().
			Sender(aptos.AccountOne).
			EntryFunction("0x1::coin::transfer", nil).
			ExpirationTimestamp(futureTime)

		require.NoError(t, b.Validate())
		assert.NotNil(t, b.expiration)
	})

	t.Run("past timestamp fails", func(t *testing.T) {
		pastTime := time.Now().Add(-1 * time.Hour)
		b := New().
			Sender(aptos.AccountOne).
			EntryFunction("0x1::coin::transfer", nil).
			ExpirationTimestamp(pastTime)

		err := b.Validate()
		require.Error(t, err)
		assert.Contains(t, err.Error(), "past")
	})
}

func TestBuilder_Options_Output(t *testing.T) {
	b := New().
		Sender(aptos.AccountOne).
		EntryFunction("0x1::coin::transfer", nil).
		MaxGas(50000).
		GasPrice(100).
		SequenceNumber(42).
		Expiration(60 * time.Second).
		EstimateGas().
		SimulateFirst()

	opts := b.Options()
	// We can't easily inspect the options, but we can verify count
	assert.GreaterOrEqual(t, len(opts), 5)
}

func TestParseModuleFunction(t *testing.T) {
	tests := []struct {
		input    string
		wantAddr aptos.AccountAddress
		wantMod  string
		wantFunc string
		wantErr  bool
	}{
		{"0x1::coin::transfer", aptos.AccountOne, "coin", "transfer", false},
		{"0x1::aptos_account::transfer", aptos.AccountOne, "aptos_account", "transfer", false},
		{"invalid", aptos.AccountAddress{}, "", "", true},
		{"0x1::coin", aptos.AccountAddress{}, "", "", true},
		{"bad_addr::coin::transfer", aptos.AccountAddress{}, "", "", true},
	}

	for _, tc := range tests {
		t.Run(tc.input, func(t *testing.T) {
			mod, fn, err := parseModuleFunction(tc.input)
			if tc.wantErr {
				assert.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.wantAddr, mod.Address)
			assert.Equal(t, tc.wantMod, mod.Name)
			assert.Equal(t, tc.wantFunc, fn)
		})
	}
}

func TestTransferAPT(t *testing.T) {
	from := aptos.AccountOne
	to := aptos.AccountTwo
	amount := uint64(1_000_000)

	b := TransferAPT(from, to, amount)

	assert.Equal(t, &from, b.sender)
	assert.NotNil(t, b.payload)
	require.NoError(t, b.Validate())

	payload, ok := b.payload.(*aptos.EntryFunctionPayload)
	require.True(t, ok, "expected EntryFunctionPayload")
	assert.Equal(t, "aptos_account", payload.Module.Name)
	assert.Equal(t, "transfer", payload.Function)
	// The recipient is a Move address (32 raw bytes), not a vector<u8>.
	require.Len(t, payload.Args, 2)
	assert.Equal(t, to, payload.Args[0])
}

func TestTransferCoins(t *testing.T) {
	from := aptos.AccountOne
	to := aptos.AccountTwo
	amount := uint64(1_000_000)

	// Use the actual AptosCoinTypeTag
	coinType := aptos.AptosCoinTypeTag

	b := TransferCoins(from, to, coinType, amount)

	assert.Equal(t, &from, b.sender)
	assert.NotNil(t, b.payload)
	require.NoError(t, b.Validate())

	payload, ok := b.payload.(*aptos.EntryFunctionPayload)
	require.True(t, ok, "expected EntryFunctionPayload")
	require.Len(t, payload.Args, 2)
	assert.Equal(t, to, payload.Args[0])
	assert.Equal(t, "coin", payload.Module.Name)
	assert.Equal(t, "transfer", payload.Function)
	assert.Len(t, payload.TypeArgs, 1)
	assert.Equal(t, "0x1::aptos_coin::AptosCoin", payload.TypeArgs[0].String())
}

func TestBuilder_BuildOffline(t *testing.T) {
	t.Parallel()
	from := aptos.AccountOne
	to := aptos.AccountTwo

	raw, err := TransferAPT(from, to, 1000).SequenceNumber(7).BuildOffline(4, 1_900_000_000)
	require.NoError(t, err)
	assert.Equal(t, from, raw.Sender)
	assert.Equal(t, uint64(7), raw.SequenceNumber)
	assert.Equal(t, aptos.DefaultMaxGasAmount, raw.MaxGasAmount)
	assert.Equal(t, uint64(2_000_000), raw.MaxGasAmount)
	assert.Equal(t, uint64(100), raw.GasUnitPrice)
	assert.Equal(t, uint64(1_900_000_000), raw.ExpirationTimestampSeconds)
	assert.Equal(t, uint8(4), raw.ChainID)

	raw, err = TransferAPT(from, to, 1000).SequenceNumber(7).MaxGas(5).GasPrice(6).BuildOffline(1, 2)
	require.NoError(t, err)
	assert.Equal(t, uint64(5), raw.MaxGasAmount)
	assert.Equal(t, uint64(6), raw.GasUnitPrice)

	_, err = TransferAPT(from, to, 1000).BuildOffline(4, 1)
	require.ErrorContains(t, err, "sequence number")
	_, err = TransferAPT(from, to, 1000).SequenceNumber(1).EstimateGas().BuildOffline(4, 1)
	require.Error(t, err)
	_, err = TransferAPT(from, to, 1000).SequenceNumber(1).SimulateFirst().BuildOffline(4, 1)
	require.Error(t, err)
	_, err = New().SequenceNumber(1).BuildOffline(4, 1)
	require.Error(t, err)
}

func TestBuilder_Build_UnsupportedSettings(t *testing.T) {
	t.Parallel()
	client := testutil.NewFakeClient()
	from, to := aptos.AccountOne, aptos.AccountTwo

	tests := map[string]struct {
		builder *Builder
		want    string
	}{
		"fee payer":         {TransferAPT(from, to, 1).SequenceNumber(1).FeePayer(to), "sponsored.BuildFeePayerTransaction"},
		"secondary signers": {TransferAPT(from, to, 1).SequenceNumber(1).SecondarySigners(to), "aptos.SignMultiAgentTransaction"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, err := tt.builder.Build(context.Background(), client)
			require.ErrorContains(t, err, tt.want)
			_, err = tt.builder.BuildOffline(4, 1)
			require.ErrorContains(t, err, tt.want)
		})
	}

	_, err := TransferAPT(from, to, 1).SimulateFirst().Build(context.Background(), client)
	require.ErrorContains(t, err, "client.SimulateTransaction")
	_, err = TransferAPT(from, to, 1).Build(context.Background(), client)
	require.NoError(t, err)
}

func TestBuilder_Options_KeepsSigners(t *testing.T) {
	t.Parallel()
	config := &aptos.TransactionConfig{}
	for _, opt := range New().FeePayer(aptos.AccountTwo).SecondarySigners(aptos.AccountThree).Options() {
		opt(config)
	}
	require.NotNil(t, config.FeePayer)
	assert.Equal(t, aptos.AccountTwo, *config.FeePayer)
	assert.Equal(t, []aptos.AccountAddress{aptos.AccountThree}, config.SecondarySigners)
}
