package account

import (
	"strings"
	"testing"

	"github.com/aptos-labs/aptos-go-sdk/v2/internal/crypto/hd"
)

const testMnemonic = "abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about"

func TestFromMnemonic(t *testing.T) {
	t.Parallel()
	acc, err := FromMnemonic(testMnemonic)
	if err != nil {
		t.Fatalf("FromMnemonic() error = %v", err)
	}

	// Cross-SDK test vector verified against @aptos-labs/ts-sdk Account.fromDerivationPath.
	wantAddress := "0xeb663b681209e7087d681c5d3eed12aaa8e1915e7c87794542c3f96e94b3d3bf"
	if acc.Address().String() != wantAddress {
		t.Errorf("Address() = %s, want %s", acc.Address().String(), wantAddress)
	}

	msg := []byte("aptos mnemonic derivation")
	auth, err := acc.Sign(msg)
	if err != nil {
		t.Fatalf("Sign() error = %v", err)
	}
	if !auth.Verify(msg) {
		t.Fatal("derived account signature verification failed")
	}
}

func TestFromDerivationPathCustomIndex(t *testing.T) {
	t.Parallel()
	acc0, err := FromDerivationPath(testMnemonic, DefaultDerivationPath)
	if err != nil {
		t.Fatalf("FromDerivationPath() error = %v", err)
	}
	acc1, err := FromDerivationPath(testMnemonic, "m/44'/637'/1'/0'/0'")
	if err != nil {
		t.Fatalf("FromDerivationPath() error = %v", err)
	}
	if acc0.Address() == acc1.Address() {
		t.Fatal("different account indices should produce different addresses")
	}
	wantAddress1 := "0xf867372dfec13fb6c0740d4b574363685e10e6f243e9554ffa8f6e698e940efa"
	if acc1.Address().String() != wantAddress1 {
		t.Errorf("Address() = %s, want %s", acc1.Address().String(), wantAddress1)
	}
}

func TestFromDerivationPathSingleKey(t *testing.T) {
	t.Parallel()
	legacy, err := FromDerivationPath(testMnemonic, DefaultDerivationPath)
	if err != nil {
		t.Fatalf("FromDerivationPath() error = %v", err)
	}
	singleKey, err := FromDerivationPath(testMnemonic, DefaultDerivationPath, &DerivationConfig{SingleKey: true})
	if err != nil {
		t.Fatalf("FromDerivationPath() error = %v", err)
	}
	if legacy.Address() == singleKey.Address() {
		t.Fatal("legacy and SingleKey accounts should have different addresses")
	}
	// Cross-SDK test vector verified against @aptos-labs/ts-sdk Account.fromDerivationPath({ legacy: false }).
	wantSingleKeyAddress := "0x80ce9a268bbff003590bbe815d508f9619aa29ffe300fdacad9740a68773fb75"
	if singleKey.Address().String() != wantSingleKeyAddress {
		t.Errorf("SingleKey Address() = %s, want %s", singleKey.Address().String(), wantSingleKeyAddress)
	}
}

func TestFromDerivationPathInvalidMnemonic(t *testing.T) {
	t.Parallel()
	_, err := FromMnemonic("invalid mnemonic phrase")
	if err == nil {
		t.Fatal("expected error for invalid mnemonic")
	}
}

func TestFromDerivationPathInvalidPath(t *testing.T) {
	t.Parallel()
	_, err := FromDerivationPath(testMnemonic, "m/44'/60'/0'/0'/0'")
	if err == nil {
		t.Fatal("expected error for non-Aptos coin type path")
	}
}

func TestFromDerivationPathPassphrase(t *testing.T) {
	t.Parallel()
	accNoPass, err := FromMnemonic(testMnemonic)
	if err != nil {
		t.Fatalf("FromMnemonic() error = %v", err)
	}
	accWithPass, err := FromMnemonic(testMnemonic, &DerivationConfig{Passphrase: "secret"})
	if err != nil {
		t.Fatalf("FromMnemonic() error = %v", err)
	}
	if accNoPass.Address() == accWithPass.Address() {
		t.Fatal("passphrase should change the derived address")
	}
}

