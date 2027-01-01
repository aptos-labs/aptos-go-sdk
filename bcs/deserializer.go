package bcs

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"math/big"
	"slices"
)

func uleb128ToInt(length uint32) (int, error) {
	if uint64(length) > uint64(math.MaxInt) {
		return 0, errors.New("uleb128 length overflows int")
	}
	return int(length), nil
}

// Deserializer is a type to deserialize a known set of bytes.
// The reader must know the types, as the format is not self-describing.
//
// Use [NewDeserializer] to initialize the Deserializer
//
//	bytes := []byte{0x01}
//	deserializer := NewDeserializer(bytes)
//	num := deserializer.U8()
//	if deserializer.Error() != nil {
//		return deserializer.Error()
//	}
type Deserializer struct {
	source []byte // Underlying data to parse
	pos    int    // Current position in the buffer
	depth  int    // Current nesting of recursive types, see EnterNested
	err    error  // Any error that has happened so far
}

// NewDeserializer creates a new Deserializer from a byte array.
func NewDeserializer(bytes []byte) *Deserializer {
	return &Deserializer{
		source: bytes,
		pos:    0,
		err:    nil,
	}
}

// Deserialize deserializes a single item from bytes.
//
// This function will error if there are remaining bytes.
func Deserialize(dest Unmarshaler, bytes []byte) error {
	des := Deserializer{
		source: bytes,
		pos:    0,
		err:    nil,
	}
	des.Struct(dest)
	if des.err != nil {
		return des.err
	}
	if des.Remaining() > 0 {
		return fmt.Errorf("deserialize failed: remaining %d byte(s)", des.Remaining())
	}
	return nil
}

// EnterNested records that a recursive type is being deserialized. It returns false and sets an error if the nesting
// would exceed limit, or if an error was already set; the caller must then return without calling [Deserializer.LeaveNested].
//
// Recursive types need this because running out of stack is fatal in Go.
func (des *Deserializer) EnterNested(limit int) bool {
	if des.err != nil {
		return false
	}
	if des.depth >= limit {
		des.SetError(fmt.Errorf("nesting exceeds the maximum depth of %d", limit))
		return false
	}
	des.depth++
	return true
}

// LeaveNested undoes a successful [Deserializer.EnterNested].
func (des *Deserializer) LeaveNested() {
	des.depth--
}

// Error If there has been any error, return it
func (des *Deserializer) Error() error {
	return des.err
}

// SetError If the data is well-formed but nonsense, UnmarshalBCS() code can set error
func (des *Deserializer) SetError(err error) {
	des.err = err
}

// Remaining tells the remaining bytes, which can be useful if there were more bytes than expected
//
//	bytes := []byte{0x01, 0x02}
//	deserializer := NewDeserializer(bytes)
//	num := deserializer.U8()
//	deserializer.Remaining == 1
func (des *Deserializer) Remaining() int {
	return len(des.source) - des.pos
}

// Bool deserializes a single byte as a bool
func (des *Deserializer) Bool() bool {
	if des.pos >= len(des.source) {
		des.setError("not enough bytes remaining to deserialize bool")
		return false
	}

	out := false
	switch des.U8() {
	case 0:
		out = false
	case 1:
		out = true
	default:
		des.setError("bad bool at [%des]: %x", des.pos-1, des.source[des.pos-1])
	}
	return out
}

func deserializeInt[T int8 | int16 | int32 | int64](des *Deserializer, typeName string, size uint8, decode func(slice []byte) T) T {
	end := des.pos + int(size)
	if end > len(des.source) {
		des.setError("not enough bytes remaining to deserialize %s", typeName)
		return T(0)
	}
	out := decode(des.source[des.pos:end])
	des.pos = end
	return out
}

func deserializeUint[T uint8 | uint16 | uint32 | uint64](des *Deserializer, typeName string, size uint8, decode func(slice []byte) T) T {
	end := des.pos + int(size)
	if end > len(des.source) {
		des.setError("not enough bytes remaining to deserialize %s", typeName)
		return T(0)
	}
	out := decode(des.source[des.pos:end])
	des.pos = end
	return out
}

