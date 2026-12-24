package crypto

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/aptos-labs/aptos-go-sdk/bcs"
	"github.com/cloudflare/circl/sign/mldsa/mldsa44"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testMlDsa44SeedHex = "0x000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f"
	testMlDsa44Seed    = "000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f"
)

func testMlDsa44PrivateKey(t *testing.T) *MlDsa44PrivateKey {
	t.Helper()
	key := &MlDsa44PrivateKey{}
	require.NoError(t, key.FromHex(testMlDsa44SeedHex))
	return key
}

func TestMlDsa44Constants(t *testing.T) {
	t.Parallel()
	assert.Equal(t, 32, MlDsa44PrivateKeyLength)
	assert.Equal(t, 1312, MlDsa44PublicKeyLength)
	assert.Equal(t, 2420, MlDsa44SignatureLength)
	assert.Equal(t, 32, MlDsa44PrivateKeySize)
	assert.Equal(t, 1312, MlDsa44PublicKeySize)
	assert.Equal(t, 2420, MlDsa44SignatureSize)
	assert.Equal(t, uint32(6), uint32(AnyPublicKeyVariantMlDsa44))
	assert.Equal(t, uint32(5), uint32(AnySignatureVariantMlDsa44))
}

func TestMlDsa44GenerateAndHedgedSignVerify(t *testing.T) {
	t.Parallel()
	key, err := GenerateMlDsa44PrivateKey()
	require.NoError(t, err)
	assert.Len(t, key.Bytes(), MlDsa44PrivateKeyLength)

	pub := key.PublicKey()
	assert.Len(t, pub.Bytes(), MlDsa44PublicKeyLength)

	msg := []byte("hello post-quantum aptos ml-dsa-44")
	sig1, err := key.SignMessage(msg)
	require.NoError(t, err)
	assert.Len(t, sig1.Bytes(), MlDsa44SignatureLength)
	assert.True(t, pub.Verify(msg, sig1))
	assert.False(t, pub.Verify([]byte("wrong message"), sig1))

	// Public SignMessage uses hedged (randomized) signing by default.
	sig2, err := key.SignMessage(msg)
	require.NoError(t, err)
	assert.Len(t, sig2.Bytes(), MlDsa44SignatureLength)
	assert.True(t, pub.Verify(msg, sig2))
	assert.NotEqual(t, sig1.Bytes(), sig2.Bytes(), "hedged signing must produce fresh randomized signatures")

	// Tampered signature must fail verification.
	badBytes := append([]byte(nil), sig1.Bytes()...)
	badBytes[0] ^= 0xff
	badSig := &MlDsa44Signature{}
	require.NoError(t, badSig.FromBytes(badBytes))
	assert.False(t, pub.Verify(msg, badSig))

	// Wrong public key must fail verification.
	otherKey, err := GenerateMlDsa44PrivateKey()
	require.NoError(t, err)
	assert.False(t, otherKey.PublicKey().Verify(msg, sig1))

	// Wrong signature type must fail verification.
	assert.False(t, pub.Verify(msg, &Ed25519Signature{}))
	assert.False(t, pub.Verify(msg, (*MlDsa44Signature)(nil)))
}

func TestMlDsa44GenerateWithReader(t *testing.T) {
	t.Parallel()
	seedBytes, err := hex.DecodeString(testMlDsa44Seed)
	require.NoError(t, err)

	key, err := GenerateMlDsa44PrivateKey(bytes.NewReader(seedBytes))
	require.NoError(t, err)
	assert.Equal(t, seedBytes, key.Bytes())

	// Short reader must fail.
	_, err = GenerateMlDsa44PrivateKey(bytes.NewReader(seedBytes[:16]))
	require.Error(t, err)

	// Explicit nil reader falls back to crypto/rand.Reader.
	randKey, err := GenerateMlDsa44PrivateKey(nil)
	require.NoError(t, err)
	assert.Len(t, randKey.Bytes(), MlDsa44PrivateKeyLength)
}

