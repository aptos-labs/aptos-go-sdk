// Package hd implements BIP-39 mnemonic handling and SLIP-0010 key derivation
// (Ed25519, SLH-DSA-SHA2-128s, and ML-DSA-44) for Aptos hierarchical deterministic wallets.
package hd

import (
	"crypto/hmac"
	"crypto/sha512"
	"encoding/binary"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/tyler-smith/go-bip39"
)

const (
	// Slip10Ed25519Seed is the HMAC-SHA512 key used for SLIP-0010 Ed25519 master derivation.
	Slip10Ed25519Seed = "ed25519 seed"

	// HardenedOffset is added to each path segment index for hardened derivation.
	HardenedOffset = 0x80000000

	// AptosCoinType is the BIP-44 registered coin type for Aptos (SLIP-0044).
	AptosCoinType = 637

	// DefaultDerivationPath is the standard Petra-style Aptos Ed25519 derivation path.
	DefaultDerivationPath = "m/44'/637'/0'/0'/0'"

	// Slip10SlhDsaSha2128sSeed is the SLH-DSA-SHA2-128s SLIP-0010 HMAC key ("curve"
	// parameter), matching the TypeScript SDK (aptos-ts-sdk#802, #1003).
	//
	// Note: This is not standardized but is described in AIP-137.
	Slip10SlhDsaSha2128sSeed = "SLH-DSA-SHA2-128s seed"

	// SlhDsaSha2128sPrivateKeyLength is the serialized SLH-DSA-SHA2-128s private-key
	// length: SK seed (16) || PRF seed (16) || PK seed (16). The PK root (the remaining
	// 16 bytes of the FIPS 205 secret key) is derived from these and not stored.
	SlhDsaSha2128sPrivateKeyLength = 48

	// Slip10MlDsa44Seed is the ML-DSA-44 SLIP-0010 root HMAC key ("curve" parameter)
	// per https://alinush.github.io/bip-32#ml-dsa-observation (14 bytes ASCII).
	Slip10MlDsa44Seed = "ML-DSA-44 seed"

	// MlDsa44PrivateKeyLength is the ML-DSA-44 FIPS 204 key generation seed ξ length (32 bytes).
	MlDsa44PrivateKeyLength = 32
)

var (
	aptosHardenedPathRegex        = regexp.MustCompile(`^m/44'/637'/[0-9]+'/[0-9]+'/[0-9]+'?$`)
	slhDsaAptosHardenedPathRegex  = regexp.MustCompile(`^m/44'/637'/[0-9]+'/[0-9]+'/[0-9]+'$`)
	mlDsa44AptosHardenedPathRegex = regexp.MustCompile(`^m/44'/637'/(0|[1-9][0-9]*)'/(0|[1-9][0-9]*)'/(0|[1-9][0-9]*)'$`)
)

// NormalizeMnemonic trims whitespace, lowercases each word, and joins with single spaces.
func NormalizeMnemonic(mnemonic string) string {
	parts := strings.Fields(strings.TrimSpace(mnemonic))
	for i, part := range parts {
		parts[i] = strings.ToLower(part)
	}
	return strings.Join(parts, " ")
}

// ValidateMnemonic reports whether the mnemonic is a valid BIP-39 phrase.
func ValidateMnemonic(mnemonic string) bool {
	return bip39.IsMnemonicValid(NormalizeMnemonic(mnemonic))
}

// MnemonicToSeed derives a 64-byte BIP-39 seed from a mnemonic and optional passphrase.
func MnemonicToSeed(mnemonic, passphrase string) ([]byte, error) {
	normalized := NormalizeMnemonic(mnemonic)
	if !bip39.IsMnemonicValid(normalized) {
		return nil, errors.New("invalid BIP-39 mnemonic")
	}
	return bip39.NewSeed(normalized, passphrase), nil
}

// IsValidHardenedPath reports whether path matches the Aptos SLIP-0010 BIP-44 format:
// m/44'/637'/{account}'/{change}'/{address}'.
// The final address segment may omit the trailing apostrophe (e.g. m/44'/637'/0'/0'/0).
func IsValidHardenedPath(path string) bool {
	return aptosHardenedPathRegex.MatchString(path)
}

