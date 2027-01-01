package codegen

import (
	"encoding/json"
	"flag"
	"os"
	"testing"

	"github.com/aptos-labs/aptos-go-sdk/api"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var update = flag.Bool("update", false, "write the generated code of the example package")

// The example package is generated code that is compiled, and called by its own
// tests. Run `go test ./codegen -update` after changing the generator.
func TestGenerateModule_ExamplePackage(t *testing.T) {
	t.Parallel()
	const path = "internal/example/example.go"
	abi, err := os.ReadFile("testdata/example.json")
	require.NoError(t, err)
	var module api.MoveModule
	require.NoError(t, json.Unmarshal(abi, &module))

	generated, err := GenerateModule(&module, Options{
		GenerateStructs: true, GenerateEntryFunctions: true, GenerateViewFunctions: true,
	})
	require.NoError(t, err)

	if *update {
		require.NoError(t, os.WriteFile(path, generated.Code, 0o600))
	}
	expected, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, string(expected), string(generated.Code))
}

func TestSanitizePackageName_Keyword(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "map_", sanitizePackageName("map"))
}