func TestDefaultDerivationPathConstant(t *testing.T) {
	t.Parallel()
	if DefaultDerivationPath != hd.DefaultDerivationPath {
		t.Fatalf("DefaultDerivationPath = %q, want %q", DefaultDerivationPath, hd.DefaultDerivationPath)
	}
}

func TestFromDerivationPathMultipleConfigs(t *testing.T) {
	t.Parallel()
	_, err := FromDerivationPath(testMnemonic, DefaultDerivationPath, &DerivationConfig{}, &DerivationConfig{})
	if err == nil {
		t.Fatal("expected error when multiple DerivationConfig values are provided")
	}
}

func TestValidateMnemonic(t *testing.T) {
	t.Parallel()
	if !ValidateMnemonic(testMnemonic) {
		t.Fatal("expected valid mnemonic")
	}
	if ValidateMnemonic("not a valid mnemonic phrase") {
		t.Fatal("expected invalid mnemonic")
	}
}

func TestFromSlhDsaSha2128sMnemonic(t *testing.T) {
	t.Parallel()
	const tsMnemonic = "shoot island position soft burden budget tooth cruel issue economy destroy above"
	// Cross-SDK test vector verified against @aptos-labs/ts-sdk#1003.
	const wantAddress = "0x4d089392ed14c4f0636ea625c114ea40318fc0df6e7a52a489d783b7acd6a589"

	acc, err := FromSlhDsaSha2128sMnemonic(tsMnemonic)
	if err != nil {
		t.Fatalf("FromSlhDsaSha2128sMnemonic() error = %v", err)
	}
	if acc.Address().String() != wantAddress {
		t.Errorf("Address() = %s, want %s", acc.Address().String(), wantAddress)
	}

	byPath, err := FromSlhDsaSha2128sDerivationPath(tsMnemonic, DefaultDerivationPath)
	if err != nil {
		t.Fatalf("FromSlhDsaSha2128sDerivationPath() error = %v", err)
	}
	if byPath.Address() != acc.Address() {
		t.Errorf("FromSlhDsaSha2128sDerivationPath() address = %s, want %s", byPath.Address(), acc.Address())
	}

	// Whitespace and casing normalization must produce the same address.
	messy := "  " + strings.ReplaceAll(strings.ToUpper(tsMnemonic), " ", "   \t\n  ") + "  "
	normalized, err := FromSlhDsaSha2128sMnemonic(messy)
	if err != nil {
		t.Fatalf("FromSlhDsaSha2128sMnemonic(normalized) error = %v", err)
	}
	if normalized.Address().String() != wantAddress {
		t.Errorf("normalized Address() = %s, want %s", normalized.Address().String(), wantAddress)
	}

	msg := []byte("aptos slh-dsa mnemonic derivation")
	auth, err := acc.Sign(msg)
	if err != nil {
		t.Fatalf("Sign() error = %v", err)
	}
	if !auth.Verify(msg) {
		t.Fatal("derived SLH-DSA account signature verification failed")
	}
}

