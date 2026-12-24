package account

import (
	"bytes"
	"strings"
	"testing"

	"github.com/aptos-labs/aptos-go-sdk/v2/internal/crypto"
)

func TestNewEd25519(t *testing.T) {
	t.Parallel()
	acc, err := NewEd25519()
	if err != nil {
		t.Fatalf("NewEd25519() error = %v", err)
	}

	// Check that address is derived from auth key
	authKey := acc.AuthKey()
	addr := acc.Address()
	if !bytes.Equal(addr[:], authKey[:]) {
		t.Error("Address should equal AuthKey for new account")
	}

	// Test signing
	msg := []byte("test message")
	auth, err := acc.Sign(msg)
	if err != nil {
		t.Fatalf("Sign() error = %v", err)
	}
	if auth == nil {
		t.Error("Sign() returned nil authenticator")
	}

	// Verify signature
	if !auth.Verify(msg) {
		t.Error("Signature verification failed")
	}
}

func TestNewEd25519Deterministic(t *testing.T) {
	t.Parallel()
	// Create deterministic reader with known seed
	seed := bytes.NewReader(make([]byte, 32))

	acc1, err := NewEd25519(seed)
	if err != nil {
		t.Fatalf("NewEd25519() error = %v", err)
	}

	// Reset seed and create another account
	seed = bytes.NewReader(make([]byte, 32))
	acc2, err := NewEd25519(seed)
	if err != nil {
		t.Fatalf("NewEd25519() error = %v", err)
	}

	// Both should have the same address
	if acc1.Address() != acc2.Address() {
		t.Error("Deterministic accounts should have same address")
	}
}

func TestNewSecp256k1(t *testing.T) {
	t.Parallel()
	acc, err := NewSecp256k1()
	if err != nil {
		t.Fatalf("NewSecp256k1() error = %v", err)
	}

	// Check that address is derived from auth key
	authKey := acc.AuthKey()
	addr := acc.Address()
	if !bytes.Equal(addr[:], authKey[:]) {
		t.Error("Address should equal AuthKey for new account")
	}

	// Test signing
	msg := []byte("test message")
	auth, err := acc.Sign(msg)
	if err != nil {
		t.Fatalf("Sign() error = %v", err)
	}
	if auth == nil {
		t.Error("Sign() returned nil authenticator")
	}
}

func TestFromEd25519PrivateKey(t *testing.T) {
	t.Parallel()
	// Generate a key first
	key, err := crypto.GenerateEd25519PrivateKey()
	if err != nil {
		t.Fatalf("GenerateEd25519PrivateKey() error = %v", err)
	}

	// Create account from key bytes
	acc, err := FromEd25519PrivateKey(key.Bytes())
	if err != nil {
		t.Fatalf("FromEd25519PrivateKey() error = %v", err)
	}

	// Should have same auth key
	if !bytes.Equal(acc.AuthKey()[:], key.AuthKey()[:]) {
		t.Error("AuthKey mismatch")
	}
}

func TestFromSecp256k1PrivateKey(t *testing.T) {
	t.Parallel()
	// Generate a key first
	key, err := crypto.GenerateSecp256k1Key()
	if err != nil {
		t.Fatalf("GenerateSecp256k1Key() error = %v", err)
	}

	// Create account from key bytes
	acc, err := FromSecp256k1PrivateKey(key.Bytes())
	if err != nil {
		t.Fatalf("FromSecp256k1PrivateKey() error = %v", err)
	}

	// Should be able to sign
	msg := []byte("test")
	auth, err := acc.Sign(msg)
	if err != nil {
		t.Fatalf("Sign() error = %v", err)
	}
	if auth == nil {
		t.Error("Sign() returned nil authenticator")
	}
}

func TestFromPrivateKeyHex(t *testing.T) {
	t.Parallel()
	// Generate Ed25519 key
	ed25519Key, err := crypto.GenerateEd25519PrivateKey()
	if err != nil {
		t.Fatalf("GenerateEd25519PrivateKey() error = %v", err)
	}

	// Import from hex
	acc, err := FromPrivateKeyHex(ed25519Key.ToHex())
	if err != nil {
		t.Fatalf("FromPrivateKeyHex() error = %v", err)
	}

	if !bytes.Equal(acc.AuthKey()[:], ed25519Key.AuthKey()[:]) {
		t.Error("AuthKey mismatch")
	}
}

