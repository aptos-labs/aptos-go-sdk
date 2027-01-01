# Aptos Go SDK v2 Changelog

All notable changes to the Aptos Go SDK v2 will be captured in this file. This changelog is written by hand for now. It
adheres to the format set out by [Keep a Changelog](https://keepachangelog.com/en/1.0.0/).

# Unreleased

- [`Breaking`] [`Fix`] Correct the BCS variants of the signed integer `TypeTag`s to match the chain: `i8`, `i16`, `i32`, `i64`, `i128`, and `i256` are now 12 to 17 instead of 11 to 16, so e.g. `i64` was read as `i32` on-chain. 11 is the function type, which is not supported: decoding it is an error
- [`Breaking`] [`Security`] `Secp256k1PrivateKey` rejects zero and values of at least the curve order, which were silently reduced to another (or the zero) key
- [`Breaking`] [`Security`] `MultiEd25519PublicKey` and `MultiEd25519Signature` reject input of a wrong size and invalid thresholds, and verification requires every signature to be valid and to match the bitmap, like on-chain
- [`Breaking`] [`Fix`] BCS `u128` / `u256` / `i128` / `i256` values that are out of range are now an error, instead of wrapping around or panicking
- [`Security`] Decoding deeply nested `TypeTag`s no longer overflows the stack (limited to a depth of 128)
- [`Fix`] `ParseTypeTag` no longer panics on trailing whitespace, accepts whitespace around type arguments, and rejects malformed input such as `vector<u8><u64>`, `0x1::a::B<u8>C`, and identifiers that start with a digit
- [`Fix`] `WithReplayProtectionNonce` no longer changes a `TransactionInnerPayload` of the caller, which made the next transaction built from it reuse the nonce. The option now replaces a nonce that the payload already has
- [`Fix`] Script arguments support `U128Arg`, `U256Arg`, and already serialized arguments (`RawArg`, variant 9), and decoding them no longer fails. A nil `*AccountAddress` is an error instead of a panic
- [`Breaking`] [`Fix`] Options that used to be silently ignored are now honoured or an error: `SignAndSubmitTransaction` simulates first `WithSimulation` and does not submit if that fails, and returns an error for `WithFeePayer` and `WithSecondarySigners`, which need more signatures. `BuildTransaction` returns an error for `WithSimulation`. `transaction.Builder` returns an error from `Build` and `BuildOffline` after `FeePayer`, `SecondarySigners`, or `SimulateFirst`, and includes them in `Options`
- [`Fix`] `SubmitTransaction` and `BatchSubmitTransaction` look up the hash if the outcome is ambiguous (connection error, 408, 5xx, or any error after a retry of one of these), and return the new `UnknownSubmissionError` with the hash if the transaction isn't found. A retried submission no longer fails with `SEQUENCE_NUMBER_TOO_OLD` if the first attempt was accepted
- [`Fix`] `Fund` is no longer retried after a connection error or 5xx, which could mint more than once. 429s still are
- [`Fix`] `WaitForTransaction` retries 408, 429, 5xx, and connection errors until the timeout, which now also bounds requests and sleeps, and reports the hash and last error
- [`Breaking`] `WaitForTransaction` returns a `TransactionError` (matching `ErrTransactionFailed`) if the transaction was committed but failed, like the other Aptos SDKs. The transaction is still returned too. Previously the error was nil, and `Success` had to be checked. `Fund` also returns an error if the funding transaction failed, and so does `testutil.FakeClient` for a failed transaction
- [`Fix`] `View` sends `[]byte` and byte array arguments as hex instead of base64, and supports `Option`, `U128Arg`, `U256Arg`, `I128Arg`, and `I256Arg`
- [`Fix`] `TransactionsIter` ends after the latest transaction, instead of with an error
- [`Fix`] `BatchSubmitTransaction` no longer fails to decode failures with a `vm_error_code`. The code is in the new `VMErrorCode` of `BatchSubmitFailure.Error` and `APIError`, `BatchSubmitFailure.Error.VMStatus` is deprecated
- [`Fix`] Fix a data race in the cached chain ID of the client
- [`Fix`] `ans`: names can be resolved again, the node rejected the subdomain argument of every query. `Resolve` and `GetNameInfo` return an error if the expiration can't be queried, instead of assuming 100 years: the router still returns the address of some expired names. `IsAvailable` asks the router, so that registered names without an address aren't reported as available
- [`Breaking`] [`Fix`] `codegen` generates code that compiles. Entry functions return an `*aptos.EntryFunctionPayload`, and view functions take a context and decode the results to the declared types. Signed integers, `u256`, options, and nested vectors are supported
- [`Feature`] Entry function arguments can be slices of any supported argument type, such as `[]uint64` or `[]string`
- [`Feature`] Add FIPS 204 ML-DSA-44 (post-quantum) accounts and crypto types publicly in v2 (#262)
  - Public crypto re-exports in `aptos`: `MlDsa44PrivateKey`, `MlDsa44PublicKey`, `MlDsa44Signature`, `MlDsa44Authenticator`, `GenerateMlDsa44PrivateKey`, `NewMlDsa44PrivateKeyFromSeed`, `MlDsa44PrivateKeyFromDerivationPath`, `NewMlDsa44SingleSigner`, `AnyPublicKeyVariantMlDsa44` (variant 6), `AnySignatureVariantMlDsa44` (variant 5), `PrivateKeyVariantMlDsa44`, and `MlDsa44*` size / AIP-80 prefix constants (32-byte seed `ξ` private key, 1,312-byte public key, 2,420-byte hedged signature)
  - `account.NewMlDsa44`, `account.FromMlDsa44PrivateKey`, `account.FromMlDsa44Mnemonic`, `account.FromMlDsa44DerivationPath` (SLIP-0010 with `"ML-DSA-44 seed"` outputting 32-byte `ξ = k_d` on strict hardened Aptos paths `m/44'/637'/a'/c'/i'`), and ML-DSA-44 support in `account.FromAIP80` (`ml-dsa-44-priv-0x...`) and `account.FromPrivateKeyHex`
  - Full `SingleSigner`, `MultiKey` / `MultiKeySigner` (candidate sorting by signature size and 64 KiB cap — up to 17 ML-DSA-44 signatures), multi-agent, fee-payer, BCS offline parsing, and simulation (2,420 zero-byte dummy signature) support
- [`Test`] Vendor the aptos-core shared ML-DSA-44 crypto and signed-transaction test vectors (single sender, fee payer, 2-of-2 ML-DSA-44 + Ed25519 MultiKey) and SLIP-0010 derivation vectors (#262)

# v2.4.1 (12/16/2026)

- [`Fix`] Retract `v2.4.0` in `v2/go.mod` (`v2.4.0` was tagged before the v2 release prep commit)
- [`Breaking`] [`Security`] Private keys (`Ed25519PrivateKey`, `Secp256k1PrivateKey`, `Secp256r1PrivateKey`, `SlhDsaPrivateKey`) now refuse `encoding/json` and `encoding/gob`: `MarshalJSON` / `GobEncode` return `aptos.ErrPrivateKeyNotSerializable` instead of writing the seed (e.g. `json.Marshal(edKey)` printed the base64 Ed25519 seed, and gob wrote SLH-DSA seeds). Export keys deliberately with `ToAIP80` / `ToHex` / `Bytes`; BCS and AIP-80 are unchanged
- [`Security`] `MultiKey.Verify` now enforces the aptos-core rules (`0 < SignaturesRequired <= len(PubKeys) <= 32`, at least one signature, set bits == signatures >= `SignaturesRequired`, highest set bit < `len(PubKeys)`); a `MultiKey` with `SignaturesRequired` 0 previously verified an empty signature as valid
- [`Breaking`] `MultiKeySigner` now signs with exactly `SignaturesRequired` of the held keys (non-SLH-DSA keys first, since SLH-DSA-SHA2-128s signatures are 7,856 bytes, then by index) instead of every held key; `SimulationAuthenticator` uses the same keys. `NewMultiKeySigner` rejects signers whose authenticator alone would exceed 64 KiB (e.g. 9+ required SLH-DSA keys) with `aptos.ErrTransactionTooLarge`
- [`Feature`] Signed transactions over the 64 KiB node limit are rejected with `aptos.ErrTransactionTooLarge` (`aptos.MaxTransactionSizeBytes` = 65,536) by `SignTransaction`, `NewSingleSenderSignedTransaction` / `NewMultiAgentSignedTransaction` / `NewFeePayerSignedTransaction`, `Client.SubmitTransaction` / `BatchSubmitTransaction`, and the new `SignedTransaction.CheckSize`
- [`Fix`] `SingleSigner` no longer caches its public / authentication key: wrapping an uninitialized key, calling `AuthKey()` (all zeros) and then loading the key with `FromBytes` kept returning the zero key, and the cached key also survived `Clear()`
- [`Fix`] Serializing a zero-value or partially built `SingleKeyAuthenticator`, `MultiKeyAuthenticator`, `MultiKey` / `MultiKeySignature` with a nil entry, or `AnyPublicKey` / `AnySignature` with no inner key now returns a BCS error instead of panicking
- [`Feature`] Export `DefaultMaxGasAmount` (`2_000_000`) and use it across `BuildTransaction`, `transaction.Builder.BuildOffline`, and `testutil` helpers
- [`Fix`] A zero-value or nil `MultiKeySigner` (not built with `NewMultiKeySigner`) now returns an error from `Sign` / `SignMessage` and nil from `SimulationAuthenticator` / `AuthKey` / `PubKey`, instead of producing an authenticator with no public key and an all-zero address
- [`Feature`] Expose SLH-DSA-SHA2-128s (post-quantum, AIP-137) accounts and crypto types publicly in v2, aligned with aptos-ts-sdk#1000 and aptos-ts-sdk#1003
  - Public crypto re-exports in `aptos`: `SlhDsaPrivateKey`, `SlhDsaPublicKey`, `SlhDsaSignature`, `SlhDsaAuthenticator` (and `SlhDsaSha2128s*` aliases), `GenerateSlhDsaPrivateKey`, `GenerateSlhDsaSha2128sPrivateKey`, `SlhDsaPrivateKeyFromDerivationPath`, `SlhDsaSha2128sPrivateKeyFromDerivationPath`, `NewSlhDsaSingleSigner`, and `AnyPublicKeyVariant*` / `AnySignatureVariant*` / `PrivateKeyVariant*` constants
  - `account.NewSlhDsaSha2128s`, `account.FromSlhDsaSha2128sPrivateKey`, `account.FromSlhDsaSha2128sMnemonic`, `account.FromSlhDsaSha2128sDerivationPath` (SLIP-0010 with `"SLH-DSA-SHA2-128s seed"` and strict hardened Aptos paths `m/44'/637'/a'/c'/i'`), and SLH-DSA-SHA2-128s support in `account.FromAIP80` (`slh-dsa-sha2-128s-priv-0x...`) and `account.FromPrivateKeyHex`
- [`Breaking`] Align internal SLH-DSA-SHA2-128s private key serialization to 48-byte seed triples (`SK.seed || SK.prf || PK.seed`, still accepting 64-byte full FIPS 205 secret keys on import) and AIP-80 prefix to `slh-dsa-sha2-128s-priv-` (previously 64-byte keys and `slhdsa-priv-` in `v2/internal/crypto`), and route `AuthenticationKey.FromPublicKey` through `AnyPublicKey` for SLH-DSA public keys
- [`Breaking`] BCS `Uleb128` now rejects non-canonical encodings (e.g. `a0 00`), matching the on-chain BCS decoder; SLH-DSA public keys and signatures are decoded with exact-length bounded reads
- [`Fix`] Uninitialized (zero-value or cleared) keys no longer yield an address: `account.FromSigner` rejects them, and new `aptos.DeriveAuthenticationKey` returns an error for them (`AuthKey()` still returns the all-zero key, now consistently with v1)
- [`Security`] `Ed25519PrivateKey` and `SlhDsaPrivateKey` now implement `GoString` / `fmt.Formatter`, so every formatting verb (including `%#v`) prints the redacted form instead of the seed bytes
- [`Security`] `SlhDsaPrivateKey` now guards its key material with a mutex (like `Ed25519PrivateKey`), so `Clear` / `FromBytes` are race-free against `SignMessage` / `Bytes`, and wipes transient secret-key copies after use
- [`Docs`] Document that SLH-DSA-SHA2-128s signing is slow (hundreds of milliseconds to seconds) and gated by on-chain feature flag 107; add MultiKey, tampered-signature, `AnySignature` golden-prefix and malformed-length SLH-DSA tests
- [`Security`] BCS `DeserializeSequence` / `DeserializeSequenceFunc` and reflection `Unmarshal` of slices no longer pre-allocate the untrusted declared element count (a 13-byte payload declaring 0xFFFFFFFF elements crashed the process with an out-of-memory fatal error)
- [`Docs`] Document the `Signer.AuthKey` / `account.FromSigner` trust model: custom `Signer` implementations are trusted to return their own authentication key (not cross-checked against `PubKey()`)
- [`Fix`] `MultiKeySignature` bitmaps now BCS-encode as `aptos_bitvec::BitVec` (a plain `Vec<u8>`); v2 previously prefixed a `u16` bit count, so MultiKey authenticators could not be decoded on chain
- [`Fix`] `transaction.TransferAPT` / `TransferCoins` passed the recipient as `[]byte`, which encodes as a 33-byte `vector<u8>` instead of a 32-byte `address` argument
- [`Feature`] `transaction.Builder.BuildOffline(chainID, expirationTimestampSecs)` builds a `RawTransaction` without contacting a node (offline / cold signing)
- [`Feature`] `MultiKeySigner` / `NewMultiKeySigner` sign for MultiKey accounts (e.g. 2-of-2 Ed25519 + SLH-DSA-SHA2-128s) and work with `account.FromSigner`; re-export `ToAnyPublicKey`, `NewMultiKeySignature` and `IndexedAnySignature` so MultiKey keys and signatures can be built through the public API
- [`Feature`] Public BCS byte API for offline signing: `(*SignedTransaction).Bytes` / `aptos.SignedTransactionFromBytes`, `(*RawTransaction).Bytes` / `aptos.RawTransactionFromBytes`, `(*AccountAuthenticator).Bytes` / `aptos.AccountAuthenticatorFromBytes`, and `Bytes` / `MultiAgentTransactionFromBytes` / `FeePayerTransactionFromBytes` for `RawTransactionWithData` bodies. Parsers are strict: they reject trailing bytes and non-canonical encodings (`aptos.ErrNonCanonicalBCS`), so parsed transactions re-encode (and hash) to exactly the input. Parsed `SignedTransaction`s can be submitted with `Client.SubmitTransaction`
- [`Security`] Transaction deserialization (entry-function / script type arguments and arguments, multi-agent / fee-payer secondary signers) now uses the bounded sequence decoders; a small transaction declaring 0xFFFFFFFF type arguments previously crashed the process with an out-of-memory fatal error
- [`Fix`] Serializing a `SignedTransaction`, `MultiAgentTransaction` or `FeePayerTransaction` with a nil raw transaction, or an `AccountAuthenticator` with a nil inner authenticator, now returns an error instead of panicking
- [`Test`] Add the aptos-core shared SLH-DSA-SHA2-128s signed-transaction vectors (single sender, fee payer, 2-of-2 Ed25519 + SLH-DSA MultiKey), checked byte-for-byte through the public API
- [`Dependency`] Upgrade `github.com/aptos-labs/aptos-go-sdk` v1.14.0 → v1.15.1
- [`Security`] Upgrade `golang.org/x/crypto` v0.57.0 → v0.59.0
- [`Dependency`] Upgrade OpenTelemetry SDK v1.46.0 → v1.47.0 and `go.opentelemetry.io/auto/sdk` v1.2.1 → v1.2.2
- [`Dependency`] Upgrade `golang.org/x/sys` v0.48.0 → v0.50.0, `go.yaml.in/yaml/v3` v3.0.5 → v3.0.6, and `github.com/valyala/fasthttp` v1.74.0 → v1.80.0 in the optional `v2/fasthttp` module

# v2.3.0 (10/9/2026)

- [`Fix`] Point `ans.TestnetRouterAddress` at the redeployed testnet ANS contract (`0xb1ae…ecf4`)

# v2.2.0 (9/18/2026)

- [`Feature`] Add BIP-39 mnemonic and BIP-44 derivation path support for Ed25519 accounts
  - `account.FromMnemonic` and `account.FromDerivationPath` for wallet import
  - Optional BIP-39 passphrase and SingleKey authentication scheme via `account.DerivationConfig`
  - `aptos.ValidateMnemonic`, `aptos.DefaultDerivationPath`, and `aptos.Ed25519PrivateKeyFromDerivationPath`
  - SLIP-0010 hardened derivation on the standard Aptos path `m/44'/637'/0'/0'/0'`
- [`Feature`] Add `confidentialasset` package for Aptos confidential fungible assets, aligned with `@aptos-labs/confidential-asset`
  - Views, deposit/rollover, and sigma-only `register_raw` / `rotate_encryption_key_raw` work without CGO
  - Decrypt and range-proof entry functions live in `confidentialasset/native` (requires CGO + `libaptos_confidential_asset_ffi`)
  - Examples under `v2/examples/confidential_asset/`
- [`Feature`] Add object helpers: `GetObjectCore`, `ObjectOwner`, `IsObjectOwner`, and `ObjectTransferPayload`
- [`Feature`] Add orderless transaction support via `TransactionInnerPayload` and `WithReplayProtectionNonce`
- [`Feature`] Add `GetTableItem`, `AccountBalanceOf`, and cursor-paginated `AccountModules` node APIs
- [`Feature`] Add optional `v2/fasthttp` sub-module with a fasthttp-backed `HTTPDoer` for lower-allocation HTTP
- [`Feature`] Add automatic retry middleware to the node client with configurable backoff, rate-limit (429) handling, and `MaxRetries`
- [`Feature`] Support legacy `MultiEd25519` transaction authenticators alongside fee-payer and multi-agent flows
- [`Fix`] Use SHA3-256 for signing domain prefixes and user transaction hashing; previously used SHA-256, causing `INVALID_SIGNATURE` on real submission
- [`Fix`] Fix AIP-80 private key export for `SingleSigner`-wrapped keys
- [`Fix`] Guard `MultiEd25519TransactionAuthenticator` against nil sender authenticator
- [`Fix`] Validate inner authenticator type in `MultiEd25519` BCS marshaling
- [`Fix`] Make `FakeClient` view-result stubs return defensive copies to prevent mutation
- [`Fix`] Honor explicit `MaxRetries == 0` in retry middleware to disable retries
- [`Fix`] Keep `MaxRetries` as a strict cap on error/status retries
- [`Fix`] Fix 32-bit overflow in BCS length checks and `IntToU32` conversion on 32-bit systems
- [`Perf`] Use a stoppable timer for retry backoff to avoid goroutine leaks on context cancellation
- [`Security`] Upgrade Go toolchain from go1.25.0 to go1.27.1 (Go 1.25 is EOL)
- [`Security`] Upgrade `golang.org/x/crypto` v0.46.0 → v0.57.0
- [`Security`] Upgrade `github.com/decred/dcrd/dcrec/secp256k1/v4` v4.4.0 → v4.4.1
- [`Dependency`] Upgrade `filippo.io/edwards25519` v1.1.1 → v1.2.0
- [`Dependency`] Upgrade `github.com/aptos-labs/aptos-go-sdk` v1.13.0 → v1.14.0
- [`Dependency`] Upgrade OpenTelemetry SDK v1.43.0 → v1.46.0
- [`Dependency`] Upgrade `github.com/cloudflare/circl` v1.6.3 → v1.6.5
- [`Dependency`] Upgrade `github.com/gtank/ristretto255` v0.1.2 → v0.2.0
- [`Dependency`] Upgrade `github.com/stretchr/testify` v1.11.1 → v1.12.1
- [`Dependency`] Upgrade `github.com/hasura/go-graphql-client` v0.14.4 → v0.16.0
- [`Dependency`] Upgrade `golang.org/x/sys` v0.42.0 → v0.48.0
- [`Dependency`] Upgrade `github.com/valyala/fasthttp` v1.69.0 → v1.74.0 in the optional `v2/fasthttp` module
- [`Dependency`] Add `github.com/aptos-labs/confidential-asset-bindings/bindings/go` v1.1.2
- [`Dependency`] Move `github.com/valyala/fasthttp` to optional `v2/fasthttp` sub-module
- [`Test`] Query retained ledger versions in live-network integration tests instead of genesis (avoids 410 version_pruned on pruned testnet)
- [`Breaking`] Minimum required Go version bumped from 1.25 to 1.26

# v2.1.0 (5/21/2026)

- [`Fix`] Fix critical signing bug in transaction authentication
- [`Fix`] Fix entry-function argument BCS encoding and ANS payloads
- [`Fix`] Stringify `uint64` view function arguments correctly
- [`Fix`] Increase default max gas amount by 10x from 200,000 to 2,000,000
- [`Security`] Upgrade OpenTelemetry SDK from 1.39.0 to 1.43.0

# v2.0.0 (2/25/2026)

## New Features
- [`Feature`] Add Keyless authentication support (OpenID-based)
  - `KeylessPublicKey`: Contains issuer (`iss_val`) and identity commitment (`idc`)
  - `FederatedKeylessPublicKey`: For accounts using on-chain JWK addresses
  - `KeylessSignature`: Contains ephemeral certificate, JWT header, expiry, ephemeral key/signature
  - `EphemeralCertificate`: Either `ZeroKnowledgeSig` (Groth16 proof) or `OpenIdSig`
  - `EphemeralPublicKey` and `EphemeralSignature` for short-lived key management
  - Full BCS serialization/deserialization for all types
  - Integration with `AnyPublicKey` (variants 3, 4) and `AnySignature` (variant 3)
- [`Feature`] Add WebAuthn signature support
  - `PartialAuthenticatorAssertionResponse` and `AssertionSignature` types
  - Properly handles WebAuthn's SHA-256 verification flow
  - Extracts and validates challenge from `clientDataJSON`
  - Full BCS serialization/deserialization support
  - Integration with `AnySignature` (variant 2)
  - Security hardening: constant-time challenge comparison, bounds validation
- [`Feature`] Add Secp256r1 (P-256/prime256v1) signature support
  - `Secp256r1PrivateKey`, `Secp256r1PublicKey`, `Secp256r1Signature` types
  - Full integration with `SingleSigner` and `AnyPublicKey`
  - Uses Go standard library (`crypto/ecdsa`, `crypto/elliptic`)
  - Commonly used with WebAuthn/passkeys
- [`Feature`] Add SLH-DSA-SHA2-128s post-quantum signature support
  - `SlhDsaPrivateKey`, `SlhDsaPublicKey`, `SlhDsaSignature` types
  - Full integration with `SingleSigner` and `AnyPublicKey`/`AnySignature`
  - Uses Cloudflare CIRCL library (FIPS 205 compliant)
  - 32-byte public keys, 64-byte private keys, 7,856-byte signatures
- [`Feature`] Add `codegen` package for generating type-safe Go bindings from Move ABIs
  - Generate Go structs from Move struct definitions
  - Generate entry function wrappers with automatic argument encoding
  - Generate view function helpers with typed return values
  - New `aptosgen` CLI tool for code generation
- [`Feature`] Add OpenTelemetry `telemetry` package for tracing and metrics instrumentation
  - Distributed tracing for all API calls
  - Request duration, count, and error metrics
  - Customizable tracer and meter providers
- [`Feature`] Add ANS (Aptos Names Service) client for `.apt` domain management
  - Name resolution (name → address)
  - Reverse lookup (address → primary name)
  - Registration, renewal, and subdomain management payloads
  - Support for mainnet and testnet router addresses
- [`Feature`] Support signed integers (i8, i16, i32, i64, i128, i256) as arguments

## Security
- [`Security`] Add thread-safety to all private key types with proper mutex protection
  - `Ed25519PrivateKey`, `Secp256k1PrivateKey`, `Secp256r1PrivateKey` now use `sync.RWMutex`
  - `SingleSigner` now uses `sync.RWMutex` for cached values
  - Double-checked locking pattern prevents race conditions (documented)
- [`Security`] Prevent sensitive data leakage in pooled resources
  - `Serializer.Reset()` now zeroes buffer memory before reuse
  - Buffer pools validate both length AND capacity before accepting returns
  - Prevents cryptographic data from leaking between pooled operations
- [`Security`] Redact private keys in `String()` methods to prevent accidental logging
  - `Ed25519PrivateKey.String()` and `Secp256k1PrivateKey.String()` now return redacted output
  - Use `ToAIP80()` to get actual private key string when needed
- [`Security`] Add bounds checking in `MultiKey.Verify()` to prevent index out-of-bounds panics
  - Validates bitmap indices against public key array length
  - Checks for duplicate indices and bitmap/signature count consistency
- [`Security`] Add weak key rejection in Secp256r1 private key parsing
  - Rejects d=1 and d=n-1 as weak keys
- [`Security`] Add bounds checking in `Secp256r1Signature.setRS()` to prevent buffer underflow
- [`Security`] Fix AIP-80 parsing to validate split results before accessing array elements
- [`Security`] Improve `MultiKeyBitmap.Indices()` to use `numBits` as iteration limit

## Bug Fixes
- [`Fix`][`Breaking`] Fix `MultiKeyBitmap` serialization to comply with Aptos BitVec specification
  - Bitmap now correctly serializes `num_bits` as u16 little-endian before the bytes
  - `NewMultiKeySignature` now requires `numKeys` parameter to ensure correct serialization
  - Added `NewMultiKeyBitmap(numKeys)` and `SetNumKeys(numKeys)` helpers
- [`Fix`] Add missing `AnyPublicKey` variants: `Secp256r1` (2), `Keyless` (3), `FederatedKeyless` (4), `SlhDsaSha2_128s` (5)
- [`Fix`] Add missing `AnySignature` variants: `WebAuthn` (2), `Keyless` (3), `SlhDsaSha2_128s` (4)

## Performance
- [`Perf`] Reduce allocations in BCS serialization
  - Use stack-allocated arrays for U16/U32/U64/I16/I32/I64 serialization
  - Add `sync.Pool` for `Serializer` reuse in hot paths
- [`Perf`] Add `sync.Pool` for SHA3-256 hashers in `util.Sha3256Hash`
- [`Perf`] Pre-allocate exact buffer sizes in `Secp256k1Signature.Bytes()`
- [`Perf`] Optimize WebAuthn verification data generation
- [`Perf`] Cache public keys in private key structs (Ed25519, Secp256k1, Secp256r1)
  - Avoid repeated derivation on `PubKey()` / `VerifyingKey()` calls
  - Thread-safe with proper mutex protection
- [`Perf`] Cache authentication keys in `Ed25519PrivateKey` and `SingleSigner`
  - Avoid repeated SHA3-256 hashing on `AuthKey()` calls
- [`Perf`] Optimize `AccountAddress.String()` for special addresses
  - Pre-computed string table for addresses 0x0-0xf avoids `fmt.Sprintf`
- [`Perf`] Optimize `ParseAddress` to avoid string concatenation for odd-length hex
- [`Perf`] Optimize `BytesToHex` with direct encoding (avoids `hex.EncodeToString` overhead)
- [`Perf`] Add byte buffer pools (`GetBuffer32`, `GetBuffer64`) for common sizes

## Improvements
- [`Doc`] Comprehensive documentation improvements across all packages
  - Enhanced main package docs with examples
  - Updated README with feature highlights and usage examples
  - Improved godoc comments for all public APIs
  - Added doc.go files for all internal packages (bcs, crypto, http, types, util)
  - Internal crypto package documents all key types, authentication schemes, and security considerations
  - Internal BCS package documents serialization patterns and performance optimizations
  - Internal HTTP package documents middleware composition patterns