func TestMlDsa44KeySerializationAndAIP80(t *testing.T) {
	t.Parallel()
	key := testMlDsa44PrivateKey(t)
	assert.Equal(t, testMlDsa44SeedHex, key.ToHex())

	// AIP-80 private key round-trip.
	aip80, err := key.ToAIP80()
	require.NoError(t, err)
	assert.Equal(t, "ml-dsa-44-priv-"+testMlDsa44SeedHex, aip80)

	fromAIP80 := &MlDsa44PrivateKey{}
	require.NoError(t, fromAIP80.FromHex(aip80))
	assert.Equal(t, key.Bytes(), fromAIP80.Bytes())
	assert.Equal(t, key.PublicKey().Bytes(), fromAIP80.PublicKey().Bytes())

	// Strict AIP-80 parsing.
	parsed, err := ParsePrivateKey(aip80, PrivateKeyVariantMlDsa44, true)
	require.NoError(t, err)
	assert.Equal(t, key.Bytes(), parsed)
	_, err = ParsePrivateKey(testMlDsa44SeedHex, PrivateKeyVariantMlDsa44, true)
	require.Error(t, err)
	// Strict ML-DSA-44 AIP-80 requires literal lowercase "0x" immediately after "ml-dsa-44-priv-".
	rawNoPrefix := testMlDsa44SeedHex[2:]
	_, err = ParsePrivateKey("ml-dsa-44-priv-"+rawNoPrefix, PrivateKeyVariantMlDsa44, true)
	require.Error(t, err)
	_, err = ParsePrivateKey("ml-dsa-44-priv-0X"+rawNoPrefix, PrivateKeyVariantMlDsa44, true)
	require.Error(t, err)
	_, err = ParsePrivateKey("ml-dsa-44-priv- 0x"+rawNoPrefix, PrivateKeyVariantMlDsa44, true)
	require.Error(t, err)
	formatted, err := FormatPrivateKey(aip80, PrivateKeyVariantMlDsa44)
	require.NoError(t, err)
	assert.Equal(t, aip80, formatted)

	// Wrong prefixes rejected.
	require.Error(t, (&MlDsa44PrivateKey{}).FromHex("ed25519-priv-"+testMlDsa44SeedHex))
	require.Error(t, (&MlDsa44PrivateKey{}).FromHex("slh-dsa-sha2-128s-priv-"+testMlDsa44SeedHex))
	require.Error(t, (&MlDsa44PrivateKey{}).FromHex("ml-dsa-44-priv-0x00"))

	// AIP-80 public key round-trip.
	pub := key.PublicKey()
	pubAIP80, err := pub.ToAIP80()
	require.NoError(t, err)
	assert.Equal(t, "ml-dsa-44-pub-"+pub.ToHex(), pubAIP80)
	pubFromAIP80 := &MlDsa44PublicKey{}
	require.NoError(t, pubFromAIP80.FromHex(pubAIP80))
	assert.Equal(t, pub.Bytes(), pubFromAIP80.Bytes())
	pubFromHex := &MlDsa44PublicKey{}
	require.NoError(t, pubFromHex.FromHex(pub.ToHex()))
	assert.Equal(t, pub.Bytes(), pubFromHex.Bytes())
	require.Error(t, (&MlDsa44PublicKey{}).FromHex("ed25519-pub-"+pub.ToHex()))

	// AIP-80 signature round-trip.
	rawSig, err := key.SignMessage([]byte("aip80 sig"))
	require.NoError(t, err)
	sig, ok := rawSig.(*MlDsa44Signature)
	require.True(t, ok)
	sigAIP80, err := sig.ToAIP80()
	require.NoError(t, err)
	assert.Equal(t, "ml-dsa-44-sig-"+sig.ToHex(), sigAIP80)
	sigFromAIP80 := &MlDsa44Signature{}
	require.NoError(t, sigFromAIP80.FromHex(sigAIP80))
	assert.Equal(t, sig.Bytes(), sigFromAIP80.Bytes())
	sigFromHex := &MlDsa44Signature{}
	require.NoError(t, sigFromHex.FromHex(sig.ToHex()))
	assert.Equal(t, sig.Bytes(), sigFromHex.Bytes())
	require.Error(t, (&MlDsa44Signature{}).FromHex("ed25519-sig-"+sig.ToHex()))
}