func (des *Deserializer) deserializeUBigint(typeName string, size uint8) big.Int {
	end := des.pos + int(size)
	if end > len(des.source) {
		des.setError("not enough bytes remaining to deserialize %s", typeName)
		return *big.NewInt(-1)
	}
	bytesBigEndian := make([]byte, size)
	copy(bytesBigEndian, des.source[des.pos:end])
	des.pos = end
	slices.Reverse(bytesBigEndian)
	var out big.Int
	out.SetBytes(bytesBigEndian)
	return out
}

// U8 deserializes a single unsigned 8-bit integer
func (des *Deserializer) U8() uint8 {
	return deserializeUint(des, "u8", 1, func(slice []byte) uint8 {
		return slice[0]
	})
}

// U16 deserializes a single unsigned 16-bit integer
func (des *Deserializer) U16() uint16 {
	return deserializeUint(des, "u16", 2, binary.LittleEndian.Uint16)
}

// U32 deserializes a single unsigned 32-bit integer
func (des *Deserializer) U32() uint32 {
	return deserializeUint(des, "u32", 4, binary.LittleEndian.Uint32)
}

// U64 deserializes a single unsigned 64-bit integer

func (des *Deserializer) U64() uint64 {
	return deserializeUint(des, "u64", 8, binary.LittleEndian.Uint64)
}

// U128 deserializes a single unsigned 128-bit integer
func (des *Deserializer) U128() big.Int {
	return des.deserializeUBigint("u128", 16)
}

// U256 deserializes a single unsigned 256-bit integer
func (des *Deserializer) U256() big.Int {
	return des.deserializeUBigint("u256", 32)
}

func (des *Deserializer) deserializeIBigint(typeName string, size uint8) big.Int {
	end := des.pos + int(size)
	if end > len(des.source) {
		des.setError("not enough bytes remaining to deserialize %s", typeName)
		return *big.NewInt(0)
	}
	bytesBigEndian := make([]byte, size)
	copy(bytesBigEndian, des.source[des.pos:end])
	des.pos = end
	slices.Reverse(bytesBigEndian)

	var out big.Int
	out.SetBytes(bytesBigEndian)

	// Check if negative (most significant bit is set)
	if bytesBigEndian[0]&0x80 != 0 {
		// Two's complement: subtract 2^(size*8)
		// Note: must cast size to uint before multiplying to avoid uint8 overflow
		modulus := new(big.Int).Lsh(big.NewInt(1), uint(size)*8)
		out.Sub(&out, modulus)
	}

	return out
}

// I8 deserializes a single signed 8-bit integer
func (des *Deserializer) I8() int8 {
	return deserializeInt(des, "i8", 1, func(slice []byte) int8 {
		return int8(slice[0]) //nolint:gosec
	})
}

// I16 deserializes a single signed 16-bit integer
func (des *Deserializer) I16() int16 {
	return deserializeInt(des, "i16", 2, func(slice []byte) int16 {
		return int16(binary.LittleEndian.Uint16(slice)) //nolint:gosec
	})
}

// I32 deserializes a single signed 32-bit integer
func (des *Deserializer) I32() int32 {
	return deserializeInt(des, "i32", 4, func(slice []byte) int32 {
		return int32(binary.LittleEndian.Uint32(slice)) //nolint:gosec
	})
}

// I64 deserializes a single signed 64-bit integer
func (des *Deserializer) I64() int64 {
	return deserializeInt(des, "i64", 8, func(slice []byte) int64 {
		return int64(binary.LittleEndian.Uint64(slice)) //nolint:gosec
	})
}

// I128 deserializes a single signed 128-bit integer
func (des *Deserializer) I128() big.Int {
	return des.deserializeIBigint("i128", 16)
}

// I256 deserializes a single signed 256-bit integer
func (des *Deserializer) I256() big.Int {
	return des.deserializeIBigint("i256", 32)
}