func TestFromAIP80(t *testing.T) {
	t.Parallel()
	// Generate Ed25519 key and format as AIP-80
	ed25519Key, err := crypto.GenerateEd25519PrivateKey()
	if err != nil {
		t.Fatalf("GenerateEd25519PrivateKey() error = %v", err)
	}

	aip80Str, err := ed25519Key.ToAIP80()
	if err != nil {
		t.Fatalf("ToAIP80() error = %v", err)
	}

	// Import from AIP-80
	acc, err := FromAIP80(aip80Str)
	if err != nil {
		t.Fatalf("FromAIP80() error = %v", err)
	}

	if !bytes.Equal(acc.AuthKey()[:], ed25519Key.AuthKey()[:]) {
		t.Error("AuthKey mismatch")
	}
}

func TestFromAIP80Invalid(t *testing.T) {
	t.Parallel()
	testCases := []struct {
		name  string
		input string
	}{
		{"empty", ""},
		{"no prefix", "0x1234"},
		{"invalid prefix", "unknown-priv-0x1234"},
		{"missing key", "ed25519-priv-"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := FromAIP80(tc.input)
			if err == nil {
				t.Error("Expected error for invalid AIP-80 input")
			}
		})
	}
}

func TestFromSignerWithAddress(t *testing.T) {
	t.Parallel()
	key, err := crypto.GenerateEd25519PrivateKey()
	if err != nil {
		t.Fatalf("GenerateEd25519PrivateKey() error = %v", err)
	}

	// Custom address (e.g., after rotation)
	customAddr := AccountAddress{0x01}

	acc := FromSignerWithAddress(key, customAddr)

	if acc.Address() != customAddr {
		t.Error("Address should match custom address")
	}

	// But signing should still work
	msg := []byte("test")
	auth, err := acc.Sign(msg)
	if err != nil {
		t.Fatalf("Sign() error = %v", err)
	}
	if !auth.Verify(msg) {
		t.Error("Signature verification failed")
	}
}

func TestAccountString(t *testing.T) {
	t.Parallel()
	acc, err := NewEd25519()
	if err != nil {
		t.Fatalf("NewEd25519() error = %v", err)
	}

	str := acc.String()
	if str == "" {
		t.Error("String() returned empty string")
	}

	// Verify format contains "Account{" prefix and the account address
	addrStr := acc.Address().String()
	if !bytes.Contains([]byte(str), []byte("Account{")) {
		t.Error("String() should contain 'Account{'")
	}
	if !bytes.Contains([]byte(str), []byte(addrStr)) {
		t.Errorf("String() should contain the account address %s, got: %s", addrStr, str)
	}
}

func TestSimulationAuthenticator(t *testing.T) {
	t.Parallel()
	acc, err := NewEd25519()
	if err != nil {
		t.Fatalf("NewEd25519() error = %v", err)
	}

	auth := acc.SimulationAuthenticator()
	if auth == nil {
		t.Fatal("SimulationAuthenticator() returned nil")
	}

	// Ed25519 accounts should produce Ed25519 authenticator variant
	if auth.Variant != crypto.AccountAuthenticatorEd25519 {
		t.Errorf("Expected variant %d (Ed25519), got %d", crypto.AccountAuthenticatorEd25519, auth.Variant)
	}

	// The authenticator should contain a valid public key
	pubKey := auth.PubKey()
	if pubKey == nil {
		t.Error("SimulationAuthenticator should contain a public key")
	}
}

func TestAccountSignMessage(t *testing.T) {
	t.Parallel()
	acc, err := NewEd25519()
	if err != nil {
		t.Fatalf("NewEd25519() error = %v", err)
	}

	msg := []byte("test message")
	sig, err := acc.SignMessage(msg)
	if err != nil {
		t.Fatalf("SignMessage() error = %v", err)
	}
	if sig == nil {
		t.Fatal("SignMessage() returned nil signature")
	}

	// Verify the signature is non-empty
	sigBytes := sig.Bytes()
	if len(sigBytes) == 0 {
		t.Error("Signature bytes should not be empty")
	}

	// Verify the signature actually verifies against the message using the public key
	pubKey := acc.PubKey()
	if pubKey == nil {
		t.Fatal("PubKey() returned nil")
	}
	verifyingKey, ok := pubKey.(crypto.VerifyingKey)
	if !ok {
		t.Fatal("PubKey() should implement VerifyingKey")
	}
	if !verifyingKey.Verify(msg, sig) {
		t.Error("Signature should verify against the original message")
	}
}

