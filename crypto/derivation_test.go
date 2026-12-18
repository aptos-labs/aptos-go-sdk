package crypto

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"

	"github.com/aptos-labs/aptos-go-sdk/bcs"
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

func TestMlDsa44PrivateKeyFromDerivationPath(t *testing.T) {
	t.Parallel()

	// Cross-SDK mnemonic vectors (SLIP-0010 with "ML-DSA-44 seed", ξ = k_d).
	vectors := []struct {
		name               string
		mnemonic           string
		path               string
		wantSeedHex        string
		wantPKSha256Hex    string
		wantAnyPKSha256Hex string
		wantAddr           string
	}{
		{
			name:               "petra default path",
			mnemonic:           "shoot island position soft burden budget tooth cruel issue economy destroy above",
			path:               hd.DefaultDerivationPath,
			wantSeedHex:        "2454d3a649286787b769583573cc7f309b18434f8766ce73496f252cb4fbd29f",
			wantPKSha256Hex:    "f89ca2792432a15e84c85c5b54207a0e539ab04a9101689988ad485d48ec884a",
			wantAnyPKSha256Hex: "897b5d661be224fdd6f44292d2220a57cad8802fdf0c778cd3278fd07ec42ef6",
			wantAddr:           "0x615700dfe38d7d9d81e8a7e812039a33fcbd5348d09c6bbcda4459c68d74764a",
		},
		{
			name:               "abandon default path",
			mnemonic:           "abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about",
			path:               hd.DefaultDerivationPath,
			wantSeedHex:        "404486de6ad340c90f048b8d6fcf6ba9745acfde5fb36e02217ccbbd39341903",
			wantPKSha256Hex:    "ed70463421cfd235a6bad1338a64de1dc45c8d0d68da053a3f6a7490c659a1c7",
			wantAnyPKSha256Hex: "d31b349ee9647fc47991a3419f08043420dfbf3b4c8214c8190d26db589f341c",
			wantAddr:           "0x61077e18ad8425a66da02390aaba0ad8e45e557c7b62c3819cac395c75f5ac47",
		},
		{
			name:               "petra account 1",
			mnemonic:           "shoot island position soft burden budget tooth cruel issue economy destroy above",
			path:               "m/44'/637'/1'/0'/0'",
			wantSeedHex:        "ee1b24bc3da63f79e522f792419fcebd2a236a0c88e4800e197ef2c1a24d2666",
			wantPKSha256Hex:    "fe94622a7c13625520ecdd1d3f1465b0dd54ac32cac152f99e9a0722aacbe665",
			wantAnyPKSha256Hex: "4c8df1075010d9aec0c86993863fb0c2086c20f6623d0cb82db29d8386fe5d91",
			wantAddr:           "0x21b683818bf0dd39444ed9155643026c960c9ff334c3bc55e86a55be61937dac",
		},
	}
	for _, v := range vectors {
		key, err := MlDsa44PrivateKeyFromDerivationPath(v.mnemonic, v.path, "")
		if err != nil {
			t.Fatalf("%s: MlDsa44PrivateKeyFromDerivationPath() error = %v", v.name, err)
		}
		if len(key.Bytes()) != MlDsa44PrivateKeyLength {
			t.Fatalf("%s: expected %d-byte key, got %d", v.name, MlDsa44PrivateKeyLength, len(key.Bytes()))
		}
		if got := hex.EncodeToString(key.Bytes()); got != v.wantSeedHex {
			t.Errorf("%s: seed = %s, want %s", v.name, got, v.wantSeedHex)
		}
		pkSum := sha256.Sum256(key.PublicKey().Bytes())
		if got := hex.EncodeToString(pkSum[:]); got != v.wantPKSha256Hex {
			t.Errorf("%s: SHA-256(pk) = %s, want %s", v.name, got, v.wantPKSha256Hex)
		}
		anyPkBytes, err := bcs.Serialize(key.PublicKey().ToAnyPublicKey())
		if err != nil {
			t.Fatalf("%s: bcs.Serialize(AnyPublicKey) error = %v", v.name, err)
		}
		anyPkSum := sha256.Sum256(anyPkBytes)
		if got := hex.EncodeToString(anyPkSum[:]); got != v.wantAnyPKSha256Hex {
			t.Errorf("%s: SHA-256(BCS(AnyPublicKey)) = %s, want %s", v.name, got, v.wantAnyPKSha256Hex)
		}
		if got := NewSingleSigner(key).AuthKey().ToHex(); got != v.wantAddr {
			t.Errorf("%s: address = %s, want %s", v.name, got, v.wantAddr)
		}
	}

	const mnemonic = "abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about"
	key, err := MlDsa44PrivateKeyFromDerivationPath(mnemonic, hd.DefaultDerivationPath, "")
	if err != nil {
		t.Fatalf("MlDsa44PrivateKeyFromDerivationPath() error = %v", err)
	}
	keyWithPass, err := MlDsa44PrivateKeyFromDerivationPath(mnemonic, hd.DefaultDerivationPath, "secret")
	if err != nil {
		t.Fatalf("derivation with passphrase error = %v", err)
	}
	if key.ToHex() == keyWithPass.ToHex() {
		t.Fatal("passphrase should change the derived ML-DSA-44 key")
	}

	// Whitespace and uppercase normalization must produce the exact same key.
	const tsMnemonic = "shoot island position soft burden budget tooth cruel issue economy destroy above"
	canonical, err := MlDsa44PrivateKeyFromDerivationPath(tsMnemonic, hd.DefaultDerivationPath, "")
	if err != nil {
		t.Fatalf("canonical derivation error = %v", err)
	}
	messy := "  " + strings.ReplaceAll(strings.ToUpper(tsMnemonic), " ", "   \t\n  ") + "  "
	normalized, err := MlDsa44PrivateKeyFromDerivationPath(messy, hd.DefaultDerivationPath, "")
	if err != nil {
		t.Fatalf("normalized derivation error = %v", err)
	}
	if canonical.ToHex() != normalized.ToHex() {
		t.Fatal("whitespace/case normalization must derive the same ML-DSA-44 key")
	}

	// Non-hardened and invalid paths must be rejected.
	for _, badPath := range []string{"m", "m/0'", "m/44'/60'/0'/0'/0'", "m/44'/637'/0'/0'/0", "m/44'/637'/0'/0/0'", "m/44'/637'/0'/0'/0'/0'"} {
		if _, err := MlDsa44PrivateKeyFromDerivationPath(mnemonic, badPath, ""); err == nil {
			t.Fatalf("expected error for invalid derivation path %q", badPath)
		}
	}

	// Invalid mnemonics must fail without leaking phrase words.
	for _, badMnemonic := range []string{
		"shoot island position soft burden budget tooth cruel issue economy destroy abandon",
		"shoot island position soft burden budget tooth cruel issue economy destroy notaword",
		"shoot island position soft burden budget tooth cruel issue economy destroy",
		"",
		"   \t\n  ",
	} {
		_, err := MlDsa44PrivateKeyFromDerivationPath(badMnemonic, hd.DefaultDerivationPath, "")
		if err == nil {
			t.Errorf("expected error for invalid mnemonic %q", badMnemonic)
			continue
		}
		for _, leaked := range []string{"shoot", "island", "abandon", "notaword"} {
			if strings.Contains(err.Error(), leaked) {
				t.Errorf("error message must not leak mnemonic word %q: %v", leaked, err)
			}
		}
	}
}
