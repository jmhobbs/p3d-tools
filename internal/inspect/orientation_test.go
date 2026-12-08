package inspect

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jmhobbs/odol/p3d/detector"
	"github.com/jmhobbs/odol/p3d/model"
)

// unitCubeCorners indexes corner i at (i&1, (i>>1)&1, (i>>2)&1).
func unitCubeCorners() []model.Vector3 {
	corners := make([]model.Vector3, 8)
	for i := range corners {
		corners[i] = model.Vector3{X: float32(i & 1), Y: float32((i >> 1) & 1), Z: float32((i >> 2) & 1)}
	}
	return corners
}

// cubeQuads lists each side's corners in MLOD's CW-front order: the
// right-hand normal of each quad points into the cube.
var cubeQuads = [6][4]uint32{
	{0, 1, 3, 2}, // -Z side, right-hand normal +Z
	{4, 6, 7, 5}, // +Z side, right-hand normal -Z
	{0, 2, 6, 4}, // -X side, right-hand normal +X
	{1, 5, 7, 3}, // +X side, right-hand normal -X
	{0, 4, 5, 1}, // -Y side, right-hand normal +Y
	{2, 3, 7, 6}, // +Y side, right-hand normal -Y
}

// cubeInwardNormals holds each side's stored MLOD normal, which points along
// the right-hand normal of the CW-front corner order.
var cubeInwardNormals = []model.Vector3{
	{Z: 1}, {Z: -1}, {X: 1}, {X: -1}, {Y: 1}, {Y: -1},
}

// correctCubeLOD is a closed unit cube that follows the MLOD convention.
func correctCubeLOD() model.LOD {
	lod := model.LOD{
		Resolution: 1,
		Vertices:   unitCubeCorners(),
		Normals:    append([]model.Vector3(nil), cubeInwardNormals...),
	}
	for side, quad := range cubeQuads {
		n := uint32(side)
		lod.Faces = append(lod.Faces, model.Face{
			Indices:       append([]uint32(nil), quad[:]...),
			NormalIndices: []uint32{n, n, n, n},
		})
	}
	return lod
}

func reverseFaceWinding(face *model.Face) {
	for i, j := 1, len(face.Indices)-1; i < j; i, j = i+1, j-1 {
		face.Indices[i], face.Indices[j] = face.Indices[j], face.Indices[i]
		face.NormalIndices[i], face.NormalIndices[j] = face.NormalIndices[j], face.NormalIndices[i]
	}
}

func negateNormals(lod *model.LOD) {
	for i, n := range lod.Normals {
		lod.Normals[i] = model.Vector3{X: -n.X, Y: -n.Y, Z: -n.Z}
	}
}

func TestCheckOrientationCorrectCube(t *testing.T) {
	result := checkOrientation(correctCubeLOD(), true)

	assert.Equal(t, 1, result.Parts)
	assert.Equal(t, 1, result.ClosedParts)
	assert.Equal(t, 0, result.InvertedClosedParts)
	assert.Equal(t, 0, result.InvertedFaces)
	assert.Equal(t, 0, result.ConflictingEdges)
	assert.Equal(t, 24, result.NormalCornersChecked)
	assert.Equal(t, 0, result.NormalCornersDisagreeing)
	assert.Empty(t, result.Warnings)
}

// TestCheckOrientationInsideOutCube is the antler case: winding and normals
// are both reversed, so normals still agree with winding and only the
// signed volume shows the problem.
func TestCheckOrientationInsideOutCube(t *testing.T) {
	lod := correctCubeLOD()
	for i := range lod.Faces {
		reverseFaceWinding(&lod.Faces[i])
	}
	negateNormals(&lod)

	result := checkOrientation(lod, true)

	assert.Equal(t, 1, result.ClosedParts)
	assert.Equal(t, 1, result.InvertedClosedParts)
	assert.Equal(t, 6, result.InvertedFaces)
	assert.Equal(t, 0, result.NormalCornersDisagreeing)
	require.Len(t, result.Warnings, 1)
	assert.Contains(t, result.Warnings[0], "1 of 1 closed parts are inside out")
	assert.Contains(t, result.Warnings[0], "winding and normals are both reversed")
}

// TestCheckOrientationWindingOnlyReversed is the third-party debinarizer
// case: corners are reversed but the stored normals still point the right
// way, so they oppose the winding.
func TestCheckOrientationWindingOnlyReversed(t *testing.T) {
	lod := correctCubeLOD()
	for i := range lod.Faces {
		reverseFaceWinding(&lod.Faces[i])
	}

	result := checkOrientation(lod, true)

	assert.Equal(t, 1, result.InvertedClosedParts)
	assert.Equal(t, 24, result.NormalCornersDisagreeing)
	require.Len(t, result.Warnings, 1)
	assert.Contains(t, result.Warnings[0], "inside out")
	assert.Contains(t, result.Warnings[0], "only the winding is reversed")
}