func TestAccountPubKey(t *testing.T) {
	t.Parallel()
	acc, err := NewEd25519()
	if err != nil {
		t.Fatalf("NewEd25519() error = %v", err)
	}

	pubKey := acc.PubKey()
	if pubKey == nil {
		t.Fatal("PubKey() returned nil")
	}

	// Public key should have non-empty bytes
	pubKeyBytes := pubKey.Bytes()
	if len(pubKeyBytes) == 0 {
		t.Error("PubKey().Bytes() should not be empty")
	}

	// The auth key derived from the public key should match the account's auth key
	derivedAuthKey := pubKey.AuthKey()
	accountAuthKey := acc.AuthKey()
	if !bytes.Equal(derivedAuthKey[:], accountAuthKey[:]) {
		t.Error("PubKey().AuthKey() should match account AuthKey()")
	}

	// Calling PubKey() again should return a consistent result
	pubKey2 := acc.PubKey()
	if !bytes.Equal(pubKey.Bytes(), pubKey2.Bytes()) {
		t.Error("PubKey() should return consistent results")
	}
}

func TestAccountSigner(t *testing.T) {
	t.Parallel()
	acc, err := NewEd25519()
	if err != nil {
		t.Fatalf("NewEd25519() error = %v", err)
	}

	signer := acc.Signer()
	if signer == nil {
		t.Fatal("Signer() returned nil")
	}

	// Verify that the signer can sign and the result verifies
	msg := []byte("test")
	auth, err := signer.Sign(msg)
	if err != nil {
		t.Fatalf("Signer.Sign() error = %v", err)
	}
	if auth == nil {
		t.Fatal("Signer.Sign() returned nil authenticator")
	}
	if !auth.Verify(msg) {
		t.Error("Signer.Sign() authenticator should verify against original message")
	}

	// The signer's auth key should match the account's auth key
	signerAuthKey := signer.AuthKey()
	accountAuthKey := acc.AuthKey()
	if !bytes.Equal(signerAuthKey[:], accountAuthKey[:]) {
		t.Error("Signer().AuthKey() should match account AuthKey()")
	}
}

func TestNewEd25519SingleKey(t *testing.T) {
	t.Parallel()
	acc, err := NewEd25519SingleKey()
	if err != nil {
		t.Fatalf("NewEd25519SingleKey() error = %v", err)
	}

	// Verify the account works
	msg := []byte("test message")
	auth, err := acc.Sign(msg)
	if err != nil {
		t.Fatalf("Sign() error = %v", err)
	}
	if auth == nil {
		t.Error("Sign() returned nil authenticator")
	}
	if !auth.Verify(msg) {
		t.Error("Signature verification failed")
	}
}

func TestAccountToAIP80(t *testing.T) {
	t.Parallel()
	acc, err := NewEd25519()
	if err != nil {
		t.Fatalf("NewEd25519() error = %v", err)
	}

	aip80, err := acc.ToAIP80()
	if err != nil {
		t.Fatalf("ToAIP80() error = %v", err)
	}
	if aip80 == "" {
		t.Error("ToAIP80() returned empty string")
	}

	// Should be able to recreate the account from AIP-80
	acc2, err := FromAIP80(aip80)
	if err != nil {
		t.Fatalf("FromAIP80() error = %v", err)
	}

	if !bytes.Equal(acc.AuthKey()[:], acc2.AuthKey()[:]) {
		t.Error("Round-trip failed: AuthKey mismatch")
	}
}

func TestSecp256k1ToAIP80_Supported(t *testing.T) {
	t.Parallel()
	acc, err := NewSecp256k1()
	if err != nil {
		t.Fatalf("NewSecp256k1() error = %v", err)
	}

	// Secp256k1 wrapped in SingleSigner now exports correctly by unwrapping
	// the inner private key.
	aip80Key, err := acc.ToAIP80()
	if err != nil {
		t.Fatalf("ToAIP80() error = %v", err)
	}
	if !strings.HasPrefix(aip80Key, "secp256k1-priv-") {
		t.Errorf("expected secp256k1-priv- prefix, got %q", aip80Key)
	}
}

func TestFromPrivateKeyHex_Ed25519(t *testing.T) {
	t.Parallel()

	// Create an Ed25519 account first
	original, err := NewEd25519()
	if err != nil {
		t.Fatalf("NewEd25519() error = %v", err)
	}

	// Get the private key hex
	privateKeyHex := original.signer.(*crypto.Ed25519PrivateKey).ToHex()

	// Recreate from hex
	acc, err := FromPrivateKeyHex(privateKeyHex)
	if err != nil {
		t.Fatalf("FromPrivateKeyHex() error = %v", err)
	}

	if !bytes.Equal(original.AuthKey()[:], acc.AuthKey()[:]) {
		t.Error("AuthKey mismatch after FromPrivateKeyHex")
	}
}

