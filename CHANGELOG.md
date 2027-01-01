# Aptos Go SDK Changelog

All notable changes to the Aptos Go SDK will be captured in this file. This changelog is written by hand for now. It
adheres to the format set out by [Keep a Changelog](https://keepachangelog.com/en/1.0.0/).

# Unreleased

- [`Breaking`] [`Fix`] Correct the BCS variants of the signed integer `TypeTag`s to match the chain: `i8`, `i16`, `i32`, `i64`, `i128`, and `i256` are now 12 to 17 instead of 11 to 16, so e.g. `i64` was read as `i32` on-chain. 11 is the function type, which is not supported: decoding it is an error
- [`Breaking`] [`Security`] `crypto.Secp256k1PrivateKey.FromBytes` / `FromHex` reject zero and values of at least the curve order, which were silently reduced to another (or the zero) key
- [`Breaking`] [`Fix`] Integers that are out of range for their type are now an error, instead of wrapping around or panicking: negative or oversized `big.Int`s in `ConvertToU8` / `U16` / `U32` / `U64` (`-5` was encoded as `5`), and in BCS `U128` / `U256` / `I128` / `I256`
- [`Fix`] MultiEd25519 signed transactions no longer have a duplicate variant byte, which made them invalid
- [`Breaking`] [`Security`] `crypto.MultiEd25519PublicKey` and `MultiEd25519Signature` reject input of a wrong size (previously a panic) and thresholds that are 0 or above the number of keys
- [`Security`] Decoding a 42 byte `EntryFunction` with a huge argument count no longer crashes the process, and neither do deeply nested `TypeTag`s (limited to a depth of 128)
- [`Fix`] `ParseTypeTag` no longer panics on trailing whitespace, accepts whitespace around type arguments, and rejects malformed input such as `vector<u8><u64>`, `0x1::a::B<u8>C`, and identifiers that start with a digit
- [`Fix`] `ScriptArgument` with a wrong value or unknown variant, and `IndexerClient.GetProcessorStatus` for an unknown processor return an error instead of panicking or being ignored
- [`Fix`] `FungibleAssetTransferPayload` and `FungibleAssetClient.Transfer` no longer pass the metadata address, which `0x1::fungible_asset::transfer` does not take
- [`Fix`] `EntryFunctionFromAbi` / `EntryFunctionWithArgs` use the type arguments for generic parameters, instead of the types of the other parameters (or overflowing the stack)
- [`Fix`] `CompatibilityMode` encodes `Option<address>`, `Option<Object<T>>`, and nested options correctly, and rejects truncated or trailing bytes
- [`Fix`] `BuildTransactions` and the `BuildSignAndSubmitTransactions` functions return the `Id` of the payload, no longer skip a sequence number if a transaction could not be built, no longer block the producer if the account can't be fetched (every payload gets the error), and return an error for an unknown payload type
- [`Fix`] `Transactions`, `AccountTransactions`, `EventsByHandle`, and `EventsByCreationNumber` without a start and with a limit over 100 return the latest items, without duplicates or gaps. `BlockByHeight` and `BlockByVersion` return every transaction of a large block once
- [`Fix`] `SubmitTransaction` and `BatchSubmitTransaction` look up the hash if the outcome is ambiguous (connection error, 408, or 5xx), and return the new `UnknownSubmissionError` with the hash if the transaction isn't found
- [`Fix`] `PollForTransaction`, `PollForTransactions`, and `WaitForTransaction` respect `PollTimeout` while a request is in progress, return 4xx errors other than 404, 408, and 429 right away, and report the hash and last error on a timeout
- [`Breaking`] `WaitForTransaction`, `PollForTransaction`, and `PollForTransactions` return the new `TransactionFailedError`, with the hash and VM status, if a transaction was committed but failed, like the other Aptos SDKs. The single transaction functions still return the transaction too. Previously the error was nil, and `Success` had to be checked. `FundAccount` also returns an error if the funding transaction failed
- [`Fix`] Fix data races in the cached chain ID of `NodeClient` and in `SignedTransaction.Hash`

# v1.16.0 (12/29/2026)

- [`Feature`] Add FIPS 204 ML-DSA-44 (post-quantum) signature support to the v1 and v2 modules (#262)
  - `crypto.MlDsa44PrivateKey` / `MlDsa44PublicKey` / `MlDsa44Signature` / `MlDsa44Authenticator` (32-byte seed `ξ` private key, 1,312-byte public key, 2,420-byte signature) via `github.com/cloudflare/circl/sign/mldsa/mldsa44`, with hedged (randomized) signing by default, mutex-guarded key material, redacted `String()` / `GoString()` / `Format()`, and `MarshalJSON` / `GobEncode` refusal
  - `AnyPublicKey` variant 6 (`AnyPublicKeyVariantMlDsa44`) and `AnySignature` variant 5 (`AnySignatureVariantMlDsa44`), usable with `SingleSigner`, `MultiKey` / `MultiKeySigner` (candidate sorting by signature size and 64 KiB cap — up to 17 ML-DSA-44 signatures), multi-agent, fee-payer, and simulation authenticators (2,420 zero-byte dummy signature)
  - `NewMlDsa44Account`, `crypto.GenerateMlDsa44PrivateKey`, and `crypto.NewMlDsa44PrivateKeyFromSeed` for ML-DSA-44 SingleKey accounts
  - SLIP-0010 / BIP-44 mnemonic key derivation for ML-DSA-44 accounts: `NewMlDsa44AccountFromMnemonic`, `NewMlDsa44AccountFromDerivationPath`, `crypto.MlDsa44PrivateKeyFromDerivationPath`, `hd.DeriveMlDsa44PrivateKey`, `hd.IsValidMlDsa44HardenedPath`, `hd.Slip10MlDsa44Seed` (`"ML-DSA-44 seed"`), outputting 32-byte `ξ = k_d` on strict 5-segment hardened Aptos paths (`m/44'/637'/a'/c'/i'`)
  - AIP-80 formatting and parsing prefixes `ml-dsa-44-priv-` (`PrivateKeyVariantMlDsa44`), `ml-dsa-44-pub-` (`MlDsa44PublicKeyAIP80Prefix`), and `ml-dsa-44-sig-` (`MlDsa44SignatureAIP80Prefix`)
- [`Test`] Vendor the aptos-core shared ML-DSA-44 crypto and signed-transaction test vectors (single sender, fee payer, 2-of-2 ML-DSA-44 + Ed25519 MultiKey) and SLIP-0010 derivation vectors (#262)
- [`Test`] Recompile the `fungible_asset` example Move package for Aptos CLI 9.7.0 (#263)

# v1.15.1 (12/16/2026)

- [`Breaking`] [`Security`] Private keys (`crypto.Ed25519PrivateKey`, `Secp256k1PrivateKey`, `SlhDsaSha2128sPrivateKey`) now refuse `encoding/json` and `encoding/gob`: `MarshalJSON` / `GobEncode` return `crypto.ErrPrivateKeyNotSerializable` instead of writing the seed (e.g. `json.Marshal(aptos.NewEd25519Account())` printed the base64 Ed25519 seed via the exported `Account.Signer`, and gob wrote SLH-DSA seeds). Export keys deliberately with `ToAIP80` / `ToHex` / `Bytes`; BCS and AIP-80 are unchanged
- [`Security`] `MultiKey.Verify` now enforces the aptos-core rules (`0 < SignaturesRequired <= len(PubKeys) <= 32`, at least one signature, set bits == signatures >= `SignaturesRequired`, highest set bit < `len(PubKeys)`); a `MultiKey` with `SignaturesRequired` 0 previously verified an empty signature as valid
- [`Breaking`] `crypto.MultiKeySigner` now signs with exactly `SignaturesRequired` of the held keys (non-SLH-DSA keys first, since SLH-DSA-SHA2-128s signatures are 7,856 bytes, then by index) instead of every held key; `SimulationAuthenticator` uses the same keys. `NewMultiKeySigner` rejects signers whose authenticator alone would exceed 64 KiB (e.g. 9+ required SLH-DSA keys) with `crypto.ErrTransactionTooLarge`
- [`Fix`] MultiKey signatures built by `MultiKeySigner` now size the bitmap to `ceil(numKeys/8)` bytes like aptos-core and v2 (previously only up to the highest signing index, so encodings differed for MultiKeys with more than 8 keys); new `crypto.NewMultiKeySignatureWithNumKeys` and `crypto.NewMultiKeyBitmap`. `NewMultiKeySignature` is unchanged and decoding still accepts any valid bitmap length
- [`Feature`] Signed transactions over the 64 KiB node limit are rejected with `ErrTransactionTooLarge` (`MaxTransactionSizeBytes` = 65,536) by `RawTransaction.SignedTransaction` / `SignedTransactionWithAuthenticator`, `NodeClient.SubmitTransaction` / `BatchSubmitTransaction`, and the new `SignedTransaction.CheckSize`
- [`Fix`] Serializing a zero-value or partially built `SingleKeyAuthenticator`, `MultiKeyAuthenticator`, `MultiKey` / `MultiKeySignature` with a nil entry, or `AnyPublicKey` / `AnySignature` with no inner key now returns a BCS error instead of panicking
- [`Security`] `SlhDsaSha2128sPrivateKey` now guards its key material with a mutex (like v2), so `Clear` / `FromBytes` are race-free against `SignMessage` / `Bytes` / `PublicKey`
- [`Fix`] Standardize `DefaultMaxGasAmount` from 1,000,000 to 2,000,000 gas units to match v2 and the TypeScript/Rust SDKs
- [`Fix`] A zero-value or nil `crypto.MultiKeySigner` (not built with `NewMultiKeySigner`) now returns an error from `Sign` / `SignMessage` and nil from `SimulationAuthenticator` / `AuthKey` / `PubKey`, instead of producing an authenticator with no public key and an all-zero address
- [`Feature`] Add SLH-DSA-SHA2-128s (post-quantum, AIP-137) signature support to the v1 module, modeled on aptos-ts-sdk#802 and aligned with aptos-ts-sdk#1000 and aptos-ts-sdk#1003, and align v2 to match
  - `crypto.SlhDsaSha2128sPrivateKey` / `SlhDsaSha2128sPublicKey` / `SlhDsaSha2128sSignature` (48-byte seed-triple private key, 32-byte public key, 7,856-byte signature) via `github.com/cloudflare/circl/sign/slhdsa`, with deterministic signing
  - `AnyPublicKey` variant 5 and `AnySignature` variant 4, usable with `SingleSigner`, `MultiKey`, multi-agent and fee-payer authenticators; address derived as the SingleKey auth key (including via `AuthenticationKey.FromPublicKey`)
  - `NewSlhDsaSha2128sAccount` for random SLH-DSA-SHA2-128s SingleKey accounts
  - SLIP-0010/BIP-44 mnemonic key derivation for SLH-DSA-SHA2-128s post-quantum accounts: `NewSlhDsaSha2128sAccountFromMnemonic`, `NewSlhDsaSha2128sAccountFromDerivationPath`, `crypto.SlhDsaSha2128sPrivateKeyFromDerivationPath`, `hd.DeriveSlhDsaSha2128sPrivateKey`, `hd.IsValidSlhDsaHardenedPath`, `hd.Slip10SlhDsaSha2128sSeed` (`"SLH-DSA-SHA2-128s seed"`), and strict 5-segment hardened Aptos path validation (`m/44'/637'/a'/c'/i'`)
  - AIP-80 private-key format `slh-dsa-sha2-128s-priv-0x...` (`PrivateKeyVariantSlhDsaSha2128s`) in both v1 and v2
- [`Fix`] Fix `MultiKeyBitmap.ContainsKey` so set bits other than bit 7 of each byte are reported correctly, harden `MultiKey.Verify` against out-of-bounds/mismatched bitmaps, and validate `MultiKey`/`MultiKeySignature`/`MultiKeyBitmap` BCS lengths in v1 and v2
- [`Security`] BCS `ReadBytes` now checks the declared length against the remaining input before allocating (a 6-byte payload could previously force a 4 GB allocation); new `Deserializer.ReadBoundedBytes`, used for exact-length SLH-DSA public key / signature decoding
- [`Breaking`] BCS `Uleb128` now rejects non-canonical encodings (e.g. `a0 00`) and encodings longer than 5 bytes, matching the on-chain BCS decoder
- [`Fix`] Uninitialized (zero-value or cleared) keys no longer yield a bogus authentication key / address: `AuthenticationKey.FromPublicKey` and `AuthKey()` return the all-zero key instead of e.g. `sha3_256(0x02)`, `AnyPublicKey.Bytes()` returns nil on serialization failure, `NewAccountFromSigner` rejects such keys, and new `crypto.DeriveAuthenticationKey` returns an error for them
- [`Docs`] Consolidate `CLAUDE.md` into `AGENTS.md`, now the single source of agent guidance for v1 and v2, and remove `CLAUDE.md`
- [`Security`] `Ed25519PrivateKey` and `SlhDsaSha2128sPrivateKey` now implement `GoString` / `fmt.Formatter`, so every formatting verb (including `%#v`) prints the redacted form instead of the seed bytes
- [`Security`] SLH-DSA-SHA2-128s private keys wipe transient secret-key copies (`MarshalBinary` output, parsed hex buffers) after use
- [`Breaking`] `SingleSigner` no longer silently labels unknown signer types as Ed25519: the key variant is taken from the SDK private key type or, for custom `MessageSigner`s, from their `VerifyingKey` type (Ed25519 / Secp256k1 / SLH-DSA); otherwise `SignMessage` / `Sign` return an error, `PubKey` returns nil, `SimulationAuthenticator` returns nil, and `SignatureVariant` / `EmptySignature` panic (matching v2)
- [`Docs`] Document that SLH-DSA-SHA2-128s signing is slow (hundreds of milliseconds to seconds) and gated by on-chain feature flag 107; add MultiKey, tampered-signature, `AnySignature` golden-prefix and malformed-length SLH-DSA tests
- [`Security`] BCS `DeserializeSequence` / `DeserializeSequenceWithFunction` no longer pre-allocate the untrusted declared element count (a 13-byte payload declaring 0xFFFFFFFF elements crashed the process with an out-of-memory fatal error); `ReadFixedBytes` checks the remaining input before allocating
- [`Docs`] Document the `Signer.AuthKey` / `NewAccountFromSigner` trust model: custom `Signer` implementations are trusted to return their own authentication key (not cross-checked against `PubKey()`)
- [`Fix`] `SignedTransaction.Verify` checked multi-agent and fee-payer transactions against the plain `RawTransaction` message and always failed; it now uses the `RawTransactionWithData` message and, like aptos-core, accepts sender / secondary signatures over either the fee payer or the zero address
- [`Feature`] `NewMultiAgentRawTransactionWithData` / `NewFeePayerRawTransactionWithData` build multi-agent and sponsored transactions without a node
- [`Feature`] `crypto.MultiKeySigner` / `crypto.NewMultiKeySigner` sign for MultiKey accounts (e.g. 2-of-2 Ed25519 + SLH-DSA-SHA2-128s) and work with `NewAccountFromSigner`
- [`Test`] Add the aptos-core shared SLH-DSA-SHA2-128s signed-transaction vectors (single sender, fee payer, 2-of-2 Ed25519 + SLH-DSA MultiKey), checked byte-for-byte through the public API
- [`Security`] Upgrade `golang.org/x/crypto` v0.57.0 → v0.59.0
- [`Dependency`] Add `github.com/cloudflare/circl` v1.6.5 (for SLH-DSA-SHA2-128s)
- [`Dependency`] Upgrade `github.com/cucumber/gherkin/go/v42` v42.0.0 → v42.0.1 and `github.com/cucumber/messages/go/v34` v34.2.0 → v34.2.1
- [`Dependency`] Upgrade `github.com/spf13/pflag` v1.0.10 → v1.1.0, `github.com/hashicorp/go-uuid` v1.0.2 → v1.0.4, `go.yaml.in/yaml/v3` v3.0.5 → v3.0.6, and `golang.org/x/sys` v0.50.0

# v1.14.0 (9/18/2026)

- [`Feature`] Add BIP-39 mnemonic and BIP-44 derivation path support for Ed25519 accounts
  - `NewEd25519AccountFromMnemonic` and `NewEd25519AccountFromDerivationPath` for wallet import
  - `crypto.ValidateMnemonic`, `crypto.DefaultDerivationPath`, and `crypto.Ed25519PrivateKeyFromDerivationPath`
  - SLIP-0010 hardened derivation on the standard Aptos path `m/44'/637'/0'/0'/0'`
- [`Fix`] Fix 32-bit overflow in `IntToU32` — values above `math.MaxInt32` now return an error instead of wrapping on 32-bit systems
- [`Fix`] Fix BCS deserializer uleb128 length conversion to safely reject values that overflow `int` on 32-bit systems
- [`Security`] Upgrade Go toolchain from go1.24.2 to go1.27.1 (Go 1.24 and 1.25 are EOL)
- [`Security`] Upgrade `golang.org/x/crypto` v0.46.0 → v0.57.0
- [`Security`] Upgrade `github.com/decred/dcrd/dcrec/secp256k1/v4` v4.4.0 → v4.4.1
- [`Dependency`] Upgrade `filippo.io/edwards25519` v1.1.1 → v1.2.0
- [`Dependency`] Upgrade `github.com/hasura/go-graphql-client` v0.15.1 → v0.16.0
- [`Dependency`] Upgrade `github.com/stretchr/testify` v1.11.1 → v1.12.1
- [`Dependency`] Upgrade `github.com/cucumber/godog` v0.15.1 → v0.16.0
- [`Dependency`] Upgrade `github.com/coder/websocket` v1.8.14 → v1.8.15
- [`Dependency`] Upgrade `golang.org/x/sys` v0.39.0 → v0.45.0
- [`Breaking`] Minimum required Go version bumped from 1.24 to 1.26

# v1.13.0 (5/5/2026)

- [`Fix`] Fix deserialization of extra transaction config
- [`Fix`] Add bounds checks to `ConvertToU128`/`U256`/`I128`/`I256` — oversized or negative values now return an error instead of silently passing through
- [`Fix`] Fix `AccountTransactions` pagination underflow at sequence 0 — no longer panics or returns incorrect results at the first page boundary
- [`Fix`] Improve type tag parse error messages to include the bad input string
- [`Docs`] Add AGENTS.md with Cursor Cloud development instructions

# v1.12.1 (3/18/2026)

- [`Fix`] properly closing client responses on errors
- [`Fix`] Increase default max gas amount by 10x from 100,000 to 1,000,000 (0.01 APT)
- [`Fix`] Always use default transport, and reuse it

# v1.12.0 (2/25/2026)

- [`Refactor`] Simplify type conversion logic by removing CompatibilityMode option handling in ConvertToVectorU8
- [`Fix`] Change string to vector<u8> conversion behavior - strings are now consistently treated as UTF-8 bytes instead
  of hex strings
- [`Fix`] Add nil bytes validation to prevent converting nil bytes to vector<u8>
- [`Fix`] Improve compatibility mode serialization for nested option and string types
- [`Fix`] Fix logic issue in batch submit transactions
- [`Fix`] Ensure addresses are zero'd out before being parsed
- [`Test`] Enhance type conversion tests for option and vector types with nested structures
- [`Security`] Upgrade crypto library and graphql client libraries
- [`Security`][`Breaking`] Private key `String()` methods now return redacted output to prevent accidental logging; use
  `ToAIP80()` or `ToHex()` when explicit key access is needed
- [`Security`] Add `Clear()` methods to `Ed25519PrivateKey` and `Secp256k1PrivateKey` for zeroing key material from
  memory
- [`Security`] Add explicit TLS 1.2 minimum version configuration to HTTP client
- [`Security`] Add mutex protection for thread-safe header access in `NodeClient`
- [`Security`] Limit HTTP error response body reads to prevent memory exhaustion from malicious servers
- [`Fix`] Fix `MultiEd25519PublicKey.Verify()` to properly use bitmap for signature verification; add `BitmapIndices()`
  helper method
- [`Fix`] Replace `println` with `slog.Warn` for AIP-80 compliance warnings in private key parsing
- [`Fix`] Update `GetCoinBalances` to use `current_fungible_asset_balances` indexer query instead of removed
  `current_coin_balances`

# v1.11.0 (9/26/2025)

- Refactor address internal packages to be more clear
- [`Feature`] Add AccountAddress.StringShort() for short string representation.
- Upgrade dependencies

# v1.10.0 (6/20/2025)

- [`Feature`] Add orderless transaction support

# v1.9.0 (6/8/2025)

- [`Breaking`] Change how plain text arguments are parsed from inputs. All inputs now have to be []any and will work
  nested properly.
- [`Feature`] Add `CompatibilityMode` to `ConvertArg` so that it can be used to convert arguments similar to the
  original TS SDK.

# v1.8.0 (6/3/2025)

- [`Feature`] Added `EventsByCreationNumber` API to fetch events by creation number for a given account
- [`Fix`] Not set nil `start` argument for `EventsByHandle` to 0 to allow fetching latest events

# v1.7.0 (4/25/2025)

- [`Feature`] Added `String()` method to `Ed25519PrivateKey` and `Secp256k1PrivateKey` which exports the private key in
  the AIP-80 format
- [`Fix`] Add missing `Version` field to Event struct
- [`Deps`] Update dependencies including go crypto for security purposes
- [`Fix`] Add `MarshalJSON` support for `HexBytes` to match custom `UnmarshalJSON` logic

# v1.6.2 (3/28/2025)

- Limit generics to max 255 in types
- [`Fix`] Add coverage and fix broken view calls in FungibleAssetClient

# v1.6.1 (3/27/2025)

- [`Refactor`] Remove unnecessary atomic swap in submit transactions
- [`Fix`] Enable users to simulate gas fee payer and multi agent transactions

# v1.6.0 (3/24/2025)

- [`Feature`] Add the ability for ABI simple type conversion of entry function arguments with both remote and local ABI
- Add ability to simulate for any transaction including multi-agent and fee payer
- [`Fix`] Ensure proper cleanup of response body on read error to prevent potential memory leak.
- [`Fix`] Fixes possible conflicts between signatures of multiple goroutines
- [`Breaking`] Change ExpirationSeconds from int64 to uint64
- [`Fix`] Fix a self calling function in the client
- [`Fix`/`Breaking`] Fix fungible asset API calls that didn't return a value
- [`Fix`] Fix errors from failed transactions in concurrent submission
- [`Fix`] Fix AptosRpcClient, AptosFaucetClient, AptosIndexerClient interfaces to be enforced on concrete types properly
- [`Fix`] A few error case fixes and lint updates

# v1.5.0 (2/10/2025)

- [`Fix`] Make NodeClient match AptosRpcClient interface
- [`Dependency`] Update `golang.org/x/crypto` to `v0.32.0`
- [`Dependency`] Update `github.com/hasura/go-graphql-client` to `v0.13.1`
- [`Fix`] Make NodeClient satisfy AptosRpcClient interface
- [`Breaking`] Change Account signer input to use Address instead of AuthKey, authkey comes from the private key

# v1.4.1 (01/02/2025)

- [`Fix`] Non struct events, will have a field named `__any_data__` that contains the actual data of the struct

# v1.4.0 (12/09/2024)

- [`Breaking`] SignedTransaction can only contain `RawTransaction`. Note, this is technically breaking, but should not
  change any user behavior or code.
- [`Fix`] SignedTransaction deserialization will properly initialized `nil` fields before deserializing.

# v1.3.0 (11/25/2024)

- Add AIP-80 support for Ed25519 and Secp256k1 private keys
- Add support for optional ledger version in FA functions and APT balance
- [`Breaking`] Change from the `go-ethereum/crypto` to `decred/dcrd` for secp256k1 signing
- [`Breaking`] Add checks for malleability to prevent duplicate secp256k1 signatures in verification and to ensure
  correct on-chain behavior
- Adds functionality to recover public keys from secp256k1 signatures

# v1.2.0 (11/15/2024)

- [`Fix`][`Breaking`] Fix MultiKey implementation to be more consistent with the rest of the SDKs
- Add BCS support for optional values

# v1.1.0 (11/07/2024)

- Add icon uri and project uri to FA client, reduce duplicated code
- Add better error messages around script argument parsing
- Add example for scripts with FA

# v1.0.0 (10/28/2024)

- [`Fix`] Paginate transactions properly if no given start version
- Add account transactions API

# v0.7.0 (8/19/2024)

- [`Fix`] Parse GenesisTransaction properly
- [`Fix`] Ensure if no block transactions are requested, it doesn't fail to fetch a block
- [`Doc`] Fix comment from milliseconds to microseconds
- [`Fix`] Fix GUID parsing for events
- Use ed25519-consensus to ensure signatures are verified in a ZIP215 compatible way
- [`Fix`] Fix MultiKey signature verification and building to work with any keys

# v0.6.0 (6/28/2024)

- [`Breaking`] Change type from Transaction to CommittedTransaction for cases that it's known they're committed
- [`Fix`] Fix secp256k1 signing and verification to be correctly used
- [`Fix`] Fix supply view function for FungibleAssetClient
- [`Breaking`] Rearrange Concurrency and add new types to carry between steps
- [`Fix`] Fix some of the API types that didn't match on-chain representations
- Add Go doc for most functions and types in the codebase
- Add tons more testing
- [`Breaking`] Change ToAnyPublicKey to have an error in the output
- [`Fix`] Properly parse DeleteResourse write sets
- Add batch transaction submit API
- Add ability to set an API bearer key and other arbitrary headers
- Upgrade concurrent APIs to top level
- Add example for comparing concurrent and non-concurrent APIs
- Add BlockEpilogueTransaction support
- [`Breaking`] Make Secp256k1Signature fixed length
- Change signers to have simulation authenticators by default

# v0.5.0 (6/21/2024)

- [`Fix`] Fix sponsored transactions, and add example for sponsored transactions
- Add examples to CI
- Add node health check API to client

# v0.4.1 (6/18/2024)

- [`Fix`] Make examples more portable / not rely on internal packages

# v0.4.0 (6/17/2024)

- [`Fix`] Fix all unhandled errors using ineffassign to find them
- [`Doc`] Add examples and documentation in Go doc comments
- [`Breaking change`] Make SignedTransaction.Hash() output string to be consistent with other representations
- Add more functions available from under util
- Add CoinBatchTransferPayload for sending multiple amounts to multiple addresses
- [`Fix`] Block APIs will now pull the rest of the transactions for the block automatically
- [`Fix`] Fix bytecode JSON parsing in transaction parsing
- Add concurrent APIs, and a transaction handler for a single account
- Add SimulateTransaction API for single-key authenticated transactions

# v0.2.0 (6/10/2024)

- [`Breaking`] Some refactoring of names to be proper camel casing
- [`Fix`] fixed bug with transactions listing
- Refactored all pieces into new packages, this may break previous users
- [`Fix`] Misspelling of expiration time
- Added documentation for many functions and structs
- Added all remaining Type tags
- [`Fix`] Improved type tag parsing and printing for all types, including vector
- [`Fix`] Fixed bug in deserializing bool
- Added significantly more test coverage, including for scripts
- Add block APIs
- Add private key imports, and authentication key
- Add signed transaction hashes
- [`Fix`] Private key imports without public key
- [`Breaking`] Change to structured types over `map[string]any` when possible on outputs
- [`Breaking`] Add types for signatures rather than raw bytes
- [`Fix`] Fix localhost faucet endpoint
- Re-export types from internal account file to external account file
- Add more crypto support for MultiEd25519 and single sender
- [`Breaking`] Change ledgerVersion arg to an uint64 to be more accurate to the possible inputs
- Add single serialize functions to simplify duplicated code
- [`Breaking`] Several transaction authenticator and authenticator types were changed on transaction submission
- Add TransactionSigner
- Fix FungibleAssetClient
- Add predetermined payloads
- Add support for deploying code
- Add support for on-chain multi-sig with an example
- Fix secp256k1 signing, and multikey signing

# v0.1.0 (5/7/2024)

- Ed25519 support
- Ed25519 transaction support
- View function support
- Resource lookup support (via JSON and possibly BCS)
- Transaction lookup by hash and by version
- Faucet support
- BCS support
- Some object address derivation support
- Resource account address derivation support