// SplitPath parses a BIP-44 derivation path into numeric segments (without the leading "m").
func SplitPath(path string) ([]uint32, error) {
	if !strings.HasPrefix(path, "m/") {
		return nil, fmt.Errorf("derivation path must start with m/: %q", path)
	}

	parts := strings.Split(path, "/")[1:]
	if len(parts) == 0 {
		return nil, errors.New("derivation path has no segments")
	}

	segments := make([]uint32, len(parts))
	for i, part := range parts {
		cleaned := strings.TrimSuffix(part, "'")
		if cleaned == "" {
			return nil, fmt.Errorf("invalid path segment %q", part)
		}

		var value uint64
		for _, ch := range cleaned {
			if ch < '0' || ch > '9' {
				return nil, fmt.Errorf("invalid path segment %q", part)
			}
			value = value*10 + uint64(ch-'0')
			if value > 0xFFFFFFFF {
				return nil, fmt.Errorf("path segment out of range: %q", part)
			}
		}
		segments[i] = uint32(value)
	}
	return segments, nil
}

type derivedKeys struct {
	key       []byte
	chainCode []byte
}

func deriveKey(hmacKey, data []byte) derivedKeys {
	mac := hmac.New(sha512.New, hmacKey)
	_, _ = mac.Write(data)
	digest := mac.Sum(nil)
	return derivedKeys{
		key:       digest[:32],
		chainCode: digest[32:],
	}
}

func ckdPriv(parent derivedKeys, index uint32) derivedKeys {
	indexBytes := make([]byte, 4)
	binary.BigEndian.PutUint32(indexBytes, index)

	data := make([]byte, 1+len(parent.key)+4)
	defer clear(data)
	data[0] = 0x00
	copy(data[1:], parent.key)
	copy(data[1+len(parent.key):], indexBytes)

	return deriveKey(parent.chainCode, data)
}

// IsValidSlhDsaHardenedPath reports whether path matches the strict Aptos
// BIP-44 hardened path format m/44'/637'/{account}'/{change}'/{address}' with
// every segment hardened and within [0, HardenedOffset). SLH-DSA has no key
// homomorphism, so only hardened derivation is supported.
func IsValidSlhDsaHardenedPath(path string) bool {
	if !slhDsaAptosHardenedPathRegex.MatchString(path) {
		return false
	}
	for _, part := range strings.Split(path, "/")[1:] {
		if _, err := parseSegment(strings.TrimSuffix(part, "'")); err != nil {
			return false
		}
	}
	return true
}

// IsValidMlDsa44HardenedPath reports whether path matches the strict Aptos
// BIP-44 hardened path format m/44'/637'/{account}'/{change}'/{address}' with
// every segment hardened, free of leading zeros (0 or [1-9][0-9]*), and within
// [0, HardenedOffset). ML-DSA has no key homomorphism, so only hardened
// derivation is supported.
func IsValidMlDsa44HardenedPath(path string) bool {
	if !mlDsa44AptosHardenedPathRegex.MatchString(path) {
		return false
	}
	for _, part := range strings.Split(path, "/")[1:] {
		if _, err := parseStrictSegment(strings.TrimSuffix(part, "'")); err != nil {
			return false
		}
	}
	return true
}

func parseRawHardenedPath(path string, rejectLeadingZeros bool) ([]uint32, error) {
	if path == "m" {
		return nil, nil
	}
	if !strings.HasPrefix(path, "m/") {
		return nil, fmt.Errorf("invalid hardened derivation path: %q", path)
	}
	parts := strings.Split(path, "/")[1:]
	segments := make([]uint32, len(parts))
	for i, part := range parts {
		if len(part) < 2 || !strings.HasSuffix(part, "'") {
			return nil, fmt.Errorf("invalid hardened derivation path: %q", path)
		}
		cleaned := strings.TrimSuffix(part, "'")
		var (
			seg uint32
			err error
		)
		if rejectLeadingZeros {
			seg, err = parseStrictSegment(cleaned)
		} else {
			seg, err = parseSegment(cleaned)
		}
		if err != nil {
			return nil, fmt.Errorf("invalid hardened derivation path: %q: %w", path, err)
		}
		segments[i] = seg
	}
	return segments, nil
}

func parseStrictSegment(cleaned string) (uint32, error) {
	if len(cleaned) > 1 && cleaned[0] == '0' {
		return 0, fmt.Errorf("leading zero in path segment %q", cleaned)
	}
	return parseSegment(cleaned)
}

func parseSegment(cleaned string) (uint32, error) {
	if cleaned == "" {
		return 0, errors.New("empty path segment")
	}
	var value uint64
	for _, ch := range cleaned {
		if ch < '0' || ch > '9' {
			return 0, fmt.Errorf("invalid path segment %q", cleaned)
		}
		value = value*10 + uint64(ch-'0')
		if value >= HardenedOffset {
			return 0, fmt.Errorf("path segment out of range: %q", cleaned)
		}
	}
	return uint32(value), nil
}

