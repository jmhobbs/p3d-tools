package modelcfg

import (
	"bytes"
	"strconv"
	"strings"
	"text/template"

	"github.com/jmhobbs/odol/p3d/model"
)

var cfgTemplate = template.Must(template.New("model.cfg").Funcs(template.FuncMap{
	"isLast": func(i, n int) bool { return i == n-1 },
	"parentOr": func(s, def string) string {
		if s == "" {
			return def
		}
		return s
	},
	"derefBool":    func(b *bool) bool { return *b },
	"derefFloat":   func(f *float32) float32 { return *f },
	"formatFloat":  formatFloat,
	"formatVector": formatVector,
	"quoteList":    quoteList,
}).Parse(`class CfgSkeletons
{
	class Default
	{
		isDiscrete = 1;
		skeletonInherit = "";
		skeletonBones[] = {};
	};
{{- range .Skeletons}}
	class {{.Name}} : {{parentOr .Parent "Default"}}
	{
		skeletonInherit = {{printf "%q" .SkeletonInherit}};
{{- if .IsDiscrete}}
		isDiscrete = {{if derefBool .IsDiscrete}}1{{else}}0{{end}};
{{- end}}
		SkeletonBones[] =
		{
{{- $n := len .Bones}}
{{- range $i, $bone := .Bones}}
			{{printf "%q" $bone.Name}}, {{printf "%q" $bone.Parent}}{{if not (isLast $i $n)}},{{end}}
{{- end}}
		};
{{- if .PivotsModel}}
		pivotsModel = {{printf "%q" .PivotsModel}};
{{- end}}
	};
{{- end}}
};
class CfgModels
{
	class Default
	{
		sections[] = {};
		sectionsInherit = "";
		skeletonName = "";
	};
{{- range .Models}}
	class {{.Name}} : {{parentOr .Parent "Default"}}
	{
		sectionsInherit = {{printf "%q" .SectionsInherit}};
		sections[] =
		{
{{- $n := len .Sections}}
{{- range $i, $section := .Sections}}
			{{printf "%q" $section}}{{if not (isLast $i $n)}},{{end}}
{{- end}}
		};
		skeletonName = {{printf "%q" .SkeletonName}};
		class Animations
		{
{{- range .Animations}}
			class {{.ClassName}}
			{
				type = {{printf "%q" .Type}};
				source = {{printf "%q" .Source}};
{{- if .Selection}}
				selection = {{printf "%q" .Selection}};
{{- end}}
{{- if .Axis}}
				axis = {{printf "%q" .Axis}};
{{- else if and .AxisPosition .AxisDirection}}
				// axis not recovered: pos ({{formatVector .AxisPosition}}) dir ({{formatVector .AxisDirection}})
{{- if .AxisCandidates}}
				// axis candidates: {{quoteList .AxisCandidates}}
{{- end}}
{{- end}}
{{- if .Memory}}
				memory = {{if derefBool .Memory}}true{{else}}false{{end}};
{{- end}}
{{- if .SourceAddress}}
				sourceAddress = {{printf "%q" .SourceAddress}};
{{- end}}
				minValue = {{formatFloat .MinValue}};
				maxValue = {{formatFloat .MaxValue}};
{{- if .Angle0}}
				angle0 = {{formatFloat (derefFloat .Angle0)}};
{{- end}}
{{- if .Angle1}}
				angle1 = {{formatFloat (derefFloat .Angle1)}};
{{- end}}
{{- if .Offset0}}
				offset0 = {{formatFloat (derefFloat .Offset0)}};
{{- end}}
{{- if .Offset1}}
				offset1 = {{formatFloat (derefFloat .Offset1)}};
{{- end}}
{{- if .HideValue}}
				hideValue = {{formatFloat (derefFloat .HideValue)}};
{{- end}}
			};
{{- end}}
		};
	};
{{- end}}
};
`))

// formatFloat writes the fewest digits that read back as the same float32,
// in plain decimal so config parsers need not accept exponents.
func formatFloat(v float32) string {
	return strconv.FormatFloat(float64(v), 'f', -1, 32)
}

func formatVector(v *model.Vector3) string {
	return strings.Join([]string{formatFloat(v.X), formatFloat(v.Y), formatFloat(v.Z)}, ", ")
}

func quoteList(values []string) string {
	quoted := make([]string, 0, len(values))
	for _, value := range values {
		quoted = append(quoted, strconv.Quote(value))
	}
	return strings.Join(quoted, ", ")
}

func Render(cfg model.Config) (string, error) {
	var b bytes.Buffer
	if err := cfgTemplate.Execute(&b, cfg); err != nil {
		return "", err
	}
	return b.String(), nil
}
