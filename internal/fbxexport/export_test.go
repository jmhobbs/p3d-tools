package fbxexport

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/jmhobbs/odol/p3d/model"
)

func TestMarshalASCIIEmptyModelReturnsError(t *testing.T) {
	_, err := MarshalASCII(&model.Model{})
	assert.Error(t, err)
}

func TestMarshalBinaryEmptyModelReturnsError(t *testing.T) {
	_, err := Marshal(&model.Model{})
	assert.Error(t, err)
}