// Uleb128 deserializes a 32-bit integer from a variable length [Unsigned LEB128]
//
// Only canonical encodings are accepted, matching the on-chain BCS decoder: at most
// 5 bytes, the last byte must be non-zero unless it is the only byte, and the value
// must fit in a u32.
//
// [Unsigned LEB128]: https://en.wikipedia.org/wiki/LEB128#Unsigned_LEB128
func (des *Deserializer) Uleb128() uint32 {
	const maxU32 = uint64(0xFFFFFFFF)
	var out uint64

	for shift := 0; shift < 32; shift += 7 {
		// Ensure we still have bytes to process
		if des.pos >= len(des.source) {
			des.setError("not enough bytes remaining to deserialize uleb128")
			return 0
		}

		// Append the next byte
		val := des.source[des.pos]
		digit := val & 0x7f
		out |= uint64(digit) << shift
		des.pos++

		// If the highest bit is not set, this is the last byte
		if digit == val {
			if shift > 0 && digit == 0 {
				des.setError("non-canonical uleb128 encoding: trailing zero byte")
				return 0
			}
			if out > maxU32 {
				des.setError("uleb128 is invalid as it goes higher than the max u32 value")
				return 0
			}
			return uint32(out)
		}
	}

	// More than 5 bytes, or a 5th byte with the continuation bit set
	des.setError("uleb128 is invalid as it goes higher than the max u32 value")
	return 0
}

// ReadBytes reads bytes prefixed with a length
func (des *Deserializer) ReadBytes() []byte {
	length := des.Uleb128()
	if des.err != nil {
		return nil
	}

	lengthInt, err := uleb128ToInt(length)
	if err != nil {
		des.setError("%s", err.Error())
		return nil
	}

	// Check the declared length against the remaining input BEFORE allocating,
	// so a tiny malicious payload cannot force a multi-GB allocation.
	if lengthInt > des.Remaining() {
		des.setError("not enough bytes remaining to deserialize bytes: need %d, have %d", lengthInt, des.Remaining())
		return nil
	}

	dest := make([]byte, lengthInt)
	des.readBytes("bytes", lengthInt, dest)
	return dest
}

// ReadBoundedBytes reads bytes prefixed with a length, rejecting lengths outside
// [minLen, maxLen] BEFORE allocating. Use it for fixed or bounded-size payloads
// (keys, signatures) so wrong-length input is rejected without allocation.
func (des *Deserializer) ReadBoundedBytes(minLen, maxLen int) []byte {
	length := des.Uleb128()
	if des.err != nil {
		return nil
	}

	lengthInt, err := uleb128ToInt(length)
	if err != nil {
		des.setError("%s", err.Error())
		return nil
	}
	if lengthInt < minLen {
		des.setError("byte slice too short: %d < %d", lengthInt, minLen)
		return nil
	}
	if lengthInt > maxLen {
		des.setError("byte slice too large: %d > %d", lengthInt, maxLen)
		return nil
	}
	if lengthInt > des.Remaining() {
		des.setError("not enough bytes remaining to deserialize bytes: need %d, have %d", lengthInt, des.Remaining())
		return nil
	}

	dest := make([]byte, lengthInt)
	des.readBytes("bytes", lengthInt, dest)
	return dest
}

// ReadString reads UTF-8 bytes prefixed with a length
func (des *Deserializer) ReadString() string {
	return string(des.ReadBytes())
}

// ReadFixedBytes reads bytes not-prefixed with a length
//
// The length is checked against the remaining input BEFORE allocating, so a
// length taken from untrusted input cannot force a huge allocation.
func (des *Deserializer) ReadFixedBytes(length int) []byte {
	if length < 0 || length > des.Remaining() {
		des.setError("not enough bytes remaining to deserialize fixedBytes: need %d, have %d", length, des.Remaining())
		return nil
	}
	out := make([]byte, length)
	des.ReadFixedBytesInto(out)
	return out
}