func TestCheckOrientationNormalsOnlyNegated(t *testing.T) {
	lod := correctCubeLOD()
	negateNormals(&lod)

	result := checkOrientation(lod, true)

	assert.Equal(t, 0, result.InvertedClosedParts)
	assert.Equal(t, 24, result.NormalCornersDisagreeing)
	require.Len(t, result.Warnings, 1)
	assert.Contains(t, result.Warnings[0], "stored normals oppose face winding on 24 of 24 corners")
}

// TestCheckOrientationOneFaceReversed checks that a single flipped face is
// counted as conflicting edges and leaves the part without a volume verdict.
func TestCheckOrientationOneFaceReversed(t *testing.T) {
	lod := correctCubeLOD()
	reverseFaceWinding(&lod.Faces[0])

	result := checkOrientation(lod, true)

	assert.Equal(t, 4, result.ConflictingEdges)
	assert.Equal(t, 1, result.Parts)
	assert.Equal(t, 0, result.ClosedParts)
	assert.Equal(t, 0, result.InvertedClosedParts)
	assert.Empty(t, result.Warnings)
}

func TestCheckOrientationFarFromOrigin(t *testing.T) {
	lod := correctCubeLOD()
	for i, v := range lod.Vertices {
		lod.Vertices[i] = model.Vector3{X: v.X + 1000, Y: v.Y + 1000, Z: v.Z + 1000}
	}

	result := checkOrientation(lod, true)

	assert.Equal(t, 1, result.ClosedParts)
	assert.Equal(t, 0, result.InvertedClosedParts)
	assert.Empty(t, result.Warnings)
}

// TestCheckOrientationWeldsSplitVertices gives every face its own corner
// vertices, as ODOL does at UV seams, and expects one closed part.
func TestCheckOrientationWeldsSplitVertices(t *testing.T) {
	corners := unitCubeCorners()
	lod := model.LOD{Resolution: 1, Normals: append([]model.Vector3(nil), cubeInwardNormals...)}
	for side, quad := range cubeQuads {
		face := model.Face{}
		for _, corner := range quad {
			face.Indices = append(face.Indices, uint32(len(lod.Vertices)))
			face.NormalIndices = append(face.NormalIndices, uint32(side))
			lod.Vertices = append(lod.Vertices, corners[corner])
		}
		lod.Faces = append(lod.Faces, face)
	}

	result := checkOrientation(lod, true)

	assert.Equal(t, 1, result.Parts)
	assert.Equal(t, 1, result.ClosedParts)
	assert.Equal(t, 0, result.InvertedClosedParts)
}

func TestCheckOrientationOpenQuadIsNotJudged(t *testing.T) {
	lod := correctCubeLOD()
	lod.Faces = lod.Faces[:1]

	result := checkOrientation(lod, true)

	assert.Equal(t, 1, result.Parts)
	assert.Equal(t, 0, result.ClosedParts)
	assert.Equal(t, 0, result.InvertedClosedParts)
	assert.Empty(t, result.Warnings)
}

func TestCheckOrientationSkipsNormalsWhenNotRequested(t *testing.T) {
	lod := correctCubeLOD()
	negateNormals(&lod)

	result := checkOrientation(lod, false)

	assert.Equal(t, 0, result.NormalCornersChecked)
	assert.Equal(t, 0, result.NormalCornersDisagreeing)
	assert.Empty(t, result.Warnings)
}

func TestSummarizeCollectsOrientationWarnings(t *testing.T) {
	insideOut := correctCubeLOD()
	for i := range insideOut.Faces {
		reverseFaceWinding(&insideOut.Faces[i])
	}
	m := &model.Model{LODs: []model.LOD{
		correctCubeLOD(),
		insideOut,
		{Resolution: 1e15}, // Memory LOD with no faces
	}}

	s := Summarize(m, detector.P3DFormat{Family: detector.P3DFamilyMLOD})

	require.NotNil(t, s.LODs[0].Orientation)
	assert.Empty(t, s.LODs[0].Orientation.Warnings)
	require.NotNil(t, s.LODs[1].Orientation)
	assert.Nil(t, s.LODs[2].Orientation)
	require.Len(t, s.Warnings, 1)
	assert.Contains(t, s.Warnings[0], "LOD [1] Graphical LOD:")
	assert.Contains(t, s.Warnings[0], "inside out")
}

func TestSummarizeChecksNormalsOnlyOnRenderedLODs(t *testing.T) {
	geometry := correctCubeLOD()
	geometry.Resolution = 1e13
	viewPilot := correctCubeLOD()
	viewPilot.Resolution = 1100
	m := &model.Model{LODs: []model.LOD{geometry, viewPilot}}

	s := Summarize(m, detector.P3DFormat{Family: detector.P3DFamilyMLOD})

	assert.Equal(t, 0, s.LODs[0].Orientation.NormalCornersChecked)
	assert.Equal(t, 24, s.LODs[1].Orientation.NormalCornersChecked)
}