func TestFromPrivateKeyHex_Secp256k1(t *testing.T) {
	t.Parallel()

	// Create a Secp256k1 account
	secpKey, err := crypto.GenerateSecp256k1Key()
	if err != nil {
		t.Fatalf("GenerateSecp256k1Key() error = %v", err)
	}

	privateKeyHex := secpKey.ToHex()

	// Recreate from hex
	acc, err := FromPrivateKeyHex(privateKeyHex)
	if err != nil {
		t.Fatalf("FromPrivateKeyHex() error = %v", err)
	}
	if acc == nil {
		t.Fatal("FromPrivateKeyHex returned nil account")
	}

	// Verify the reconstructed account can sign and verify
	msg := []byte("secp256k1 roundtrip test")
	auth, err := acc.Sign(msg)
	if err != nil {
		t.Fatalf("Sign() error = %v", err)
	}
	if !auth.Verify(msg) {
		t.Error("Signature from reconstructed Secp256k1 account should verify")
	}
}

func TestFromPrivateKeyHex_Invalid(t *testing.T) {
	t.Parallel()

	// Test with invalid hex
	_, err := FromPrivateKeyHex("not-valid-hex")
	if err == nil {
		t.Error("Expected error for invalid hex")
	}

	// Test with too short hex
	_, err = FromPrivateKeyHex("0x1234")
	if err == nil {
		t.Error("Expected error for too short hex")
	}
}

func TestFromAIP80_Ed25519(t *testing.T) {
	t.Parallel()

	// Create an Ed25519 account
	original, err := NewEd25519()
	if err != nil {
		t.Fatalf("NewEd25519() error = %v", err)
	}

	aip80Key, err := original.ToAIP80()
	if err != nil {
		t.Fatalf("ToAIP80() error = %v", err)
	}

	// Parse it back
	acc, err := FromAIP80(aip80Key)
	if err != nil {
		t.Fatalf("FromAIP80() error = %v", err)
	}

	if !bytes.Equal(original.AuthKey()[:], acc.AuthKey()[:]) {
		t.Error("AuthKey mismatch after FromAIP80")
	}
}

func TestFromAIP80_Secp256k1(t *testing.T) {
	t.Parallel()

	// Create a Secp256k1 key and format it as AIP-80 manually
	secpKey, err := crypto.GenerateSecp256k1Key()
	if err != nil {
		t.Fatalf("GenerateSecp256k1Key() error = %v", err)
	}

	aip80Key, err := crypto.FormatPrivateKey(secpKey.Bytes(), crypto.PrivateKeyVariantSecp256k1)
	if err != nil {
		t.Fatalf("FormatPrivateKey() error = %v", err)
	}

	// Parse it
	acc, err := FromAIP80(aip80Key)
	if err != nil {
		t.Fatalf("FromAIP80() error = %v", err)
	}
	if acc == nil {
		t.Fatal("FromAIP80 returned nil account")
	}

	// Verify the reconstructed account can sign and verify
	msg := []byte("secp256k1 aip80 roundtrip test")
	auth, err := acc.Sign(msg)
	if err != nil {
		t.Fatalf("Sign() error = %v", err)
	}
	if !auth.Verify(msg) {
		t.Error("Signature from AIP-80 Secp256k1 account should verify")
	}
}

func TestToAIP80_Secp256k1RoundTrip(t *testing.T) {
	t.Parallel()

	// Secp256k1 accounts wrap the key in a SingleSigner. ToAIP80 must unwrap
	// it rather than failing (which was the previous behavior).
	original, err := NewSecp256k1()
	if err != nil {
		t.Fatalf("NewSecp256k1() error = %v", err)
	}

	aip80Key, err := original.ToAIP80()
	if err != nil {
		t.Fatalf("ToAIP80() error = %v", err)
	}
	if !strings.HasPrefix(aip80Key, "secp256k1-priv-") {
		t.Errorf("expected secp256k1-priv- prefix, got %q", aip80Key)
	}

	acc, err := FromAIP80(aip80Key)
	if err != nil {
		t.Fatalf("FromAIP80() error = %v", err)
	}
	if !bytes.Equal(original.AuthKey()[:], acc.AuthKey()[:]) {
		t.Error("AuthKey mismatch after ToAIP80/FromAIP80 round trip")
	}
}

