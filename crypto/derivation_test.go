package crypto

import (
	"strings"
	"testing"

	"github.com/aptos-labs/aptos-go-sdk/crypto/hd"
)

func TestEd25519PrivateKeyFromDerivationPath(t *testing.T) {
	t.Parallel()
	const mnemonic = "abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about"
	key, err := Ed25519PrivateKeyFromDerivationPath(mnemonic, hd.DefaultDerivationPath, "")
	if err != nil {
		t.Fatalf("Ed25519PrivateKeyFromDerivationPath() error = %v", err)
	}
	wantHex := "0xcc92c0eaf80206d817f150e21917f797e49cf644a33ac514de3c316baa2f1bf5"
	if key.ToHex() != wantHex {
		t.Errorf("ToHex() = %s, want %s", key.ToHex(), wantHex)
	}
}

func TestEd25519PrivateKeyFromDerivationPathInvalidMnemonic(t *testing.T) {
	t.Parallel()
	_, err := Ed25519PrivateKeyFromDerivationPath("invalid mnemonic", hd.DefaultDerivationPath, "")
	if err == nil {
		t.Fatal("expected error for invalid mnemonic")
	}
}

func TestEd25519PrivateKeyFromDerivationPathInvalidPath(t *testing.T) {
	t.Parallel()
	const mnemonic = "abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about"
	_, err := Ed25519PrivateKeyFromDerivationPath(mnemonic, "m/44'/637'/0'/0'/0'/1'", "")
	if err == nil {
		t.Fatal("expected error for invalid path")
	}
}

func TestSlhDsaSha2128sPrivateKeyFromDerivationPath(t *testing.T) {
	t.Parallel()
	const mnemonic = "abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about"
	key, err := SlhDsaSha2128sPrivateKeyFromDerivationPath(mnemonic, hd.DefaultDerivationPath, "")
	if err != nil {
		t.Fatalf("SlhDsaSha2128sPrivateKeyFromDerivationPath() error = %v", err)
	}
	if len(key.Bytes()) != SlhDsaSha2128sPrivateKeyLength {
		t.Fatalf("expected %d-byte key, got %d", SlhDsaSha2128sPrivateKeyLength, len(key.Bytes()))
	}
	key2, err := SlhDsaSha2128sPrivateKeyFromDerivationPath(mnemonic, hd.DefaultDerivationPath, "")
	if err != nil {
		t.Fatalf("second derivation error = %v", err)
	}
	if key.ToHex() != key2.ToHex() {
		t.Fatal("derivation is not deterministic")
	}
	keyWithPass, err := SlhDsaSha2128sPrivateKeyFromDerivationPath(mnemonic, hd.DefaultDerivationPath, "secret")
	if err != nil {
		t.Fatalf("derivation with passphrase error = %v", err)
	}
	if key.ToHex() == keyWithPass.ToHex() {
		t.Fatal("passphrase should change the derived SLH-DSA key")
	}
	if _, err := SlhDsaSha2128sPrivateKeyFromDerivationPath(mnemonic, "m/44'/637'/0'/0'/0", ""); err == nil {
		t.Fatal("expected error for non-hardened path")
	}
	for _, badPath := range []string{"m", "m/0'", "m/44'/60'/0'/0'/0'", "m/44'/637'/0'/0/0'", "m/44'/637'/0'/0'/0'/0'"} {
		if _, err := SlhDsaSha2128sPrivateKeyFromDerivationPath(mnemonic, badPath, ""); err == nil {
			t.Fatalf("expected error for non-Aptos derivation path %q", badPath)
		}
	}
	if _, err := SlhDsaSha2128sPrivateKeyFromDerivationPath("invalid mnemonic", hd.DefaultDerivationPath, ""); err == nil {
		t.Fatal("expected error for invalid mnemonic")
	}

	// Whitespace and uppercase normalization must produce the exact same key.
	const tsMnemonic = "shoot island position soft burden budget tooth cruel issue economy destroy above"
	canonical, err := SlhDsaSha2128sPrivateKeyFromDerivationPath(tsMnemonic, hd.DefaultDerivationPath, "")
	if err != nil {
		t.Fatalf("canonical derivation error = %v", err)
	}
	messy := "  " + strings.ReplaceAll(strings.ToUpper(tsMnemonic), " ", "   \t\n  ") + "  "
	normalized, err := SlhDsaSha2128sPrivateKeyFromDerivationPath(messy, hd.DefaultDerivationPath, "")
	if err != nil {
		t.Fatalf("normalized derivation error = %v", err)
	}
	if canonical.ToHex() != normalized.ToHex() {
		t.Fatal("whitespace/case normalization must derive the same SLH-DSA key")
	}

	// BIP-39 English wordlist & checksum validation must reject bad mnemonics without leaking phrase words.
	invalidMnemonics := []struct {
		name     string
		mnemonic string
	}{
		{"invalid checksum (12 valid English words)", "shoot island position soft burden budget tooth cruel issue economy destroy abandon"},
		{"unknown word", "shoot island position soft burden budget tooth cruel issue economy destroy notaword"},
		{"wrong word count (11 words)", "shoot island position soft burden budget tooth cruel issue economy destroy"},
		{"empty input", ""},
		{"whitespace-only input", "   \t\n  "},
	}
	for _, tc := range invalidMnemonics {
		_, err := SlhDsaSha2128sPrivateKeyFromDerivationPath(tc.mnemonic, hd.DefaultDerivationPath, "")
		if err == nil {
			t.Errorf("%s: expected error", tc.name)
			continue
		}
		for _, leaked := range []string{"shoot", "island", "abandon", "notaword"} {
			if strings.Contains(err.Error(), leaked) {
				t.Errorf("%s: error message must not leak mnemonic word %q: %v", tc.name, leaked, err)
			}
		}
	}
}

func TestValidateMnemonic(t *testing.T) {
	t.Parallel()
	if !ValidateMnemonic("abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about") {
		t.Fatal("expected valid mnemonic")
	}
	if ValidateMnemonic("not a valid mnemonic phrase") {
		t.Fatal("expected invalid mnemonic")
	}
}