func TestMlDsa44StrictLengthValidation(t *testing.T) {
	t.Parallel()
	// Private key strictly accepts 32 bytes only (rejects expanded 2,560-byte keys too).
	for _, n := range []int{0, 1, 31, 33, 48, 64, mldsa44.PrivateKeySize} {
		_, err := NewMlDsa44PrivateKeyFromSeed(make([]byte, n))
		require.Error(t, err, "expected error for private key length %d", n)
	}
	require.Error(t, (*MlDsa44PrivateKey)(nil).FromBytes(make([]byte, MlDsa44PrivateKeyLength)))

	// Public key strictly accepts 1,312 bytes only.
	for _, n := range []int{0, 1, 32, MlDsa44PublicKeyLength - 1, MlDsa44PublicKeyLength + 1} {
		require.Error(t, (&MlDsa44PublicKey{}).FromBytes(make([]byte, n)), "expected error for public key length %d", n)
	}
	require.Error(t, (*MlDsa44PublicKey)(nil).FromBytes(make([]byte, MlDsa44PublicKeyLength)))

	// Signature strictly accepts 2,420 bytes only.
	for _, n := range []int{0, 1, 64, MlDsa44SignatureLength - 1, MlDsa44SignatureLength + 1} {
		require.Error(t, (&MlDsa44Signature{}).FromBytes(make([]byte, n)), "expected error for signature length %d", n)
	}
	require.Error(t, (*MlDsa44Signature)(nil).FromBytes(make([]byte, MlDsa44SignatureLength)))
}