func TestToAIP80_Ed25519SingleKeyRoundTrip(t *testing.T) {
	t.Parallel()

	// Ed25519 created via the SingleKey scheme is also wrapped in a
	// SingleSigner and must export correctly.
	original, err := NewEd25519SingleKey()
	if err != nil {
		t.Fatalf("NewEd25519SingleKey() error = %v", err)
	}

	aip80Key, err := original.ToAIP80()
	if err != nil {
		t.Fatalf("ToAIP80() error = %v", err)
	}
	if !strings.HasPrefix(aip80Key, "ed25519-priv-") {
		t.Errorf("expected ed25519-priv- prefix, got %q", aip80Key)
	}

	acc, err := FromAIP80(aip80Key)
	if err != nil {
		t.Fatalf("FromAIP80() error = %v", err)
	}
	// FromAIP80 reconstructs an Ed25519 account using the legacy scheme, so
	// the auth keys differ; the underlying private key bytes are what matter.
	reExported, err := acc.ToAIP80()
	if err != nil {
		t.Fatalf("ToAIP80() (reconstructed) error = %v", err)
	}
	if reExported != aip80Key {
		t.Errorf("private key changed across round trip: %q != %q", reExported, aip80Key)
	}
}

func TestFromAIP80_InvalidPrefix(t *testing.T) {
	t.Parallel()

	_, err := FromAIP80("invalid-prefix-0x1234")
	if err == nil {
		t.Error("Expected error for invalid AIP-80 prefix")
	}
}

func TestFromAIP80_InvalidFormat(t *testing.T) {
	t.Parallel()

	// Valid prefix but invalid key data
	_, err := FromAIP80("ed25519-priv-invalid")
	if err == nil {
		t.Error("Expected error for invalid key data")
	}
}

func TestFromAIP80_TooShort(t *testing.T) {
	t.Parallel()

	// Too short for any key type
	_, err := FromAIP80("short")
	if err == nil {
		t.Error("Expected error for too short input")
	}
}

func TestNewEd25519_DeterministicWithBadReader(t *testing.T) {
	t.Parallel()

	// Passing a reader with insufficient bytes should produce an error
	shortReader := bytes.NewReader([]byte{1, 2, 3}) // only 3 bytes, need 32
	_, err := NewEd25519(shortReader)
	if err == nil {
		t.Error("NewEd25519() with insufficient reader should return an error")
	}
}

func TestNewSecp256k1_Valid(t *testing.T) {
	t.Parallel()
	acc, err := NewSecp256k1()
	if err != nil {
		t.Fatalf("NewSecp256k1() error = %v", err)
	}
	if acc == nil {
		t.Fatal("NewSecp256k1() returned nil account")
	}

	// Verify address is populated
	addr := acc.Address()
	var zeroAddr [32]byte
	if bytes.Equal(addr[:], zeroAddr[:]) {
		t.Error("Account address is empty")
	}

	// Verify signing and verification work end-to-end
	msg := []byte("secp256k1 test message")
	auth, err := acc.Sign(msg)
	if err != nil {
		t.Fatalf("Sign() error = %v", err)
	}
	if !auth.Verify(msg) {
		t.Error("Secp256k1 signature verification failed")
	}

	// Verify it uses SingleSender authenticator (since Secp256k1 uses SingleKey scheme)
	if auth.Variant != crypto.AccountAuthenticatorSingleSender {
		t.Errorf("Expected variant %d (SingleSender), got %d", crypto.AccountAuthenticatorSingleSender, auth.Variant)
	}
}

func TestAccount_String(t *testing.T) {
	t.Parallel()

	acc, err := NewEd25519()
	if err != nil {
		t.Fatalf("NewEd25519() error = %v", err)
	}

	str := acc.String()
	if str == "" {
		t.Error("String() returned empty")
	}
	if !bytes.Contains([]byte(str), []byte("Account{")) {
		t.Error("String() should contain 'Account{'")
	}

	// Verify the address is present in the string representation
	addrStr := acc.Address().String()
	if !bytes.Contains([]byte(str), []byte(addrStr)) {
		t.Errorf("String() should contain the account address %s, got: %s", addrStr, str)
	}

	// Verify the expected format: "Account{address: 0x...}"
	expected := "Account{address: " + addrStr + "}"
	if str != expected {
		t.Errorf("String() format mismatch: expected %q, got %q", expected, str)
	}
}

