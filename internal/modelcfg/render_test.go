package modelcfg_test

import (
	"math"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/jmhobbs/odol/internal/modelcfg"
	"github.com/jmhobbs/odol/p3d/model"
)

func TestRenderConfig(t *testing.T) {
	t.Parallel()

	discrete := true
	hideValue := float32(0.6)

	cfg := model.Config{
		Skeletons: []model.SkeletonClass{
			{
				Name:            "barrel_skeleton",
				SkeletonInherit: "",
				Bones: []model.SkeletonBone{
					{Name: "lid"},
					{Name: "lid2", Parent: "lid"},
				},
				IsDiscrete: &discrete,
			},
		},
		Models: []model.ModelClass{
			{
				Name:         "barrel",
				Parent:       "Default",
				SkeletonName: "barrel_skeleton",
				Sections:     []string{"lid", "camo"},
				Animations: []model.Animation{
					{
						ClassName:     "Lid",
						Type:          "hide",
						Source:        "lid",
						Selection:     "lid",
						SourceAddress: "clamp",
						MinValue:      0,
						MaxValue:      1,
						HideValue:     &hideValue,
					},
				},
			},
		},
	}

	got, err := modelcfg.Render(cfg)
	if err != nil {
		t.Fatalf("Render() returned error: %v", err)
	}

	for _, want := range []string{
		"class CfgSkeletons",
		`class barrel_skeleton : Default`,
		`"lid", ""`,
		`"lid2", "lid"`,
		"class CfgModels",
		`class barrel : Default`,
		`skeletonName = "barrel_skeleton";`,
		`sections[] =`,
		`class Lid`,
		`type = "hide";`,
		`hideValue = 0.6;`,
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("rendered config missing %q:\n%s", want, got)
		}
	}

	// The skeleton inherits from Default, so CfgSkeletons must declare one
	// before it. The Default in CfgModels is out of scope there.
	skeletons := strings.Index(got, "class CfgSkeletons")
	defaultClass := strings.Index(got, "class Default")
	skeleton := strings.Index(got, "class barrel_skeleton")
	if defaultClass < skeletons || skeleton < defaultClass {
		t.Fatalf("CfgSkeletons does not declare Default before barrel_skeleton:\n%s", got)
	}
}

func TestRenderConfigAnimationValues(t *testing.T) {
	t.Parallel()

	angle0 := float32(0)
	angle1 := float32(-2 * math.Pi)
	cfg := model.Config{
		Models: []model.ModelClass{
			{
				Name:   "bicycle",
				Parent: "Default",
				Animations: []model.Animation{
					{
						ClassName:     "Prevodnik",
						Type:          "rotationX",
						Source:        "user",
						Selection:     "prevodnik",
						Axis:          "osa_prevodnik",
						SourceAddress: "loop",
						MinValue:      1e-7,
						MaxValue:      1,
						Angle0:        &angle0,
						Angle1:        &angle1,
						AxisPosition:  &model.Vector3{X: 0.008, Y: 0.3, Z: 0.1},
						AxisDirection: &model.Vector3{X: 1},
					},
					{
						ClassName:      "Lost",
						Type:           "rotation",
						Source:         "user",
						Selection:      "lost",
						SourceAddress:  "clamp",
						MaxValue:       1,
						Angle0:         &angle0,
						Angle1:         &angle1,
						AxisPosition:   &model.Vector3{X: 0.5, Y: 1, Z: -0.25},
						AxisDirection:  &model.Vector3{X: 1},
						AxisCandidates: []string{"lost_axis", "lost_twin_axis"},
					},
				},
			},
		},
	}

	got, err := modelcfg.Render(cfg)
	require.NoError(t, err)

	for _, want := range []string{
		`axis = "osa_prevodnik";`,
		`minValue = 0.0000001;`,
		`angle0 = 0;`,
		`angle1 = -6.2831855;`,
		`// axis not recovered: pos (0.5, 1, -0.25) dir (1, 0, 0)`,
		`// axis candidates: "lost_axis", "lost_twin_axis"`,
	} {
		assert.Contains(t, got, want)
	}
	assert.Equal(t, 1, strings.Count(got, "axis not recovered"), "only Lost lacks an axis")
}