func TestFromSlhDsaSha2128sDerivationPathCustomAndPassphrase(t *testing.T) {
	t.Parallel()
	acc0, err := FromSlhDsaSha2128sMnemonic(testMnemonic)
	if err != nil {
		t.Fatalf("FromSlhDsaSha2128sMnemonic() error = %v", err)
	}
	acc1, err := FromSlhDsaSha2128sDerivationPath(testMnemonic, "m/44'/637'/1'/0'/0'")
	if err != nil {
		t.Fatalf("FromSlhDsaSha2128sDerivationPath() error = %v", err)
	}
	if acc0.Address() == acc1.Address() {
		t.Fatal("different account indices should produce different SLH-DSA addresses")
	}

	accPass, err := FromSlhDsaSha2128sMnemonic(testMnemonic, &DerivationConfig{Passphrase: "secret"})
	if err != nil {
		t.Fatalf("FromSlhDsaSha2128sMnemonic(passphrase) error = %v", err)
	}
	if acc0.Address() == accPass.Address() {
		t.Fatal("passphrase should change the derived SLH-DSA address")
	}

	accNilCfg, err := FromSlhDsaSha2128sMnemonic(testMnemonic, nil)
	if err != nil {
		t.Fatalf("FromSlhDsaSha2128sMnemonic(nil) error = %v", err)
	}
	if accNilCfg.Address() != acc0.Address() {
		t.Errorf("nil DerivationConfig address = %s, want %s", accNilCfg.Address(), acc0.Address())
	}

	accSingleKeyCfg, err := FromSlhDsaSha2128sMnemonic(testMnemonic, &DerivationConfig{SingleKey: true})
	if err != nil {
		t.Fatalf("FromSlhDsaSha2128sMnemonic(SingleKey) error = %v", err)
	}
	if accSingleKeyCfg.Address() != acc0.Address() {
		t.Errorf("SingleKey DerivationConfig address = %s, want %s", accSingleKeyCfg.Address(), acc0.Address())
	}
}

func TestFromSlhDsaSha2128sDerivationPathErrors(t *testing.T) {
	t.Parallel()
	invalidMnemonics := []struct {
		name     string
		mnemonic string
	}{
		{"invalid phrase", "invalid mnemonic phrase"},
		{"invalid checksum (12 valid English words)", "shoot island position soft burden budget tooth cruel issue economy destroy abandon"},
		{"unknown word", "shoot island position soft burden budget tooth cruel issue economy destroy notaword"},
		{"wrong word count (11 words)", "shoot island position soft burden budget tooth cruel issue economy destroy"},
		{"empty input", ""},
		{"whitespace-only input", "   \t\n  "},
	}
	for _, tc := range invalidMnemonics {
		_, err := FromSlhDsaSha2128sMnemonic(tc.mnemonic)
		if err == nil {
			t.Errorf("%s: FromSlhDsaSha2128sMnemonic expected error", tc.name)
			continue
		}
		for _, leaked := range []string{"shoot", "island", "abandon", "notaword"} {
			if strings.Contains(err.Error(), leaked) {
				t.Errorf("%s: error message must not leak mnemonic word %q: %v", tc.name, leaked, err)
			}
		}

		_, err = FromSlhDsaSha2128sDerivationPath(tc.mnemonic, DefaultDerivationPath)
		if err == nil {
			t.Errorf("%s: FromSlhDsaSha2128sDerivationPath expected error", tc.name)
			continue
		}
		for _, leaked := range []string{"shoot", "island", "abandon", "notaword"} {
			if strings.Contains(err.Error(), leaked) {
				t.Errorf("%s: error message must not leak mnemonic word %q: %v", tc.name, leaked, err)
			}
		}
	}
	for _, badPath := range []string{
		"m/44'/637'/0'/0'/0",
		"m/44'/637'/0'/0/0'",
		"m/44'/60'/0'/0'/0'",
		"m/44'/637'/0'/0'",
		"m/44'/637'/0'/0'/0'/0'",
		"m/44'/637'/2147483648'/0'/0'",
	} {
		if _, err := FromSlhDsaSha2128sDerivationPath(testMnemonic, badPath); err == nil {
			t.Errorf("expected error for invalid SLH-DSA path %q", badPath)
		}
	}
	if _, err := FromSlhDsaSha2128sDerivationPath(testMnemonic, DefaultDerivationPath, &DerivationConfig{}, &DerivationConfig{}); err == nil {
		t.Fatal("expected error when multiple DerivationConfig values are provided")
	}
}

