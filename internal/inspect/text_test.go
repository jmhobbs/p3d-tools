package inspect

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jmhobbs/odol/p3d/detector"
	"github.com/jmhobbs/odol/p3d/model"
)

func TestWriteTextContainsKeyInfo(t *testing.T) {
	s := Summarize(fixtureModel(), detector.P3DFormat{Family: detector.P3DFamilyODOL, Version: 7})

	var buf strings.Builder
	require.NoError(t, WriteText(&buf, s))
	out := buf.String()

	for _, want := range []string{
		"Model: test_model",
		"ODOLv7",
		"LODs (2):",
		"Graphical LOD",
		"Geometry",
		"(partially decoded)",
		"wheel_1",
		"geometry",
		"proxy_door.p3d",
		"a.paa",
		"b.paa",
		"a.rvmat",
		"b.rvmat",
		"test_skeleton",
		"Skeletons:",
	} {
		assert.Contains(t, out, want)
	}

	// Only LOD 0 (graphical) has a measured bounding size; LOD 1 (Geometry)
	// must not print one.
	assert.Equal(t, 1, strings.Count(out, "bounding size"))
}

func TestWriteTextReportsOrientation(t *testing.T) {
	insideOut := correctCubeLOD()
	for i := range insideOut.Faces {
		reverseFaceWinding(&insideOut.Faces[i])
	}
	negateNormals(&insideOut)
	m := &model.Model{LODs: []model.LOD{correctCubeLOD(), insideOut}}

	var buf strings.Builder
	require.NoError(t, WriteText(&buf, Summarize(m, detector.P3DFormat{Family: detector.P3DFamilyMLOD})))
	out := buf.String()

	assert.Contains(t, out, "orientation: 1 parts, 1 closed, 0 inside out, 0 conflicting edges, normals agree with winding on 100.0% of corners")
	assert.Contains(t, out, "orientation: 1 parts, 1 closed, 1 inside out")
	assert.Equal(t, 1, strings.Count(out, "      warning: 1 of 1 closed parts are inside out"))
	assert.Contains(t, out, "\nWarnings (1):\n  LOD [1] Graphical LOD: 1 of 1 closed parts are inside out")
}

func TestWriteTextOmitsWarningsBlockWhenClean(t *testing.T) {
	m := &model.Model{LODs: []model.LOD{correctCubeLOD()}}

	var buf strings.Builder
	require.NoError(t, WriteText(&buf, Summarize(m, detector.P3DFormat{Family: detector.P3DFamilyMLOD})))

	assert.NotContains(t, buf.String(), "Warnings (")
}
