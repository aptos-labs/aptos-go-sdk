package crypto

import (
	"errors"
	"fmt"
)

// ErrPrivateKeyNotSerializable is returned by the MarshalJSON and GobEncode methods of
// every private key type. Private keys refuse generic encoders so that the secret is
// never written out by accident, e.g. by json.Marshal of a struct (such as an account)
// that holds a key. Export a key deliberately with ToAIP80, ToHex or Bytes instead.
var ErrPrivateKeyNotSerializable = errors.New("private key cannot be serialized with encoding/json or encoding/gob; use ToAIP80, ToHex or Bytes explicitly")

func errPrivateKeyNotSerializable(keyType string) error {
	return fmt.Errorf("%s: %w", keyType, ErrPrivateKeyNotSerializable)
}

// MarshalJSON always returns [ErrPrivateKeyNotSerializable], so encoding/json never
// writes out the private key (by default it would encode the exported key material).
// Use [Ed25519PrivateKey.ToAIP80] to export the key deliberately.
func (key *Ed25519PrivateKey) MarshalJSON() ([]byte, error) {
	return nil, errPrivateKeyNotSerializable("Ed25519PrivateKey")
}

// GobEncode always returns [ErrPrivateKeyNotSerializable], so encoding/gob never
// writes out the private key. Use [Ed25519PrivateKey.ToAIP80] to export the key deliberately.
func (key *Ed25519PrivateKey) GobEncode() ([]byte, error) {
	return nil, errPrivateKeyNotSerializable("Ed25519PrivateKey")
}

// MarshalJSON always returns [ErrPrivateKeyNotSerializable], so encoding/json never
// writes out the private key (by default it would encode the exported key material).
// Use [Secp256k1PrivateKey.ToAIP80] to export the key deliberately.
func (key *Secp256k1PrivateKey) MarshalJSON() ([]byte, error) {
	return nil, errPrivateKeyNotSerializable("Secp256k1PrivateKey")
}

// GobEncode always returns [ErrPrivateKeyNotSerializable], so encoding/gob never
// writes out the private key. Use [Secp256k1PrivateKey.ToAIP80] to export the key deliberately.
func (key *Secp256k1PrivateKey) GobEncode() ([]byte, error) {
	return nil, errPrivateKeyNotSerializable("Secp256k1PrivateKey")
}

// MarshalJSON always returns [ErrPrivateKeyNotSerializable], so encoding/json never
// writes out the private key (by default it would encode the exported key material).
// Use [Secp256r1PrivateKey.ToAIP80] to export the key deliberately.
func (key *Secp256r1PrivateKey) MarshalJSON() ([]byte, error) {
	return nil, errPrivateKeyNotSerializable("Secp256r1PrivateKey")
}

// GobEncode always returns [ErrPrivateKeyNotSerializable], so encoding/gob never
// writes out the private key. Use [Secp256r1PrivateKey.ToAIP80] to export the key deliberately.
func (key *Secp256r1PrivateKey) GobEncode() ([]byte, error) {
	return nil, errPrivateKeyNotSerializable("Secp256r1PrivateKey")
}

// MarshalJSON always returns [ErrPrivateKeyNotSerializable], so encoding/json never
// writes out the private key (by default it would encode the exported key material).
// Use [SlhDsaPrivateKey.ToAIP80] to export the key deliberately.
func (key *SlhDsaPrivateKey) MarshalJSON() ([]byte, error) {
	return nil, errPrivateKeyNotSerializable("SlhDsaPrivateKey")
}

// GobEncode always returns [ErrPrivateKeyNotSerializable], so encoding/gob never
// writes out the private key. Use [SlhDsaPrivateKey.ToAIP80] to export the key deliberately.
func (key *SlhDsaPrivateKey) GobEncode() ([]byte, error) {
	return nil, errPrivateKeyNotSerializable("SlhDsaPrivateKey")
}

// MarshalJSON always returns [ErrPrivateKeyNotSerializable], so encoding/json never
// writes out the private key (by default it would encode the exported key material).
// Use [MlDsa44PrivateKey.ToAIP80] to export the key deliberately.
func (key *MlDsa44PrivateKey) MarshalJSON() ([]byte, error) {
	return nil, errPrivateKeyNotSerializable("MlDsa44PrivateKey")
}

// GobEncode always returns [ErrPrivateKeyNotSerializable], so encoding/gob never
// writes out the private key. Use [MlDsa44PrivateKey.ToAIP80] to export the key deliberately.
func (key *MlDsa44PrivateKey) GobEncode() ([]byte, error) {
	return nil, errPrivateKeyNotSerializable("MlDsa44PrivateKey")
}
