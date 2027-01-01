// Package codegen provides code generation utilities for generating type-safe Go bindings
// from Move module ABIs.
//
// The code generator can produce:
//   - Go structs from Move structs
//   - Type-safe entry function wrappers
//   - View function helpers
//
// # Usage
//
// ABIs can be fetched from an Aptos node or loaded from local JSON files:
//
//	// From chain, with the v1 client (github.com/aptos-labs/aptos-go-sdk)
//	client, _ := aptosv1.NewClient(aptosv1.DevnetConfig)
//	module, _ := client.AccountModule(aptosv1.AccountOne, "coin")
//	code, _ := codegen.GenerateModule(module.Abi, codegen.Options{PackageName: "coin"})
//
//	// From local file
//	data, _ := os.ReadFile("coin_abi.json")
//	var module api.MoveModule
//	json.Unmarshal(data, &module)
//	code, _ := codegen.GenerateModule(&module, codegen.Options{PackageName: "coin"})
//
// # Generated code
//
// Entry function wrappers return an [aptos.EntryFunctionPayload], and view
// functions decode the result to Go types. Structs and generic types are any: pass
// an [aptos.RawArg] to an entry function, and decode the JSON value of a result.
// Options are pointers, and nil is None.
//
// [aptos.EntryFunctionPayload]: https://pkg.go.dev/github.com/aptos-labs/aptos-go-sdk/v2#EntryFunctionPayload
// [aptos.RawArg]: https://pkg.go.dev/github.com/aptos-labs/aptos-go-sdk/v2#RawArg
package codegen