func TestNewSlhDsaSha2128s(t *testing.T) {
	t.Parallel()
	acc, err := NewSlhDsaSha2128s()
	if err != nil {
		t.Fatalf("NewSlhDsaSha2128s() error = %v", err)
	}

	authKey := acc.AuthKey()
	addr := acc.Address()
	if !bytes.Equal(addr[:], authKey[:]) {
		t.Error("Address should equal AuthKey for new SLH-DSA account")
	}

	msg := []byte("slh-dsa test message")
	auth, err := acc.Sign(msg)
	if err != nil {
		t.Fatalf("Sign() error = %v", err)
	}
	if auth.Variant != crypto.AccountAuthenticatorSingleSender {
		t.Errorf("Expected variant %d (SingleSender), got %d", crypto.AccountAuthenticatorSingleSender, auth.Variant)
	}
	if !auth.Verify(msg) {
		t.Error("SLH-DSA signature verification failed")
	}
	if auth.Verify([]byte("wrong message")) {
		t.Error("SLH-DSA signature should not verify for wrong message")
	}

	simAuth := acc.SimulationAuthenticator()
	if simAuth == nil {
		t.Fatal("SimulationAuthenticator() returned nil")
	}
	if simAuth.Variant != crypto.AccountAuthenticatorSingleSender {
		t.Errorf("Expected simulation variant %d (SingleSender), got %d", crypto.AccountAuthenticatorSingleSender, simAuth.Variant)
	}
	if got, want := len(simAuth.Signature().Bytes()), len(auth.Signature().Bytes()); got != want {
		t.Errorf("Expected simulation signature BCS length %d, got %d", want, got)
	}
	simAnySig, ok := simAuth.Signature().(*crypto.AnySignature)
	if !ok {
		t.Fatalf("Expected simulation signature to be *crypto.AnySignature, got %T", simAuth.Signature())
	}
	if got := len(simAnySig.Signature.Bytes()); got != crypto.SlhDsaSignatureSize {
		t.Errorf("Expected inner SLH-DSA simulation signature length %d, got %d", crypto.SlhDsaSignatureSize, got)
	}
	if simAuth.Verify(msg) {
		t.Error("Simulation authenticator must not verify")
	}
}

func TestNewSlhDsaSha2128sDeterministic(t *testing.T) {
	t.Parallel()
	seed := make([]byte, crypto.SlhDsaPrivateKeySize)
	for i := range seed {
		seed[i] = byte(i)
	}

	acc1, err := NewSlhDsaSha2128s(bytes.NewReader(seed))
	if err != nil {
		t.Fatalf("NewSlhDsaSha2128s() error = %v", err)
	}
	acc2, err := NewSlhDsaSha2128s(bytes.NewReader(seed))
	if err != nil {
		t.Fatalf("NewSlhDsaSha2128s() second call error = %v", err)
	}
	if acc1.Address() != acc2.Address() {
		t.Error("Deterministic SLH-DSA accounts should have same address")
	}

	// Cross-SDK seed vector (0x00..0x2f) from aptos-ts-sdk#1000.
	const wantAddr = "0x3b1d2b05c33c7769bc4728a66ef23ed5ac3f50a08166a6bbecf73cc2856b2b22"
	if got := acc1.Address().String(); got != wantAddr {
		t.Errorf("Deterministic SLH-DSA address = %s, want %s", got, wantAddr)
	}

	if _, err := NewSlhDsaSha2128s(bytes.NewReader([]byte{1, 2, 3})); err == nil {
		t.Error("NewSlhDsaSha2128s() with insufficient reader should return an error")
	}
}

func TestFromSlhDsaSha2128sPrivateKey(t *testing.T) {
	t.Parallel()
	seed := make([]byte, crypto.SlhDsaPrivateKeySize)
	for i := range seed {
		seed[i] = byte(i)
	}

	acc, err := FromSlhDsaSha2128sPrivateKey(seed)
	if err != nil {
		t.Fatalf("FromSlhDsaSha2128sPrivateKey() error = %v", err)
	}
	const wantAddr = "0x3b1d2b05c33c7769bc4728a66ef23ed5ac3f50a08166a6bbecf73cc2856b2b22"
	if got := acc.Address().String(); got != wantAddr {
		t.Errorf("Address = %s, want %s", got, wantAddr)
	}

	if _, err := FromSlhDsaSha2128sPrivateKey([]byte{1, 2, 3}); err == nil {
		t.Error("Expected error for invalid SLH-DSA private key length")
	}
}

