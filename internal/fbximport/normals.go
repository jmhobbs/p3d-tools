package fbximport

import (
	"fmt"

	"github.com/jmhobbs/odol/p3d/model"
)

// NormalConvention says how an FBX file's normals relate to its geometry,
// and so how its points and normals convert to MLOD. MLOD stores normals
// inverted: along the right-hand normal of its clockwise face order (see
// docs/P3D File Format - MLOD.txt). Every sample P3D measures this way.
//
// The convention also says which axes the file is in. A standard file is a
// true right-handed FBX, so its X is mirrored into the left-handed game. A
// DayZ-layout file holds the game's own coordinates and is not mirrored.
type NormalConvention int

const (
	// NormalConventionAuto picks DayZ or Standard once per file, using
	// whichever more of the file's normals agree with. A tie, such as a file
	// whose normals all lie along Z, picks Standard, since Blender and
	// newer exports write it.
	NormalConventionAuto NormalConvention = iota
	// NormalConventionDayZ is what DayZ tools and odol-convert v0.1.5 and
	// earlier write: game coordinates copied straight into the FBX, and the
	// MLOD normal with Z mirrored. Converting keeps the points and mirrors
	// the normals' Z back.
	NormalConventionDayZ
	// NormalConventionStandard is plain right-handed FBX, as Blender and
	// internal/fbxexport write it: normals agree with the counter-clockwise
	// winding. Converting mirrors X and turns the normals inward.
	NormalConventionStandard
)

var normalConventionNames = []string{
	NormalConventionAuto:     "auto",
	NormalConventionDayZ:     "dayz",
	NormalConventionStandard: "standard",
}

func (c NormalConvention) String() string {
	if c < 0 || int(c) >= len(normalConventionNames) {
		return fmt.Sprintf("NormalConvention(%d)", int(c))
	}
	return normalConventionNames[c]
}

// Set implements flag.Value.
func (c *NormalConvention) Set(name string) error {
	parsed, err := ParseNormalConvention(name)
	if err != nil {
		return err
	}
	*c = parsed
	return nil
}

// ParseNormalConvention returns the convention named name: "auto", "dayz"
// or "standard".
func ParseNormalConvention(name string) (NormalConvention, error) {
	for convention, conventionName := range normalConventionNames {
		if conventionName == name {
			return NormalConvention(convention), nil
		}
	}
	return 0, fmt.Errorf("unknown normal convention %q (want one of: auto, dayz, standard)", name)
}

// mirrorsX reports whether points under convention c, which must not be
// NormalConventionAuto, are mirrored on X from the right-handed FBX into
// the left-handed game.
func (c NormalConvention) mirrorsX() bool {
	return c == NormalConventionStandard
}

// toMLOD converts one raw FBX normal under convention c, which must not be
// NormalConventionAuto, applying the parent Model transform xf in the
// file's own axes.
func (c NormalConvention) toMLOD(raw model.Vector3, xf transform) model.Vector3 {
	if c == NormalConventionStandard {
		n := xf.applyNormal(raw)
		return model.Vector3{X: n.X, Y: -n.Y, Z: -n.Z}
	}
	return xf.applyNormal(model.Vector3{X: raw.X, Y: raw.Y, Z: -raw.Z})
}

// normalAgreement counts the face corners whose normal agrees with the
// Newell normal of its face under each convention. faces must still be in
// FBX order (counter-clockwise from outside) and index rawNormals through
// NormalIndices. A standard normal points along that Newell normal. A DayZ
// normal, once its Z is mirrored back, points against it, along the MLOD
// face order.
func normalAgreement(vertices []model.Vector3, faces []model.Face, rawNormals []model.Vector3) (dayzAgree, standardAgree int) {
	for _, face := range faces {
		corners := make([]model.Vector3, len(face.Indices))
		for i, pointIdx := range face.Indices {
			corners[i] = vertices[pointIdx]
		}
		faceNormal := newellNormal(corners)
		for _, normalIdx := range face.NormalIndices {
			raw := rawNormals[normalIdx]
			if dot3(faceNormal, vector3ToFloat64(model.Vector3{X: raw.X, Y: raw.Y, Z: -raw.Z})) < 0 {
				dayzAgree++
			}
			if dot3(faceNormal, vector3ToFloat64(raw)) > 0 {
				standardAgree++
			}
		}
	}
	return dayzAgree, standardAgree
}

// pickNormalConvention returns the convention more corners agree with,
// Standard on a tie (see NormalConventionAuto).
func pickNormalConvention(dayzAgree, standardAgree int) NormalConvention {
	if dayzAgree > standardAgree {
		return NormalConventionDayZ
	}
	return NormalConventionStandard
}