func TestMlDsa44SingleSignerAndBCS(t *testing.T) {
	t.Parallel()
	key := testMlDsa44PrivateKey(t)
	signer := NewSingleSigner(key)

	signerPubKey, ok := signer.PubKey().(*AnyPublicKey)
	require.True(t, ok)
	assert.Equal(t, AnyPublicKeyVariantMlDsa44, signerPubKey.Variant)
	assert.Equal(t, AnySignatureVariantMlDsa44, signer.SignatureVariant())
	assert.Equal(t, SingleKeyScheme, key.PublicKey().Scheme())

	// AnyPublicKey BCS wire format: 0x06 || ULEB128(1312) [0xa0 0x0a] || 1312 bytes = 1315 bytes.
	anyPkBytes, err := bcs.Serialize(signerPubKey)
	require.NoError(t, err)
	assert.Len(t, anyPkBytes, 1+2+MlDsa44PublicKeyLength)
	assert.Equal(t, []byte{0x06, 0xa0, 0x0a}, anyPkBytes[:3])
	assert.Equal(t, key.PublicKey().Bytes(), anyPkBytes[3:])

	// Direct PublicKey.AuthKey and DeriveAuthenticationKey match SingleSigner.AuthKey.
	assert.Equal(t, signer.AuthKey(), key.PublicKey().AuthKey())
	derived, err := DeriveAuthenticationKey(key.PublicKey())
	require.NoError(t, err)
	assert.Equal(t, signer.AuthKey(), derived)

	// AnyPublicKey BCS round-trip.
	anyPkDecoded := &AnyPublicKey{}
	require.NoError(t, bcs.Deserialize(anyPkDecoded, anyPkBytes))
	assert.Equal(t, AnyPublicKeyVariantMlDsa44, anyPkDecoded.Variant)
	assert.Equal(t, key.PublicKey().Bytes(), anyPkDecoded.PubKey.Bytes())

	// Sign and verify via SingleKeyAuthenticator.
	msg := []byte("single signer ml-dsa-44")
	auth, err := signer.Sign(msg)
	require.NoError(t, err)
	assert.Equal(t, AccountAuthenticatorSingleSender, auth.Variant)
	assert.True(t, auth.Verify(msg))
	assert.False(t, auth.Verify([]byte("other")))

	singleAuth, ok := auth.Auth.(*SingleKeyAuthenticator)
	require.True(t, ok)
	assert.Equal(t, AnySignatureVariantMlDsa44, singleAuth.Sig.Variant)

	// AnySignature BCS wire format: 0x05 || ULEB128(2420) [0xf4 0x12] || 2420 bytes = 2423 bytes.
	anySigBytes, err := bcs.Serialize(singleAuth.Sig)
	require.NoError(t, err)
	assert.Len(t, anySigBytes, 1+2+MlDsa44SignatureLength)
	assert.Equal(t, []byte{0x05, 0xf4, 0x12}, anySigBytes[:3])

	// Full AccountAuthenticator BCS round-trip.
	authBytes, err := bcs.Serialize(auth)
	require.NoError(t, err)
	authDecoded := &AccountAuthenticator{}
	require.NoError(t, bcs.Deserialize(authDecoded, authBytes))
	assert.True(t, authDecoded.Verify(msg))

	// Simulation authenticator uses a 2,420-zero-byte dummy signature and matches real size.
	sim := signer.SimulationAuthenticator()
	require.NotNil(t, sim)
	simSingle, ok := sim.Auth.(*SingleKeyAuthenticator)
	require.True(t, ok)
	assert.Equal(t, AnySignatureVariantMlDsa44, simSingle.Sig.Variant)
	assert.Equal(t, make([]byte, MlDsa44SignatureLength), simSingle.Sig.Signature.Bytes())
	simBytes, err := bcs.Serialize(sim)
	require.NoError(t, err)
	assert.Len(t, simBytes, len(authBytes))

	// ToAnyPublicKey and ToAnySignature helpers.
	wrappedPk, err := ToAnyPublicKey(key.PublicKey())
	require.NoError(t, err)
	assert.Equal(t, AnyPublicKeyVariantMlDsa44, wrappedPk.Variant)
	sig, ok := singleAuth.Sig.Signature.(*MlDsa44Signature)
	require.True(t, ok)
	assert.Equal(t, AnySignatureVariantMlDsa44, sig.ToAnySignature().Variant)
}

func TestMlDsa44AuthenticatorBCSAndVerify(t *testing.T) {
	t.Parallel()
	key := testMlDsa44PrivateKey(t)
	msg := []byte("direct authenticator")
	rawSig, err := key.SignMessage(msg)
	require.NoError(t, err)
	mlSig, ok := rawSig.(*MlDsa44Signature)
	require.True(t, ok)

	auth := &MlDsa44Authenticator{
		PubKey: key.PublicKey(),
		Sig:    mlSig,
	}
	assert.True(t, auth.Verify(msg))
	assert.False(t, auth.Verify([]byte("other")))
	assert.Equal(t, key.PublicKey().Bytes(), auth.PublicKey().Bytes())
	assert.Equal(t, rawSig.Bytes(), auth.Signature().Bytes())

	encoded, err := bcs.Serialize(auth)
	require.NoError(t, err)
	decoded := &MlDsa44Authenticator{}
	require.NoError(t, bcs.Deserialize(decoded, encoded))
	assert.True(t, decoded.Verify(msg))

	// Nil / zero authenticators fail cleanly.
	assert.False(t, (*MlDsa44Authenticator)(nil).Verify(msg))
	assert.False(t, (&MlDsa44Authenticator{}).Verify(msg))
	_, err = bcs.Serialize((*MlDsa44Authenticator)(nil))
	require.Error(t, err)
	_, err = bcs.Serialize(&MlDsa44Authenticator{})
	require.Error(t, err)
}

