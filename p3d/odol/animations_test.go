package odol

import (
	"bytes"
	"encoding/binary"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jmhobbs/odol/p3d/model"
)

// animationPrefixOptions shapes the metadata prefix built by
// animationMetadataPrefix: a two-bone skeleton followed by an animation
// section holding one rotation of bone 0, for a single LOD.
type animationPrefixOptions struct {
	animsExist    bool
	emptySection  bool // count 0 and resolution count -1
	arma3Fields   bool // two extra floats before sourceAddress, and unHideValue
	hideRecord    bool // a second animation that hides bone 1
	sourceAddress uint32
}

func animationMetadataPrefix(t *testing.T, options animationPrefixOptions) []byte {
	t.Helper()
	var buf bytes.Buffer
	write := func(values ...any) {
		for _, value := range values {
			require.NoError(t, binary.Write(&buf, binary.LittleEndian, value))
		}
	}
	writeString := func(value string) {
		buf.WriteString(value)
		buf.WriteByte(0)
	}

	writeString("door_skeleton")
	write(uint8(1), uint32(2))
	writeString("door")
	writeString("")
	writeString("handle")
	writeString("door")
	writeString("") // pivots model

	if !options.animsExist {
		buf.WriteByte(0)
		return buf.Bytes()
	}
	buf.WriteByte(1)
	if options.emptySection {
		write(uint32(0), int32(-1))
		return buf.Bytes()
	}

	animationCount := uint32(1)
	if options.hideRecord {
		animationCount = 2
	}
	write(animationCount)
	write(uint32(0)) // rotation
	writeString("Door")
	writeString("doors")
	write(float32(0), float32(1), float32(0), float32(1))
	if options.arma3Fields {
		write(float32(0), float32(0))
	}
	write(options.sourceAddress)
	write(float32(0), float32(1.5))
	if options.hideRecord {
		write(uint32(9)) // hide
		writeString("HideHandle")
		writeString("damage")
		write(float32(0), float32(1), float32(0), float32(1))
		if options.arma3Fields {
			write(float32(0), float32(0))
		}
		write(uint32(0))     // sourceAddress
		write(float32(0.25)) // hideValue
		if options.arma3Fields {
			write(float32(0.75)) // unHideValue
		}
	}

	write(int32(1)) // resolution count
	write(uint32(2), uint32(1), uint32(0))
	if options.hideRecord {
		write(uint32(1), uint32(1)) // Bones2Anims: door -> [0], handle -> [1]
	} else {
		write(uint32(0)) // Bones2Anims: door -> [0], handle -> []
	}
	write(int32(0))                                 // Anims2Bones: Door -> door
	write([3]float32{0, 1, 0}, [3]float32{1, 0, 0}) // axis position and direction
	if options.hideRecord {
		write(int32(1)) // Anims2Bones: HideHandle -> handle, no axis
	}
	return buf.Bytes()
}

func TestParseMetadataAnimationSection(t *testing.T) {
	tests := []struct {
		name      string
		options   animationPrefixOptions
		wantCount int
		wantErr   bool
	}{
		{
			name:      "DayZ layout",
			options:   animationPrefixOptions{animsExist: true, sourceAddress: 1},
			wantCount: 1,
		},
		{
			name:      "Arma 3 layout",
			options:   animationPrefixOptions{animsExist: true, arma3Fields: true, sourceAddress: 1},
			wantCount: 1,
		},
		{
			name:      "DayZ layout with a hide record",
			options:   animationPrefixOptions{animsExist: true, hideRecord: true, sourceAddress: 1},
			wantCount: 2,
		},
		{
			name:      "Arma 3 layout with a hide record",
			options:   animationPrefixOptions{animsExist: true, arma3Fields: true, hideRecord: true, sourceAddress: 1},
			wantCount: 2,
		},
		{
			name:    "no animations",
			options: animationPrefixOptions{},
		},
		{
			name:    "empty animation section",
			options: animationPrefixOptions{animsExist: true, emptySection: true},
		},
		{
			name:    "sourceAddress out of range",
			options: animationPrefixOptions{animsExist: true, sourceAddress: 7},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			prefix := animationMetadataPrefix(t, tt.options)

			info, anims, err := parseMetadata(prefix, 56, 1, nil)
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, "door_skeleton", info.skeleton.name)
			if tt.wantCount == 0 {
				if anims != nil {
					assert.Empty(t, anims.classes)
				}
				return
			}

			require.NotNil(t, anims)
			require.Len(t, anims.classes, tt.wantCount)
			door := anims.classes[0]
			assert.Equal(t, "Door", door.className)
			assert.Equal(t, uint32(1), door.sourceAddress)
			require.NotNil(t, door.angle1)
			assert.InDelta(t, 1.5, *door.angle1, 1e-6)
			require.Len(t, anims.animsToBones, 1)
			assert.Equal(t, int32(0), anims.animsToBones[0].bones[0].boneIndex)
			if tt.options.hideRecord {
				hide := anims.classes[1]
				assert.Equal(t, "HideHandle", hide.className)
				require.NotNil(t, hide.hideValue)
				assert.InDelta(t, 0.25, *hide.hideValue, 1e-6)
				assert.Equal(t, int32(1), anims.animsToBones[0].bones[1].boneIndex)
			}
		})
	}
}