// deriveSlhDsaSha2128sRaw performs SLIP-0010 derivation with the custom
// "SLH-DSA-SHA2-128s seed" HMAC key for any fully hardened path (including "m").
// Exported callers should use [DeriveSlhDsaSha2128sPrivateKey], which enforces
// the Aptos m/44'/637'/a'/c'/i' path format.
func deriveSlhDsaSha2128sRaw(path string, seed []byte) ([]byte, error) {
	segments, err := parseRawHardenedPath(path, false)
	if err != nil {
		return nil, err
	}
	current := deriveKey([]byte(Slip10SlhDsaSha2128sSeed), seed)
	for _, segment := range segments {
		current = ckdPriv(current, segment+HardenedOffset)
	}
	threeSeeds := make([]byte, 0, SlhDsaSha2128sPrivateKeyLength)
	threeSeeds = append(threeSeeds, current.key...)
	// See AIP-137 (https://github.com/aptos-foundation/AIPs/blob/main/aips/aip-137-post-quantum-aptos-accounts-via-slh-dsa-sha2-128s.md#support-for-slip-0010-hd-wallets) for why it is okay to rely partially on the chain code here.
	threeSeeds = append(threeSeeds, current.chainCode[:16]...)
	return threeSeeds, nil
}

// DeriveSlhDsaSha2128sPrivateKey derives the 48-byte SLH-DSA-SHA2-128s private
// key (three 16-byte seeds) from a BIP-39 seed and a strict Aptos BIP-44
// hardened path (m/44'/637'/a'/c'/i'): SLIP-0010 with the custom
// "SLH-DSA-SHA2-128s seed" HMAC key, then
// threeSeeds = derivedKey (32 bytes) || derivedChainCode[0:16].
func DeriveSlhDsaSha2128sPrivateKey(path string, seed []byte) ([]byte, error) {
	if !IsValidSlhDsaHardenedPath(path) {
		return nil, fmt.Errorf("invalid Aptos SLH-DSA hardened derivation path: %q", path)
	}
	return deriveSlhDsaSha2128sRaw(path, seed)
}

// deriveMlDsa44Raw performs SLIP-0010 derivation with the custom "ML-DSA-44 seed"
// HMAC key for any fully hardened path (including "m"), outputting ξ = k_d (32
// bytes directly, discarding the chain code). Exported callers should use
// [DeriveMlDsa44PrivateKey], which enforces the Aptos m/44'/637'/a'/c'/i' format.
func deriveMlDsa44Raw(path string, seed []byte) ([]byte, error) {
	segments, err := parseRawHardenedPath(path, true)
	if err != nil {
		return nil, err
	}
	current := deriveKey([]byte(Slip10MlDsa44Seed), seed)
	for _, segment := range segments {
		next := ckdPriv(current, segment+HardenedOffset)
		clear(current.key)
		clear(current.chainCode)
		current = next
	}
	defer func() {
		clear(current.key)
		clear(current.chainCode)
	}()
	out := make([]byte, MlDsa44PrivateKeyLength)
	copy(out, current.key)
	return out, nil
}

// DeriveMlDsa44PrivateKey derives the 32-byte ML-DSA-44 FIPS 204 seed ξ from a
// BIP-39 seed and a strict Aptos BIP-44 hardened path (m/44'/637'/a'/c'/i'):
// SLIP-0010 with the custom "ML-DSA-44 seed" HMAC key, outputting ξ = k_d.
func DeriveMlDsa44PrivateKey(path string, seed []byte) ([]byte, error) {
	if !IsValidMlDsa44HardenedPath(path) {
		return nil, fmt.Errorf("invalid Aptos ML-DSA-44 hardened derivation path: %q", path)
	}
	return deriveMlDsa44Raw(path, seed)
}

// DeriveEd25519PrivateKey derives a 32-byte Ed25519 seed from a BIP-39 seed and hardened path.
func DeriveEd25519PrivateKey(path string, seed []byte) ([]byte, error) {
	if !IsValidHardenedPath(path) {
		return nil, fmt.Errorf("invalid Aptos hardened derivation path: %q", path)
	}

	segments, err := SplitPath(path)
	if err != nil {
		return nil, err
	}

	master := deriveKey([]byte(Slip10Ed25519Seed), seed)
	current := master
	for i, segment := range segments {
		if segment >= HardenedOffset {
			return nil, fmt.Errorf("path segment at index %d (%d) must be less than %d", i, segment, HardenedOffset)
		}
		current = ckdPriv(current, segment+HardenedOffset)
	}
	return current.key, nil
}
