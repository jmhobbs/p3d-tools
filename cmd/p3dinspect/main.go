// Command p3dinspect summarizes a P3D model (MLOD or ODOL): LODs, point/
// face counts, textures, materials, named selections, and face orientation.
// With --strict it exits 1 when the orientation check finds a problem, for
// scripted audits.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/jmhobbs/odol/internal/inspect"
	"github.com/jmhobbs/odol/p3d/detector"
	"github.com/jmhobbs/odol/p3d/mlod"
	"github.com/jmhobbs/odol/p3d/model"
	"github.com/jmhobbs/odol/p3d/odol"
)

// errOrientationWarnings is returned in strict mode when the summary has
// orientation warnings.
var errOrientationWarnings = errors.New("orientation check found problems")

type runOptions struct {
	useJSON bool
	// strict makes run fail with errOrientationWarnings, after printing the
	// summary, when the orientation check raises any warning.
	strict bool
}

func main() {
	var options runOptions
	flag.BoolVar(&options.useJSON, "json", false, "output the summary as JSON instead of text")
	flag.BoolVar(&options.strict, "strict", false, "exit 1 when the face orientation check raises a warning")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, "usage: %s [--json] [--strict] <input.p3d>\n", os.Args[0])
		flag.PrintDefaults()
	}
	flag.Parse()

	args := flag.Args()
	if len(args) != 1 {
		flag.Usage()
		os.Exit(2)
	}

	if err := run(args[0], os.Stdout, options); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(path string, stdout io.Writer, options runOptions) error {
	format, err := detector.DetectFile(path)
	if err != nil {
		return err
	}

	parsed, err := parseModel(path, format)
	if err != nil {
		return err
	}

	summary := inspect.Summarize(parsed, format)

	if err := writeSummary(stdout, summary, options.useJSON); err != nil {
		return err
	}
	if options.strict && len(summary.Warnings) > 0 {
		return errOrientationWarnings
	}
	return nil
}

func writeSummary(stdout io.Writer, summary inspect.Summary, useJSON bool) error {
	if useJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(summary)
	}
	return inspect.WriteText(stdout, summary)
}

func parseModel(path string, format detector.P3DFormat) (*model.Model, error) {
	switch format.Family {
	case detector.P3DFamilyMLOD:
		return mlod.ParseFile(path)
	case detector.P3DFamilyODOL:
		return odol.ParseFile(path)
	default:
		return nil, fmt.Errorf("unsupported format for inspection: %s", format.String())
	}
}