func TestFromPrivateKeyHex_SlhDsaSha2128s(t *testing.T) {
	t.Parallel()
	const seedHex = "0x000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f202122232425262728292a2b2c2d2e2f"
	const wantAddr = "0x3b1d2b05c33c7769bc4728a66ef23ed5ac3f50a08166a6bbecf73cc2856b2b22"

	acc, err := FromPrivateKeyHex(seedHex)
	if err != nil {
		t.Fatalf("FromPrivateKeyHex() error = %v", err)
	}
	if got := acc.Address().String(); got != wantAddr {
		t.Errorf("Address = %s, want %s", got, wantAddr)
	}

	msg := []byte("hello aptos")
	auth, err := acc.Sign(msg)
	if err != nil {
		t.Fatalf("Sign() error = %v", err)
	}
	if !auth.Verify(msg) {
		t.Error("Signature from hex-imported SLH-DSA account should verify")
	}
}

func TestToAIP80_SlhDsaSha2128sRoundTrip(t *testing.T) {
	t.Parallel()
	const wantAIP80 = "slh-dsa-sha2-128s-priv-0x000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f202122232425262728292a2b2c2d2e2f"
	const wantAddr = "0x3b1d2b05c33c7769bc4728a66ef23ed5ac3f50a08166a6bbecf73cc2856b2b22"

	acc, err := FromAIP80(wantAIP80)
	if err != nil {
		t.Fatalf("FromAIP80() error = %v", err)
	}
	if got := acc.Address().String(); got != wantAddr {
		t.Errorf("Address = %s, want %s", got, wantAddr)
	}

	aip80, err := acc.ToAIP80()
	if err != nil {
		t.Fatalf("ToAIP80() error = %v", err)
	}
	if aip80 != wantAIP80 {
		t.Errorf("ToAIP80() = %q, want %q", aip80, wantAIP80)
	}

	// Random account round-trip.
	randomAcc, err := NewSlhDsaSha2128s()
	if err != nil {
		t.Fatalf("NewSlhDsaSha2128s() error = %v", err)
	}
	exported, err := randomAcc.ToAIP80()
	if err != nil {
		t.Fatalf("ToAIP80() error = %v", err)
	}
	if !strings.HasPrefix(exported, "slh-dsa-sha2-128s-priv-") {
		t.Errorf("expected slh-dsa-sha2-128s-priv- prefix, got %q", exported)
	}
	restored, err := FromAIP80(exported)
	if err != nil {
		t.Fatalf("FromAIP80() error = %v", err)
	}
	if restored.Address() != randomAcc.Address() {
		t.Error("Address mismatch after SLH-DSA ToAIP80/FromAIP80 round trip")
	}
}

func TestFromSignerRejectsUninitializedKeys(t *testing.T) {
	t.Parallel()
	if _, err := FromSigner(crypto.NewSingleSigner(&crypto.SlhDsaPrivateKey{})); err == nil {
		t.Error("FromSigner accepted a zero-value SLH-DSA key")
	}

	cleared, err := crypto.GenerateSlhDsaPrivateKey()
	if err != nil {
		t.Fatal(err)
	}
	cleared.Clear()
	if _, err := FromSigner(crypto.NewSingleSigner(cleared)); err == nil {
		t.Error("FromSigner accepted a cleared SLH-DSA key")
	}

	if _, err := FromSigner(crypto.NewSingleSigner(&crypto.MlDsa44PrivateKey{})); err == nil {
		t.Error("FromSigner accepted a zero-value ML-DSA-44 key")
	}

	clearedMl, err := crypto.GenerateMlDsa44PrivateKey()
	if err != nil {
		t.Fatal(err)
	}
	clearedMl.Clear()
	if _, err := FromSigner(crypto.NewSingleSigner(clearedMl)); err == nil {
		t.Error("FromSigner accepted a cleared ML-DSA-44 key")
	}

	if _, err := FromSigner(nil); err == nil {
		t.Error("FromSigner accepted a nil signer")
	}
}

