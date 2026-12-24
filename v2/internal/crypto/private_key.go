package crypto

import (
	"errors"
	"fmt"
	"log"
	"strings"

	"github.com/aptos-labs/aptos-go-sdk/v2/internal/util"
)

// PrivateKeyVariant identifies the type of private key for AIP-80 formatting.
type PrivateKeyVariant string

const (
	PrivateKeyVariantEd25519   PrivateKeyVariant = "ed25519"
	PrivateKeyVariantSecp256k1 PrivateKeyVariant = "secp256k1"
	PrivateKeyVariantSecp256r1 PrivateKeyVariant = "secp256r1"
	PrivateKeyVariantSlhDsa    PrivateKeyVariant = "slh-dsa-sha2-128s"
	PrivateKeyVariantMlDsa44   PrivateKeyVariant = "ml-dsa-44"
)

// AIP80Prefixes maps key variants to their AIP-80 prefix strings.
// AIP-80 defines a standard format for human-readable private keys.
var AIP80Prefixes = map[PrivateKeyVariant]string{
	PrivateKeyVariantEd25519:   "ed25519-priv-",
	PrivateKeyVariantSecp256k1: "secp256k1-priv-",
	PrivateKeyVariantSecp256r1: "secp256r1-priv-",
	PrivateKeyVariantSlhDsa:    "slh-dsa-sha2-128s-priv-",
	PrivateKeyVariantMlDsa44:   "ml-dsa-44-priv-",
}

// FormatPrivateKey formats a private key to AIP-80 compliant string.
// See: https://github.com/aptos-foundation/AIPs/blob/main/aips/aip-80.md
func FormatPrivateKey(privateKey any, keyType PrivateKeyVariant) (string, error) {
	prefix := AIP80Prefixes[keyType]

	var hexStr string
	switch v := privateKey.(type) {
	case string:
		// Remove AIP-80 prefix if present. Prefixes may themselves contain
		// hyphens (e.g. "slh-dsa-sha2-128s-priv-"), so strip by prefix rather
		// than splitting on "-".
		v = strings.TrimPrefix(v, prefix)

		bytes, err := util.ParseHex(v)
		if err != nil {
			return "", err
		}
		hexStr = util.BytesToHex(bytes)
	case []byte:
		hexStr = util.BytesToHex(v)
	default:
		return "", errors.New("private key must be string or []byte")
	}

	return fmt.Sprintf("%s%s", prefix, hexStr), nil
}

// ParsePrivateKey parses a private key from hex or AIP-80 format to bytes.
//
// The strict parameter controls AIP-80 enforcement:
//   - nil: Warn about non-AIP-80 format (default)
//   - false: Accept any format silently
//   - true: Require AIP-80 format
func ParsePrivateKey(value any, keyType PrivateKeyVariant, strict ...bool) ([]byte, error) {
	prefix := AIP80Prefixes[keyType]

	var strictness *bool
	if len(strict) > 1 {
		return nil, errors.New("only one strict argument allowed")
	} else if len(strict) == 1 {
		strictness = &strict[0]
	}

	switch v := value.(type) {
	case string:
		if (strictness == nil || !*strictness) && !strings.HasPrefix(v, prefix) {
			bytes, err := util.ParseHex(v)
			if err != nil {
				return nil, err
			}
			// Warn about non-AIP-80 compliance by default
			if strictness == nil {
				log.Println("[Aptos SDK] It is recommended that private keys are AIP-80 compliant (https://github.com/aptos-foundation/AIPs/blob/main/aips/aip-80.md)")
			}
			return bytes, nil
		} else if strings.HasPrefix(v, prefix) {
			rest := strings.TrimPrefix(v, prefix)
			if keyType == PrivateKeyVariantMlDsa44 && strictness != nil && *strictness && !strings.HasPrefix(rest, "0x") {
				return nil, errors.New("private key must be AIP-80 compliant with 0x prefix when strict mode is enabled")
			}
			return util.ParseHex(rest)
		}
		return nil, errors.New("private key must be AIP-80 compliant when strict mode is enabled")
	case []byte:
		return v, nil
	default:
		return nil, errors.New("private key must be string or []byte")
	}
}