func TestRecoverAnimationAxes(t *testing.T) {
	vector := func(x, y, z float32) *model.Vector3 { return &model.Vector3{X: x, Y: y, Z: z} }
	memory := model.LOD{
		Resolution: 1e15,
		Vertices: []model.Vector3{
			{X: 0, Y: 1, Z: 0}, {X: 1, Y: 1, Z: 0}, // door_axis, along X
			{X: 0, Y: 1.0007, Z: 0}, {X: 1, Y: 1.0007, Z: 0}, // decoy_axis, parallel and 0.7 mm away
			{X: 0, Y: 2, Z: 0}, {X: 0, Y: 3, Z: 1}, // pedal_axis, not along X
			{X: 0, Y: 4, Z: 0}, {X: 0, Y: 4, Z: 1}, // twin_a_axis, twin_b_axis and twin_b, identical
			{X: 0, Y: 1, Z: 0},                        // door_axis's first point again, as ODOL can store it
			{X: 2, Y: 1, Z: 0}, {X: 2, Y: 0.75, Z: 0}, // slide_axis
			{X: -2, Y: 1, Z: 0}, {X: -2, Y: 0.7, Z: 0}, // slide_decoy, same direction but longer
		},
		Selections: []model.Selection{
			{Name: "door_center", VertexIndices: []uint32{0}},
			{Name: "door_axis", VertexIndices: []uint32{0, 8, 1}},
			{Name: "decoy_axis", VertexIndices: []uint32{2, 3}},
			{Name: "pedal_axis", VertexIndices: []uint32{5, 4}},
			{Name: "twin_a_axis", VertexIndices: []uint32{6, 7}},
			{Name: "twin_b_axis", VertexIndices: []uint32{6, 7}},
			{Name: "twin_b", VertexIndices: []uint32{6, 7}}, // the animated part's own points

			{Name: "slide_axis", VertexIndices: []uint32{9, 10}},
			{Name: "slide_decoy", VertexIndices: []uint32{11, 12}},
		},
	}
	// rotation stores the axis selection's first point, rotationX its
	// midpoint. translation stores a zero position and the full vector from
	// the first point to the second. TwinB breaks the twin tie by its
	// selection name, while Twin has no selection to break it with.
	animations := []model.Animation{
		{ClassName: "Door", Type: "rotation", AxisPosition: vector(0, 1.000001, 0), AxisDirection: vector(2, 0, 0)},
		{ClassName: "Pedal", Type: "rotationX", AxisPosition: vector(0, 2.5, 0.5), AxisDirection: vector(1, 0, 0)},
		{ClassName: "Slide", Type: "translation", AxisPosition: vector(0, 0, 0), AxisDirection: vector(0, -0.25, 0)},
		{ClassName: "Twin", Type: "rotation", AxisPosition: vector(0, 4, 0), AxisDirection: vector(0, 0, 1)},
		{ClassName: "TwinB", Type: "rotation", Selection: "Twin_B", AxisPosition: vector(0, 4, 0), AxisDirection: vector(0, 0, 1)},
		{ClassName: "Lost", Type: "rotation", AxisPosition: vector(5, 5, 5), AxisDirection: vector(1, 0, 0)},
		{ClassName: "Hidden", Type: "hide"},
	}

	recoverAnimationAxes(animations, memory)

	axes := map[string]string{}
	candidates := map[string][]string{}
	for _, anim := range animations {
		axes[anim.ClassName] = anim.Axis
		if len(anim.AxisCandidates) > 0 {
			candidates[anim.ClassName] = anim.AxisCandidates
		}
	}
	assert.Equal(t, map[string]string{
		"Door":   "door_axis",
		"Pedal":  "pedal_axis",
		"Slide":  "slide_axis",
		"Twin":   "",
		"TwinB":  "twin_b_axis",
		"Lost":   "",
		"Hidden": "",
	}, axes)
	assert.Equal(t, map[string][]string{"Twin": {"twin_a_axis", "twin_b_axis", "twin_b"}}, candidates)
}
