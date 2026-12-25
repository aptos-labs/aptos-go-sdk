package crypto

import (
	"errors"
	"fmt"
	"reflect"

	"github.com/aptos-labs/aptos-go-sdk/bcs"
	"github.com/aptos-labs/aptos-go-sdk/internal/util"
)

// region AuthenticationKey

// DeriveScheme is the key type for deriving the AuthenticationKey.  It is used in a SHA3-256 hash.
//
// Types:
//   - [Ed25519Scheme]
//   - [MultiEd25519Scheme]
//   - [SingleKeyScheme]
//   - [MultiKeyScheme]
//   - [DeriveObjectScheme]
//   - [NamedObjectScheme]
//   - [ResourceAccountScheme]
type DeriveScheme = uint8

// Seeds for deriving addresses from addresses
const (
	Ed25519Scheme         DeriveScheme = 0   // Ed25519Scheme is the default scheme for deriving the AuthenticationKey
	MultiEd25519Scheme    DeriveScheme = 1   // MultiEd25519Scheme is the scheme for deriving the AuthenticationKey for Multi-ed25519 accounts
	SingleKeyScheme       DeriveScheme = 2   // SingleKeyScheme is the scheme for deriving the AuthenticationKey for single-key accounts
	MultiKeyScheme        DeriveScheme = 3   // MultiKeyScheme is the scheme for deriving the AuthenticationKey for multi-key accounts
	DeriveObjectScheme    DeriveScheme = 252 // DeriveObjectScheme is the scheme for deriving the AuthenticationKey for objects, used to create new object addresses
	NamedObjectScheme     DeriveScheme = 254 // NamedObjectScheme is the scheme for deriving the AuthenticationKey for named objects, used to create new named object addresses
	ResourceAccountScheme DeriveScheme = 255 // ResourceAccountScheme is the scheme for deriving the AuthenticationKey for resource accounts, used to create new resource account addresses
)

// AuthenticationKeyLength is the length of a SHA3-256 Hash
const AuthenticationKeyLength = 32

// AuthenticationKey a hash representing the method for authorizing an account
//
// Implements:
//   - [CryptoMaterial]
//   - [bcs.Marshaler]
//   - [bcs.Unmarshaler]
//   - [bcs.Struct]
type AuthenticationKey [AuthenticationKeyLength]byte

// FromPublicKey for private / public key pairs, the [AuthenticationKey] is derived from the [PublicKey] directly.
//
// If the public key is nil, uninitialized (e.g. a zero-value key) or cannot be
// serialized, the [AuthenticationKey] is set to all zeros rather than to a hash of
// empty input. Use [DeriveAuthenticationKey] to get an error in that case instead.
func (ak *AuthenticationKey) FromPublicKey(publicKey PublicKey) {
	derived, err := DeriveAuthenticationKey(publicKey)
	if err != nil {
		*ak = AuthenticationKey{}
		return
	}
	*ak = *derived
}

// DeriveAuthenticationKey derives the [AuthenticationKey] for a [PublicKey], returning
// an error if the key is nil, uninitialized (e.g. a zero-value key) or cannot be
// serialized, instead of silently producing an authentication key (and therefore
// an account address) that no private key controls.
func DeriveAuthenticationKey(publicKey PublicKey) (*AuthenticationKey, error) {
	keyBytes, scheme, err := authKeyPreimage(publicKey)
	if err != nil {
		return nil, err
	}
	out := &AuthenticationKey{}
	out.FromBytesAndScheme(keyBytes, scheme)
	return out, nil
}

func isNilPublicKey(publicKey PublicKey) bool {
	if publicKey == nil {
		return true
	}
	v := reflect.ValueOf(publicKey)
	return v.Kind() == reflect.Pointer && v.IsNil()
}