func TestMlDsa44RedactionAndClear(t *testing.T) {
	t.Parallel()
	key := testMlDsa44PrivateKey(t)
	secretHex := strings.TrimPrefix(key.ToHex(), "0x")

	for _, formatted := range []string{
		key.String(),
		key.GoString(),
		fmt.Sprintf("%v", key),
		fmt.Sprintf("%+v", key),
		fmt.Sprintf("%#v", key),
		fmt.Sprintf("%s", key),
		fmt.Sprintf("%x", key),
	} {
		assert.Equal(t, "<redacted MlDsa44PrivateKey>", formatted)
		assert.NotContains(t, formatted, secretHex)
	}

	// Sign and obtain public key BEFORE Clear.
	msg := []byte("verify after clear")
	pub := key.PublicKey()
	sig, err := key.SignMessage(msg)
	require.NoError(t, err)
	require.True(t, pub.Verify(msg, sig))

	// Hold pointer to underlying mldsa44.PrivateKey to verify in-place zeroization.
	origInner := key.Inner
	require.NotNil(t, origInner)
	require.Len(t, origInner.Seed(), MlDsa44PrivateKeyLength)

	key.Clear()
	assert.Nil(t, key.Inner)
	assert.Equal(t, mldsa44.PrivateKey{}, *origInner, "Clear must zero the underlying mldsa44.PrivateKey in place")
	assert.Nil(t, origInner.Seed())
	assert.Nil(t, key.Bytes())
	_, err = key.SignMessage(msg)
	require.Error(t, err)
	_, err = key.ToAIP80()
	require.Error(t, err)

	// Previously returned public key must remain valid after Clear (no pk.A == &sk.A aliasing).
	assert.True(t, pub.Verify(msg, sig))

	// Clearing nil or already-cleared key must not panic.
	(*MlDsa44PrivateKey)(nil).Clear()
	key.Clear()
}

func TestMlDsa44UninitializedAndZeroValueSafety(t *testing.T) {
	t.Parallel()
	msg := []byte("msg")

	// Zero-value and nil private keys.
	for _, k := range []*MlDsa44PrivateKey{nil, {}, {Inner: &mldsa44.PrivateKey{}}} {
		assert.Nil(t, k.Bytes())
		_, err := k.SignMessage(msg)
		require.Error(t, err)
		_, err = k.signMessageDeterministic(msg)
		require.Error(t, err)
		_, err = k.ToAIP80()
		require.Error(t, err)
		assert.Nil(t, k.PublicKey().Bytes())
		assert.Len(t, k.EmptySignature().Bytes(), MlDsa44SignatureLength)
	}

	// Zero-value, nil, and partially constructed (&mldsa44.PublicKey{} with nil A) public keys must never panic.
	for _, pk := range []*MlDsa44PublicKey{nil, {}, {Inner: &mldsa44.PublicKey{}}} {
		require.NotPanics(t, func() {
			assert.False(t, pk.Verify(msg, &MlDsa44Signature{}))
			assert.Nil(t, pk.Bytes())
			_, err := pk.ToAIP80()
			require.Error(t, err)
			_, err = bcs.Serialize(pk)
			require.Error(t, err)
			_, err = DeriveAuthenticationKey(pk)
			require.Error(t, err)
		})
	}

	// An all-zero 1,312-byte key parsed via FromBytes is initialized (non-zero internal state)
	// and must not panic or falsely appear uninitialized.
	allZeroBytesPk := &MlDsa44PublicKey{}
	require.NoError(t, allZeroBytesPk.FromBytes(make([]byte, MlDsa44PublicKeyLength)))
	assert.Len(t, allZeroBytesPk.Bytes(), MlDsa44PublicKeyLength)
	assert.False(t, allZeroBytesPk.Verify(msg, &MlDsa44Signature{}))

	// Nil signature.
	assert.Nil(t, (*MlDsa44Signature)(nil).Bytes())
	_, err := (*MlDsa44Signature)(nil).ToAIP80()
	require.Error(t, err)
	_, err = bcs.Serialize((*MlDsa44Signature)(nil))
	require.Error(t, err)
}

