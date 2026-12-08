package inspect

import (
	"fmt"
	"math"

	"github.com/jmhobbs/odol/p3d/model"
)

// OrientationSummary reports which way a LOD's faces point. MLOD and ODOL
// (as parsed into model.Model) wind faces clockwise seen from the front, so
// the right-hand normal of a face's corner order points into the mesh, and
// stored normals point along it (see internal/fbximport/normals.go).
//
// Winding is only judged on closed parts. A part is a set of faces joined
// across edges that exactly two faces share. It is closed when every one of
// its edges is shared that way, walked in opposite directions. An open
// part's signed volume depends on where the origin sits, so open parts get
// no verdict.
type OrientationSummary struct {
	Parts               int `json:"parts"`
	ClosedParts         int `json:"closedParts"`
	InvertedClosedParts int `json:"invertedClosedParts"`
	InvertedFaces       int `json:"invertedFaces"`
	// ConflictingEdges counts edges shared by two faces that walk them in
	// the same direction, so one of the two faces is flipped. Vanilla
	// models have a few (overlapping shells, welded seams), so this is
	// reported but does not raise a warning.
	ConflictingEdges int `json:"conflictingEdges"`
	// NormalCornersChecked and NormalCornersDisagreeing count face corners
	// whose stored normal was compared with the face's winding. Both are
	// zero for LODs whose normals the engine does not shade with.
	NormalCornersChecked     int      `json:"normalCornersChecked"`
	NormalCornersDisagreeing int      `json:"normalCornersDisagreeing"`
	Warnings                 []string `json:"warnings,omitempty"`
}

const (
	// minClosedPartFaces is the face count of the smallest closed
	// polyhedron. A folded face that reuses a vertex can close on itself,
	// and that is not a volume.
	minClosedPartFaces = 4
	// flatClosedPartVolumeRatio skips closed parts whose volume is tiny
	// next to their bounding box diagonal cubed, such as two faces glued
	// back to back for a double-sided decal.
	flatClosedPartVolumeRatio = 1e-6
	// degenerateFaceNormalLength skips faces with no usable winding.
	degenerateFaceNormalLength = 1e-12
)

type vec3 [3]float64

func toVec3(v model.Vector3) vec3 { return vec3{float64(v.X), float64(v.Y), float64(v.Z)} }

func (a vec3) sub(b vec3) vec3 { return vec3{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }

func (a vec3) dot(b vec3) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }

func (a vec3) cross(b vec3) vec3 {
	return vec3{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

// newellNormal returns the right-hand normal of a polygon's corner order,
// scaled by its area. It matches internal/fbximport's newellNormal.
func newellNormal(corners []vec3) vec3 {
	var normal vec3
	for i, current := range corners {
		next := corners[(i+1)%len(corners)]
		normal[0] += (current[1] - next[1]) * (current[2] + next[2])
		normal[1] += (current[2] - next[2]) * (current[0] + next[0])
		normal[2] += (current[0] - next[0]) * (current[1] + next[1])
	}
	return normal
}

type undirectedEdge struct{ low, high uint32 }

type edgeUse struct {
	face int
	// lowToHigh is true when the face walks the edge from its lower welded
	// vertex id to its higher one.
	lowToHigh bool
}

type partMeasure struct {
	faces          int
	open           bool
	cornerSum      vec3
	cornerCount    int
	boundsMin      vec3
	boundsMax      vec3
	centroid       vec3
	signedVolume6x float64
}

// checkOrientation measures lod's face orientation. checkNormals compares
// stored normals with face winding, which only makes sense for LODs the
// engine shades (see rendersWithNormals).
func checkOrientation(lod model.LOD, checkNormals bool) *OrientationSummary {
	result := &OrientationSummary{}
	weldedVertexIDs := weldVerticesByPosition(lod.Vertices)
	usableFaces := make([]bool, len(lod.Faces))

	edges := map[undirectedEdge][]edgeUse{}
	for faceIndex, face := range lod.Faces {
		corners, ok := faceCorners(lod, face)
		if !ok {
			continue
		}
		faceNormal := newellNormal(corners)
		if math.Sqrt(faceNormal.dot(faceNormal)) < degenerateFaceNormalLength {
			continue
		}
		usableFaces[faceIndex] = true

		if checkNormals {
			countNormalAgreement(result, lod.Normals, face.NormalIndices, faceNormal)
		}

		for i := range face.Indices {
			from := weldedVertexIDs[face.Indices[i]]
			to := weldedVertexIDs[face.Indices[(i+1)%len(face.Indices)]]
			if from == to {
				continue
			}
			key := undirectedEdge{low: min(from, to), high: max(from, to)}
			edges[key] = append(edges[key], edgeUse{face: faceIndex, lowToHigh: from < to})
		}
	}

	parts := newFaceUnion(len(lod.Faces))
	for _, uses := range edges {
		if len(uses) != 2 {
			continue
		}
		parts.join(uses[0].face, uses[1].face)
		if uses[0].lowToHigh == uses[1].lowToHigh {
			result.ConflictingEdges++
		}
	}

	measures := map[int]*partMeasure{}
	for faceIndex, face := range lod.Faces {
		if !usableFaces[faceIndex] {
			continue
		}
		root := parts.root(faceIndex)
		measure, ok := measures[root]
		if !ok {
			measure = &partMeasure{
				boundsMin: vec3{math.Inf(1), math.Inf(1), math.Inf(1)},
				boundsMax: vec3{math.Inf(-1), math.Inf(-1), math.Inf(-1)},
			}
			measures[root] = measure
		}
		measure.addFace(lod.Vertices, face)
	}
	for _, uses := range edges {
		if len(uses) != 2 || uses[0].lowToHigh == uses[1].lowToHigh {
			for _, use := range uses {
				measures[parts.root(use.face)].open = true
			}
		}
	}

	for _, measure := range measures {
		measure.centroid = vec3{
			measure.cornerSum[0] / float64(measure.cornerCount),
			measure.cornerSum[1] / float64(measure.cornerCount),
			measure.cornerSum[2] / float64(measure.cornerCount),
		}
	}
	for faceIndex, face := range lod.Faces {
		if usableFaces[faceIndex] {
			measures[parts.root(faceIndex)].addSignedVolume(lod.Vertices, face)
		}
	}

	result.Parts = len(measures)
	for _, measure := range measures {
		if measure.open || measure.faces < minClosedPartFaces || measure.isFlat() {
			continue
		}
		result.ClosedParts++
		// Correct parts have negative volume: the right-hand normals point
		// inward.
		if measure.signedVolume6x > 0 {
			result.InvertedClosedParts++
			result.InvertedFaces += measure.faces
		}
	}

	result.Warnings = orientationWarnings(result)
	return result
}

// orientationWarnings explains what an OrientationSummary found. Normals
// are judged by majority across the LOD, since smoothing on lower LODs
// leaves some corners opposing their face on correct models.
func orientationWarnings(result *OrientationSummary) []string {
	normalsOpposeWinding := result.NormalCornersChecked > 0 &&
		2*result.NormalCornersDisagreeing > result.NormalCornersChecked

	if result.InvertedClosedParts > 0 {
		warning := fmt.Sprintf("%d of %d closed parts are inside out (%d faces)",
			result.InvertedClosedParts, result.ClosedParts, result.InvertedFaces)
		switch {
		case result.NormalCornersChecked == 0:
		case normalsOpposeWinding:
			warning += ", normals point the right way so only the winding is reversed"
		default:
			warning += ", winding and normals are both reversed"
		}
		return []string{warning}
	}
	if normalsOpposeWinding {
		return []string{fmt.Sprintf("stored normals oppose face winding on %d of %d corners",
			result.NormalCornersDisagreeing, result.NormalCornersChecked)}
	}
	return nil
}

// weldVerticesByPosition gives vertices at the same position the same id.
// ODOL splits vertices at UV seams and normal breaks, so edges must be
// matched by position rather than by vertex index.
func weldVerticesByPosition(vertices []model.Vector3) []uint32 {
	idByPosition := make(map[model.Vector3]uint32, len(vertices))
	ids := make([]uint32, len(vertices))
	for i, position := range vertices {
		id, ok := idByPosition[position]
		if !ok {
			id = uint32(len(idByPosition))
			idByPosition[position] = id
		}
		ids[i] = id
	}
	return ids
}

// faceCorners returns face's corner positions, or false when it has fewer
// than 3 corners or an index past the end of the vertex list.
func faceCorners(lod model.LOD, face model.Face) ([]vec3, bool) {
	if len(face.Indices) < 3 {
		return nil, false
	}
	corners := make([]vec3, len(face.Indices))
	for i, index := range face.Indices {
		if int(index) >= len(lod.Vertices) {
			return nil, false
		}
		corners[i] = toVec3(lod.Vertices[index])
	}
	return corners, true
}

func countNormalAgreement(result *OrientationSummary, normals []model.Vector3, normalIndices []uint32, faceNormal vec3) {
	for _, index := range normalIndices {
		if int(index) >= len(normals) {
			continue
		}
		result.NormalCornersChecked++
		if faceNormal.dot(toVec3(normals[index])) <= 0 {
			result.NormalCornersDisagreeing++
		}
	}
}

func (m *partMeasure) addFace(vertices []model.Vector3, face model.Face) {
	m.faces++
	for _, index := range face.Indices {
		corner := toVec3(vertices[index])
		for axis := range 3 {
			m.cornerSum[axis] += corner[axis]
			m.boundsMin[axis] = math.Min(m.boundsMin[axis], corner[axis])
			m.boundsMax[axis] = math.Max(m.boundsMax[axis], corner[axis])
		}
		m.cornerCount++
	}
}

// addSignedVolume adds six times the signed volume face sweeps from the
// part centroid. It fans from corner 0, the diagonal the engine splits MLOD
// quads on. Measuring from the centroid keeps float error low for parts far
// from the model origin.
func (m *partMeasure) addSignedVolume(vertices []model.Vector3, face model.Face) {
	first := toVec3(vertices[face.Indices[0]]).sub(m.centroid)
	for i := 1; i+1 < len(face.Indices); i++ {
		second := toVec3(vertices[face.Indices[i]]).sub(m.centroid)
		third := toVec3(vertices[face.Indices[i+1]]).sub(m.centroid)
		m.signedVolume6x += first.dot(second.cross(third))
	}
}

func (m *partMeasure) isFlat() bool {
	extent := m.boundsMax.sub(m.boundsMin)
	diagonal := math.Sqrt(extent.dot(extent))
	return math.Abs(m.signedVolume6x/6) < flatClosedPartVolumeRatio*diagonal*diagonal*diagonal
}

// faceUnion is a union-find over face indices.
type faceUnion struct{ parent []int }

func newFaceUnion(faceCount int) *faceUnion {
	parent := make([]int, faceCount)
	for i := range parent {
		parent[i] = i
	}
	return &faceUnion{parent: parent}
}

func (u *faceUnion) root(face int) int {
	for u.parent[face] != face {
		u.parent[face] = u.parent[u.parent[face]]
		face = u.parent[face]
	}
	return face
}

func (u *faceUnion) join(a, b int) {
	u.parent[u.root(a)] = u.root(b)
}