func authKeyPreimage(publicKey PublicKey) ([]byte, DeriveScheme, error) {
	if isNilPublicKey(publicKey) {
		return nil, 0, errors.New("cannot derive authentication key: public key is nil")
	}
	switch pk := publicKey.(type) {
	case *SlhDsaSha2128sPublicKey:
		if !pk.isInitialized() {
			return nil, 0, errors.New("cannot derive authentication key: SLH-DSA-SHA2-128s public key is not initialized")
		}
		return authKeyPreimage(pk.ToAnyPublicKey())
	case *MlDsa44PublicKey:
		if !pk.isInitialized() {
			return nil, 0, errors.New("cannot derive authentication key: ML-DSA-44 public key is not initialized")
		}
		return authKeyPreimage(pk.ToAnyPublicKey())
	case *AnyPublicKey:
		if pk.PubKey == nil || len(pk.PubKey.Bytes()) == 0 {
			return nil, 0, errors.New("cannot derive authentication key: AnyPublicKey inner public key is not initialized")
		}
		keyBytes, err := bcs.Serialize(pk)
		if err != nil {
			return nil, 0, fmt.Errorf("cannot derive authentication key: %w", err)
		}
		return keyBytes, pk.Scheme(), nil
	default:
		keyBytes := publicKey.Bytes()
		if len(keyBytes) == 0 {
			return nil, 0, fmt.Errorf("cannot derive authentication key: %T is not initialized", publicKey)
		}
		return keyBytes, publicKey.Scheme(), nil
	}
}

// FromBytesAndScheme derives the [AuthenticationKey] directly from the SHA3-256 hash of the combined array
func (ak *AuthenticationKey) FromBytesAndScheme(bytes []byte, scheme DeriveScheme) {
	authBytes := util.Sha3256Hash([][]byte{
		bytes,
		{scheme},
	})
	copy((*ak)[:], authBytes)
}

// region AuthenticationKey CryptoMaterial

// Bytes returns the raw bytes of the [AuthenticationKey]
//
// Implements:
//   - [CryptoMaterial]
func (ak *AuthenticationKey) Bytes() []byte {
	return ak[:]
}

// FromBytes sets the [AuthenticationKey] to the given bytes
//
// Implements:
//   - [CryptoMaterial]
func (ak *AuthenticationKey) FromBytes(bytes []byte) error {
	if len(bytes) != AuthenticationKeyLength {
		return errors.New("invalid authentication key, not 32 bytes")
	}
	copy((*ak)[:], bytes)
	return nil
}

// ToHex returns the hex string representation of the [AuthenticationKey], with a leading 0x
//
// Implements:
//   - [CryptoMaterial]
func (ak *AuthenticationKey) ToHex() string {
	return util.BytesToHex(ak[:])
}

// FromHex sets the [AuthenticationKey] to the bytes represented by the hex string, with or without a leading 0x
//
// Implements:
//   - [CryptoMaterial]
func (ak *AuthenticationKey) FromHex(hexStr string) error {
	bytes, err := util.ParseHex(hexStr)
	if err != nil {
		return err
	}
	return ak.FromBytes(bytes)
}

// endregion

// region AuthenticationKey bcs.Struct

// MarshalBCS serializes the [AuthenticationKey] to BCS bytes
//
// Implements:
//   - [bcs.Marshaler]
func (ak *AuthenticationKey) MarshalBCS(ser *bcs.Serializer) {
	ser.Uleb128(AuthenticationKeyLength)
	ser.FixedBytes(ak[:])
}

// UnmarshalBCS deserializes the [AuthenticationKey] from BCS bytes
//
// Implements:
//   - [bcs.Unmarshaler]
func (ak *AuthenticationKey) UnmarshalBCS(des *bcs.Deserializer) {
	length := des.Uleb128()
	if length != AuthenticationKeyLength {
		des.SetError(fmt.Errorf("authentication key has wrong length %d", length))
		return
	}
	des.ReadFixedBytesInto(ak[:])
}

// endregion
// endregion