func TestMlDsa44AccountAndAIP80RoundTrip(t *testing.T) {
	t.Parallel()
	const wantAIP80 = "ml-dsa-44-priv-0x000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f"

	acc, err := FromAIP80(wantAIP80)
	if err != nil {
		t.Fatalf("FromAIP80() error = %v", err)
	}

	aip80, err := acc.ToAIP80()
	if err != nil {
		t.Fatalf("ToAIP80() error = %v", err)
	}
	if aip80 != wantAIP80 {
		t.Errorf("ToAIP80() = %q, want %q", aip80, wantAIP80)
	}

	// FromPrivateKeyHex must also detect AIP-80 ML-DSA-44 keys.
	accFromHex, err := FromPrivateKeyHex(wantAIP80)
	if err != nil {
		t.Fatalf("FromPrivateKeyHex(AIP80) error = %v", err)
	}
	if accFromHex.Address() != acc.Address() {
		t.Errorf("Address mismatch: %s != %s", accFromHex.Address(), acc.Address())
	}

	// FromMlDsa44PrivateKey from raw 32-byte seed.
	seedBytes := make([]byte, crypto.MlDsa44PrivateKeySize)
	for i := range seedBytes {
		seedBytes[i] = byte(i)
	}
	accFromBytes, err := FromMlDsa44PrivateKey(seedBytes)
	if err != nil {
		t.Fatalf("FromMlDsa44PrivateKey() error = %v", err)
	}
	if accFromBytes.Address() != acc.Address() {
		t.Errorf("Address mismatch: %s != %s", accFromBytes.Address(), acc.Address())
	}

	// Reject wrong length seed.
	if _, err := FromMlDsa44PrivateKey(seedBytes[:16]); err == nil {
		t.Error("expected error for 16-byte ML-DSA-44 private key")
	}

	// Strict AIP-80 requires literal lowercase "0x" immediately after "ml-dsa-44-priv-".
	for _, badAIP80 := range []string{
		"ml-dsa-44-priv-000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f",
		"ml-dsa-44-priv-0X000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f",
		"ml-dsa-44-priv- 0x000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f",
	} {
		if _, err := FromAIP80(badAIP80); err == nil {
			t.Errorf("FromAIP80(%q) expected error for non-canonical ML-DSA-44 AIP-80", badAIP80)
		}
	}

	// Random account round-trip and sign/verify.
	randomAcc, err := NewMlDsa44()
	if err != nil {
		t.Fatalf("NewMlDsa44() error = %v", err)
	}
	msg := []byte("hello ml-dsa-44 v2 account")
	auth, err := randomAcc.Sign(msg)
	if err != nil {
		t.Fatalf("Sign() error = %v", err)
	}
	if !auth.Verify(msg) {
		t.Error("Signature from NewMlDsa44 account should verify")
	}
	exported, err := randomAcc.ToAIP80()
	if err != nil {
		t.Fatalf("ToAIP80() error = %v", err)
	}
	if !strings.HasPrefix(exported, "ml-dsa-44-priv-") {
		t.Errorf("expected ml-dsa-44-priv- prefix, got %q", exported)
	}
	restored, err := FromAIP80(exported)
	if err != nil {
		t.Fatalf("FromAIP80() error = %v", err)
	}
	if restored.Address() != randomAcc.Address() {
		t.Error("Address mismatch after ML-DSA-44 ToAIP80/FromAIP80 round trip")
	}
}

// customAuthKeySigner is a custom crypto.Signer (not one of the SDK's own
// signers) that reports a fixed authentication key.
type customAuthKeySigner struct {
	crypto.Signer
	authKey *crypto.AuthenticationKey
}

func (c *customAuthKeySigner) AuthKey() *crypto.AuthenticationKey { return c.authKey }

func TestFromSignerCustomSigner(t *testing.T) {
	t.Parallel()
	key, err := crypto.GenerateEd25519PrivateKey()
	if err != nil {
		t.Fatal(err)
	}

	// Custom signers are trusted to report their own authentication key.
	authKey := &crypto.AuthenticationKey{}
	authKey[31] = 0x42
	acc, err := FromSigner(&customAuthKeySigner{Signer: key, authKey: authKey})
	if err != nil {
		t.Fatalf("FromSigner(custom) error = %v", err)
	}
	if !bytes.Equal(acc.Address().Bytes(), authKey[:]) {
		t.Errorf("address = %x, want %x", acc.Address().Bytes(), authKey[:])
	}

	// ... but a nil authentication key is rejected.
	if _, err := FromSigner(&customAuthKeySigner{Signer: key}); err == nil || !strings.Contains(err.Error(), "authentication key is nil") {
		t.Errorf("FromSigner(nil auth key) error = %v, want authentication key is nil", err)
	}
}