// ReadFixedBytesInto reads bytes not-prefixed with a length into a byte array
func (des *Deserializer) ReadFixedBytesInto(dest []byte) {
	length := len(dest)
	des.readBytes("fixedBytes", length, dest)
}

func (des *Deserializer) readBytes(typeName string, length int, dest []byte) {
	end := des.pos + length
	if end > len(des.source) {
		des.setError("not enough bytes remaining to deserialize %s", typeName)
		return
	}
	copy(dest, des.source[des.pos:end])
	des.pos = end
}

// Struct reads an Unmarshaler implementation from bcs bytes
//
// This is used for handling types outside the provided primitives
func (des *Deserializer) Struct(v Unmarshaler) {
	if v == nil {
		des.setError("cannot deserialize into nil")
		return
	}
	v.UnmarshalBCS(des)
}

// DeserializeSequence deserializes an Unmarshaler implementation array
//
// This lets you deserialize a whole sequence of [Unmarshaler], and will fail if any member fails.
// All sequences are prefixed with an Uleb128 length.
func DeserializeSequence[T any](des *Deserializer) []T {
	return DeserializeSequenceWithFunction(des, func(des *Deserializer, out *T) {
		mv, ok := any(out).(Unmarshaler)
		if ok {
			mv.UnmarshalBCS(des)
		} else {
			// If it isn't of type Unmarshaler, we pass up an error
			des.setError("type is not Unmarshaler")
		}
	})
}

// DeserializeSequenceWithFunction deserializes any array with the given function
//
// This lets you deserialize a whole sequence of any type, and will fail if any member fails.
// All sequences are prefixed with an Uleb128 length.
func DeserializeSequenceWithFunction[T any](des *Deserializer, deserialize func(des *Deserializer, out *T)) []T {
	length := des.Uleb128()
	if des.Error() != nil {
		return nil
	}

	lengthInt, err := uleb128ToInt(length)
	if err != nil {
		des.setError("%s", err.Error())
		return nil
	}

	// The declared length is untrusted: never pre-allocate more elements than
	// there are remaining input bytes (every BCS-encoded Move value is at least
	// one byte), and grow incrementally beyond that.
	out := make([]T, 0, min(lengthInt, des.Remaining()))
	for i := range lengthInt {
		var item T
		deserialize(des, &item)
		out = append(out, item)

		if des.Error() != nil {
			des.setError("could not deserialize sequence[%d] member of %w", i, des.Error())
			return nil
		}
	}
	return out
}

// DeserializeOption deserializes an optional value
//
// # Under the hood, this is represented as a 0 or 1 length array
//
// Here's an example for handling an optional value:
//
//	// For a Some(10) value
//	bytes == []byte{0x01, 0x0A}
//	des := NewDeserializer(bytes)
//	output := DeserializeOption(des, nil, func(des *Deserializer, out *uint8) {
//		out = des.U8()
//	})
//	// output == &10
//
//	// For a None value
//	bytes2 == []byte{0x00}
//	des2 := NewDeserializer(bytes2)
//	output := DeserializeOption(des2, nil, func(des *Deserializer, out *uint8) {
//		out = des.U8()
//	})
//	// output == nil
func DeserializeOption[T any](des *Deserializer, deserialize func(des *Deserializer, out *T)) *T {
	array := DeserializeSequenceWithFunction(des, deserialize)
	switch len(array) {
	case 0:
		// None
		return nil
	case 1:
		// Some
		return &array[0]
	default:
		des.setError("expected 0 or 1 element as an option, got %d", len(array))
	}
	return nil
}

// setError overrides the previous error, this can only be called from within the bcs package
func (des *Deserializer) setError(msg string, args ...any) {
	if des.err != nil {
		return
	}
	des.err = fmt.Errorf(msg, args...)
}

// DeserializeBytes deserializes a byte array prefixed with a length
func (des *Deserializer) Serialized() *Serialized {
	return &Serialized{des.ReadBytes()}
}
