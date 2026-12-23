package main

import (
	"context"
	"runtime"
	"runtime/debug"
	"strings"
)

// version is set when a release is built: -ldflags "-X main.version=1.2.3".
var version string

func (a *app) showVersion(_ context.Context, _ []string) error {
	name := "not a release"
	if version != "" {
		name = version
	}
	a.print("wspr " + a.style.bold(name))
	if a.detailed {
		info, _ := debug.ReadBuildInfo()
		for _, d := range buildDetails(info) {
			a.print("  " + a.style.dim(pad(d[0], 7)) + "  " + d[1])
		}
	}
	return a.printErr
}

// buildDetails is what it was built from and for, as names and values.
func buildDetails(info *debug.BuildInfo) [][2]string {
	vcs := map[string]string{}
	if info != nil {
		for _, s := range info.Settings {
			vcs[s.Key] = s.Value
		}
	}
	var details [][2]string
	if commit := vcs["vcs.revision"]; commit != "" {
		if vcs["vcs.modified"] == "true" {
			commit += ", with changes on top"
		}
		date := strings.TrimSuffix(strings.Replace(vcs["vcs.time"], "T", " ", 1), "Z") + " UTC"
		details = append(details, [2]string{"commit", commit}, [2]string{"date", date})
	}
	return append(details,
		[2]string{"go", strings.TrimPrefix(runtime.Version(), "go")},
		[2]string{"system", runtime.GOOS + "/" + runtime.GOARCH})
}