func TestFromMlDsa44Mnemonic(t *testing.T) {
	t.Parallel()
	const petraMnemonic = "shoot island position soft burden budget tooth cruel issue economy destroy above"
	const wantPetra0 = "0x615700dfe38d7d9d81e8a7e812039a33fcbd5348d09c6bbcda4459c68d74764a"
	const wantPetra1 = "0x21b683818bf0dd39444ed9155643026c960c9ff334c3bc55e86a55be61937dac"
	const wantAbandon0 = "0x61077e18ad8425a66da02390aaba0ad8e45e557c7b62c3819cac395c75f5ac47"

	acc, err := FromMlDsa44Mnemonic(petraMnemonic)
	if err != nil {
		t.Fatalf("FromMlDsa44Mnemonic() error = %v", err)
	}
	if acc.Address().String() != wantPetra0 {
		t.Errorf("Address() = %s, want %s", acc.Address().String(), wantPetra0)
	}

	acc1, err := FromMlDsa44DerivationPath(petraMnemonic, "m/44'/637'/1'/0'/0'")
	if err != nil {
		t.Fatalf("FromMlDsa44DerivationPath() error = %v", err)
	}
	if acc1.Address().String() != wantPetra1 {
		t.Errorf("Address(account 1) = %s, want %s", acc1.Address().String(), wantPetra1)
	}

	abandonAcc, err := FromMlDsa44Mnemonic(testMnemonic)
	if err != nil {
		t.Fatalf("FromMlDsa44Mnemonic(abandon) error = %v", err)
	}
	if abandonAcc.Address().String() != wantAbandon0 {
		t.Errorf("Address(abandon) = %s, want %s", abandonAcc.Address().String(), wantAbandon0)
	}

	// Whitespace and casing normalization.
	messy := "  " + strings.ReplaceAll(strings.ToUpper(petraMnemonic), " ", "   \t\n  ") + "  "
	normalized, err := FromMlDsa44Mnemonic(messy)
	if err != nil {
		t.Fatalf("FromMlDsa44Mnemonic(normalized) error = %v", err)
	}
	if normalized.Address().String() != wantPetra0 {
		t.Errorf("normalized Address() = %s, want %s", normalized.Address().String(), wantPetra0)
	}

	// Passphrase changes address.
	accPass, err := FromMlDsa44Mnemonic(testMnemonic, &DerivationConfig{Passphrase: "secret"})
	if err != nil {
		t.Fatalf("FromMlDsa44Mnemonic(passphrase) error = %v", err)
	}
	if accPass.Address() == abandonAcc.Address() {
		t.Fatal("passphrase should change the derived ML-DSA-44 address")
	}

	// Sign and verify with derived account.
	msg := []byte("aptos ml-dsa-44 mnemonic derivation")
	auth, err := acc.Sign(msg)
	if err != nil {
		t.Fatalf("Sign() error = %v", err)
	}
	if !auth.Verify(msg) {
		t.Fatal("derived ML-DSA-44 account signature verification failed")
	}

	// Error cases.
	for _, badPath := range []string{"m/44'/637'/0'/0'/0", "m/44'/637'/0'/0/0'", "m/44'/60'/0'/0'/0'", "m/44'/637'/2147483648'/0'/0'"} {
		if _, err := FromMlDsa44DerivationPath(testMnemonic, badPath); err == nil {
			t.Errorf("expected error for invalid ML-DSA-44 path %q", badPath)
		}
	}
	if _, err := FromMlDsa44DerivationPath(testMnemonic, DefaultDerivationPath, &DerivationConfig{}, &DerivationConfig{}); err == nil {
		t.Fatal("expected error when multiple DerivationConfig values are provided")
	}
	if _, err := FromMlDsa44Mnemonic("invalid mnemonic phrase"); err == nil {
		t.Fatal("expected error for invalid mnemonic")
	}
}