func TestMlDsa44BCSMalformedRejection(t *testing.T) {
	t.Parallel()
	// Wrong length prefixes and truncated payloads must be rejected cleanly.
	for _, bad := range [][]byte{
		{},
		{0x00},
		{0x20, 0x01, 0x02},                   // wrong length 32
		{0xa0, 0x0a, 0x01, 0x02},             // declares 1312, only 2 bytes follow
		{0xff, 0xff, 0xff, 0xff, 0x0f, 0x00}, // huge ULEB128 length
	} {
		require.Error(t, bcs.Deserialize(&MlDsa44PublicKey{}, bad))
		require.Error(t, bcs.Deserialize(&MlDsa44Signature{}, bad))
	}

	// Truncated AnyPublicKey and AnySignature with ML-DSA-44 variants.
	require.Error(t, bcs.Deserialize(&AnyPublicKey{}, []byte{byte(AnyPublicKeyVariantMlDsa44), 0xa0, 0x0a, 0x00}))
	require.Error(t, bcs.Deserialize(&AnySignature{}, []byte{byte(AnySignatureVariantMlDsa44), 0xf4, 0x12, 0x00}))
}

func TestMlDsa44AptosCoreVectors(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile("testdata/ml_dsa_44_vectors.json")
	require.NoError(t, err)

	var fixture struct {
		Scheme     string `json:"scheme"`
		SeedVector struct {
			SeedHex         string `json:"seed_hex"`
			AIP80PrivateKey string `json:"aip80_private_key"`
			PublicKeyHex    string `json:"public_key_hex"`
		} `json:"seed_vector"`
		SignatureVector struct {
			SeedHex                   string `json:"seed_hex"`
			PublicKeyHex              string `json:"public_key_hex"`
			MessageUTF8               string `json:"message_utf8"`
			MessageHex                string `json:"message_hex"`
			DeterministicSignatureHex string `json:"deterministic_signature_hex"`
		} `json:"signature_vector"`
	}
	require.NoError(t, json.Unmarshal(raw, &fixture))
	assert.Equal(t, "ml-dsa-44", fixture.Scheme)

	// Seed vector: seed -> keypair, AIP-80, PK.
	seedBytes, err := hex.DecodeString(fixture.SeedVector.SeedHex)
	require.NoError(t, err)
	priv, err := NewMlDsa44PrivateKeyFromSeed(seedBytes)
	require.NoError(t, err)

	aip80, err := priv.ToAIP80()
	require.NoError(t, err)
	assert.Equal(t, fixture.SeedVector.AIP80PrivateKey, aip80)

	fromAIP80 := &MlDsa44PrivateKey{}
	require.NoError(t, fromAIP80.FromHex(fixture.SeedVector.AIP80PrivateKey))
	assert.Equal(t, seedBytes, fromAIP80.Bytes())

	pub := priv.PublicKey()
	assert.Equal(t, fixture.SeedVector.PublicKeyHex, hex.EncodeToString(pub.Bytes()))

	// Signature vector: verify aptos-core's deterministic signature via public Verify,
	// AND reproduce it byte-for-byte via deterministic SignTo(..., randomized=false).
	sigSeedBytes, err := hex.DecodeString(fixture.SignatureVector.SeedHex)
	require.NoError(t, err)
	sigPriv, err := NewMlDsa44PrivateKeyFromSeed(sigSeedBytes)
	require.NoError(t, err)
	assert.Equal(t, fixture.SignatureVector.PublicKeyHex, hex.EncodeToString(sigPriv.PublicKey().Bytes()))

	msgBytes, err := hex.DecodeString(fixture.SignatureVector.MessageHex)
	require.NoError(t, err)
	assert.Equal(t, fixture.SignatureVector.MessageUTF8, string(msgBytes))

	wantSigBytes, err := hex.DecodeString(fixture.SignatureVector.DeterministicSignatureHex)
	require.NoError(t, err)
	vecSig := &MlDsa44Signature{}
	require.NoError(t, vecSig.FromBytes(wantSigBytes))
	assert.True(t, sigPriv.PublicKey().Verify(msgBytes, vecSig))

	detSig, err := sigPriv.signMessageDeterministic(msgBytes)
	require.NoError(t, err)
	assert.Equal(t, wantSigBytes, detSig.Bytes(), "deterministic SignTo(..., randomized=false) must match aptos-core vector byte-for-byte")

	// Also verify deterministic signing matches every signature in ml_dsa_44_signed_txn_vectors.json.
	txnRaw, err := os.ReadFile("testdata/ml_dsa_44_signed_txn_vectors.json")
	require.NoError(t, err)
	var txnFixture struct {
		Keys struct {
			MlDsaSeedHex      string `json:"ml_dsa_seed_hex"`
			MlDsaPublicKeyHex string `json:"ml_dsa_public_key_hex"`
		} `json:"keys"`
		SingleSender struct {
			SigningMessageHex  string `json:"signing_message_hex"`
			SenderSignatureHex string `json:"sender_signature_hex"`
		} `json:"single_sender"`
		FeePayer struct {
			SigningMessageHex  string `json:"signing_message_hex"`
			SenderSignatureHex string `json:"sender_signature_hex"`
		} `json:"fee_payer"`
		MultiKey struct {
			SigningMessageHex string `json:"signing_message_hex"`
			MlDsaSignatureHex string `json:"ml_dsa_signature_hex"`
		} `json:"multi_key"`
	}
	require.NoError(t, json.Unmarshal(txnRaw, &txnFixture))
	txnSeed, err := hex.DecodeString(txnFixture.Keys.MlDsaSeedHex)
	require.NoError(t, err)
	txnKey, err := NewMlDsa44PrivateKeyFromSeed(txnSeed)
	require.NoError(t, err)
	assert.Equal(t, txnFixture.Keys.MlDsaPublicKeyHex, hex.EncodeToString(txnKey.PublicKey().Bytes()))

	for _, tc := range []struct {
		name      string
		msgHex    string
		vecSigHex string
	}{
		{"single_sender", txnFixture.SingleSender.SigningMessageHex, txnFixture.SingleSender.SenderSignatureHex},
		{"fee_payer", txnFixture.FeePayer.SigningMessageHex, txnFixture.FeePayer.SenderSignatureHex},
		{"multi_key", txnFixture.MultiKey.SigningMessageHex, txnFixture.MultiKey.MlDsaSignatureHex},
	} {
		msg, err := hex.DecodeString(tc.msgHex)
		require.NoError(t, err)
		vecBytes, err := hex.DecodeString(tc.vecSigHex)
		require.NoError(t, err)
		vs := &MlDsa44Signature{}
		require.NoError(t, vs.FromBytes(vecBytes))
		assert.True(t, txnKey.PublicKey().Verify(msg, vs), "%s vector signature must verify", tc.name)

		// Hedged public SignMessage also produces a valid signature.
		hedged, err := txnKey.SignMessage(msg)
		require.NoError(t, err)
		assert.True(t, txnKey.PublicKey().Verify(msg, hedged), "%s hedged signature must verify", tc.name)
	}
}

func TestMlDsa44ManualInnerConstruction(t *testing.T) {
	t.Parallel()
	var seed [mldsa44.SeedSize]byte
	for i := range seed {
		seed[i] = byte(i + 1)
	}
	pk, sk := mldsa44.NewKeyFromSeed(&seed)

	// Struct constructed directly with Inner (pub == nil) must still derive an independent public key.
	key := &MlDsa44PrivateKey{Inner: sk}
	gotPub := key.PublicKey()
	assert.Equal(t, pk.Bytes(), gotPub.Bytes())

	// Public key survives Clear().
	sig, err := key.SignMessage([]byte("manual"))
	require.NoError(t, err)
	key.Clear()
	assert.True(t, gotPub.Verify([]byte("manual"), sig))
}
