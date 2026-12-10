package crypto

import (
	"bytes"
	"errors"
	"fmt"
	"sort"
)

// MultiKeySigner signs for a [MultiKey] account (e.g. a mixed Ed25519 + SLH-DSA-SHA2-128s
// account) with the private keys it holds.
//
// Every held key signs, so at least [MultiKey.SignaturesRequired] keys must be provided.
// Use it with account.FromSigner to get an account whose address is the MultiKey
// authentication key.
//
// Implements [Signer].
type MultiKeySigner struct {
	publicKey *MultiKey
	indices   []uint8                 // sorted key indices of the held signers
	signers   map[uint8]*SingleSigner // index in publicKey.PubKeys -> signer
}

// NewMultiKeySigner creates a [MultiKeySigner] for publicKey from signers keyed by their
// index in publicKey.PubKeys. Ed25519, Secp256k1 and SLH-DSA-SHA2-128s private keys
// are accepted (each signs as a SingleKey [AnySignature]).
//
// Returns an error if publicKey is invalid, an index is out of range, a signer's public
// key does not match the key at its index, or fewer than SignaturesRequired signers are
// given.
func NewMultiKeySigner(publicKey *MultiKey, signers map[uint8]MessageSigner) (*MultiKeySigner, error) {
	if publicKey == nil {
		return nil, errors.New("multi key signer: public key is nil")
	}
	numKeys := len(publicKey.PubKeys)
	if numKeys == 0 || numKeys > int(MaxMultiKeySignatures) {
		return nil, fmt.Errorf("multi key signer: number of public keys must be in [1, %d], got %d", MaxMultiKeySignatures, numKeys)
	}
	if publicKey.SignaturesRequired == 0 || int(publicKey.SignaturesRequired) > numKeys {
		return nil, fmt.Errorf("multi key signer: signatures required must be in [1, %d], got %d", numKeys, publicKey.SignaturesRequired)
	}
	if len(signers) < int(publicKey.SignaturesRequired) {
		return nil, fmt.Errorf("multi key signer: %d signers given but %d signatures are required", len(signers), publicKey.SignaturesRequired)
	}

	out := &MultiKeySigner{
		publicKey: publicKey,
		indices:   make([]uint8, 0, len(signers)),
		signers:   make(map[uint8]*SingleSigner, len(signers)),
	}
	for index, signer := range signers {
		if int(index) >= numKeys {
			return nil, fmt.Errorf("multi key signer: index %d out of range for %d public keys", index, numKeys)
		}
		single, err := toMultiKeySingleSigner(signer)
		if err != nil {
			return nil, fmt.Errorf("multi key signer: index %d: %w", index, err)
		}
		pubKey, ok := single.PubKey().(*AnyPublicKey)
		if !ok || pubKey == nil {
			return nil, fmt.Errorf("multi key signer: index %d: signer has no public key", index)
		}
		expected := publicKey.PubKeys[index]
		if expected == nil || !bytes.Equal(pubKey.Bytes(), expected.Bytes()) {
			return nil, fmt.Errorf("multi key signer: signer public key does not match public key at index %d", index)
		}
		out.signers[index] = single
		out.indices = append(out.indices, index)
	}
	sort.Slice(out.indices, func(i, j int) bool { return out.indices[i] < out.indices[j] })
	return out, nil
}

// toMultiKeySingleSigner wraps a supported private key in a SingleSigner. SingleSigner
// panics on unknown key types, so they are rejected up front.
func toMultiKeySingleSigner(signer MessageSigner) (*SingleSigner, error) {
	switch s := signer.(type) {
	case *Ed25519PrivateKey, *Secp256k1PrivateKey, *SlhDsaPrivateKey:
		return NewSingleSigner(s), nil
	case nil:
		return nil, errors.New("signer is nil")
	default:
		return nil, fmt.Errorf("unsupported signer type %T", signer)
	}
}

// errUninitializedMultiKeySigner is returned when a [MultiKeySigner] was not built with
// NewMultiKeySigner (e.g. a zero value), so it has no public key or signers.
var errUninitializedMultiKeySigner = errors.New("multi key signer: not initialized, use NewMultiKeySigner")

// initialized reports whether s was built by NewMultiKeySigner.
func (s *MultiKeySigner) initialized() bool {
	return s != nil && s.publicKey != nil && len(s.indices) > 0
}

// SignMessage signs msg with every held key and returns a [*MultiKeySignature].
//
// Implements [Signer].
func (s *MultiKeySigner) SignMessage(msg []byte) (Signature, error) {
	if !s.initialized() {
		return nil, errUninitializedMultiKeySigner
	}
	indexed := make([]IndexedAnySignature, 0, len(s.indices))
	for _, index := range s.indices {
		sig, err := s.signers[index].SignMessage(msg)
		if err != nil {
			return nil, fmt.Errorf("multi key signer: key %d failed to sign: %w", index, err)
		}
		anySig, ok := sig.(*AnySignature)
		if !ok {
			return nil, fmt.Errorf("multi key signer: key %d returned %T, expected *AnySignature", index, sig)
		}
		indexed = append(indexed, IndexedAnySignature{Index: index, Signature: anySig})
	}
	return NewMultiKeySignature(uint8(len(s.publicKey.PubKeys)), indexed) //nolint:gosec // bounded by MaxMultiKeySignatures in NewMultiKeySigner
}

// Sign signs msg and returns a MultiKey [AccountAuthenticator].
//
// Implements [Signer].
func (s *MultiKeySigner) Sign(msg []byte) (*AccountAuthenticator, error) {
	sig, err := s.SignMessage(msg)
	if err != nil {
		return nil, err
	}
	multiSig, ok := sig.(*MultiKeySignature)
	if !ok {
		return nil, errors.New("multi key signer: invalid signature type")
	}
	return &AccountAuthenticator{
		Variant: AccountAuthenticatorMultiKey,
		Auth:    &MultiKeyAuthenticator{PubKey: s.publicKey, Sig: multiSig},
	}, nil
}

// SimulationAuthenticator returns a MultiKey [AccountAuthenticator] with empty
// signatures from every held key, for transaction simulation.
//
// Implements [Signer].
func (s *MultiKeySigner) SimulationAuthenticator() *AccountAuthenticator {
	if !s.initialized() {
		return nil
	}
	indexed := make([]IndexedAnySignature, 0, len(s.indices))
	for _, index := range s.indices {
		indexed = append(indexed, IndexedAnySignature{Index: index, Signature: s.signers[index].EmptySignature()})
	}
	sig, err := NewMultiKeySignature(uint8(len(s.publicKey.PubKeys)), indexed) //nolint:gosec // bounded by MaxMultiKeySignatures in NewMultiKeySigner
	if err != nil {
		return nil
	}
	return &AccountAuthenticator{
		Variant: AccountAuthenticatorMultiKey,
		Auth:    &MultiKeyAuthenticator{PubKey: s.publicKey, Sig: sig},
	}
}

// AuthKey returns the MultiKey [AuthenticationKey], which is also the account address.
//
// Implements [Signer].
func (s *MultiKeySigner) AuthKey() *AuthenticationKey {
	if !s.initialized() {
		return nil
	}
	return s.publicKey.AuthKey()
}

// PubKey returns the [*MultiKey] public key.
//
// Implements [Signer].
func (s *MultiKeySigner) PubKey() PublicKey {
	if !s.initialized() {
		return nil // avoid returning a non-nil interface holding a nil *MultiKey
	}
	return s.publicKey
}
