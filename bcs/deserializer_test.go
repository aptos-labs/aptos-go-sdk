package bcs

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestDeserializeBadBoolErrorMessage(t *testing.T) {
	des := NewDeserializer([]byte{0x02})
	_ = des.Bool()
	assert.Error(t, des.Error())
	assert.Contains(t, des.Error().Error(), "bad bool at [0]: 2")
}
