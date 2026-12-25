package crypto

import (
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/aptos-labs/aptos-go-sdk/internal/util"
)

// PrivateKeyVariant represents the type of private key
type PrivateKeyVariant string

const (
	PrivateKeyVariantEd25519        PrivateKeyVariant = "ed25519"
	PrivateKeyVariantSecp256k1      PrivateKeyVariant = "secp256k1"
	PrivateKeyVariantSlhDsaSha2128s PrivateKeyVariant = "slh-dsa-sha2-128s"
	PrivateKeyVariantSecp256r1      PrivateKeyVariant = "secp256r1"
	PrivateKeyVariantMlDsa44        PrivateKeyVariant = "ml-dsa-44"
)

// AIP80Prefixes contains the AIP-80 compliant prefixes for each private key type
var AIP80Prefixes = map[PrivateKeyVariant]string{
	PrivateKeyVariantEd25519:        "ed25519-priv-",
	PrivateKeyVariantSecp256k1:      "secp256k1-priv-",
	PrivateKeyVariantSlhDsaSha2128s: "slh-dsa-sha2-128s-priv-",
	PrivateKeyVariantSecp256r1:      "secp256r1-priv-",
	PrivateKeyVariantMlDsa44:        "ml-dsa-44-priv-",
}

// FormatPrivateKey formats a hex input to an AIP-80 compliant string
func FormatPrivateKey(privateKey any, keyType PrivateKeyVariant) (string, error) {
	aip80Prefix := AIP80Prefixes[keyType]

	var hexStr string
	switch v := privateKey.(type) {
	case string:
		// Remove the prefix if it exists. Prefixes may themselves contain
		// hyphens (e.g. "slh-dsa-sha2-128s-priv-"), so strip by prefix rather
		// than splitting on "-".
		v = strings.TrimPrefix(v, aip80Prefix)

		// If it's already a string, just ensure it's properly formatted
		strBytes, err := util.ParseHex(v)
		if err != nil {
			return "", err
		}

		// Reformat to have 0x prefix
		hexStr = util.BytesToHex(strBytes)
	case []byte:
		hexStr = util.BytesToHex(v)
	default:
		return "", errors.New("unsupported private key type: must be string or []byte")
	}

	return fmt.Sprintf("%s%s", aip80Prefix, hexStr), nil
}

// ParsePrivateKey parses a hex input that may be bytes, hex string, or an AIP-80 compliant string to bytes.
//
// You may optionally pass in a boolean to strictly enforce AIP-80 compliance.
func ParsePrivateKey(value any, keyType PrivateKeyVariant, strict ...bool) ([]byte, error) {
	aip80Prefix := AIP80Prefixes[keyType]

	// Get the first boolean if it exists, otherwise nil
	var strictness *bool
	if len(strict) > 1 {
		return nil, errors.New("strictness must be a single boolean")
	} else if len(strict) == 1 {
		strictness = &strict[0]
	}

	switch v := value.(type) {
	case string:
		if (strictness == nil || !*strictness) && !strings.HasPrefix(v, aip80Prefix) {
			bytes, err := util.ParseHex(v)
			if err != nil {
				return nil, err
			}

			// If strictness is not explicitly false, warn about non-AIP-80 compliance
			if strictness == nil {
				slog.Warn("Private key is not AIP-80 compliant. See https://github.com/aptos-foundation/AIPs/blob/main/aips/aip-80.md. Use crypto.FormatPrivateKey to fix.")
			}

			return bytes, nil
		} else if strings.HasPrefix(v, aip80Prefix) {
			// Parse for AIP-80 compliant String input
			rest := strings.TrimPrefix(v, aip80Prefix)
			if keyType == PrivateKeyVariantMlDsa44 && strictness != nil && *strictness && !strings.HasPrefix(rest, "0x") {
				return nil, errors.New("invalid hex string input while parsing private key. Must be AIP-80 compliant string with 0x prefix")
			}
			return util.ParseHex(rest)
		}
		return nil, errors.New("invalid hex string input while parsing private key. Must be AIP-80 compliant string")
	case []byte:
		return v, nil
	default:
		return nil, errors.New("unsupported private key type: must be string or []byte")
	}
}
