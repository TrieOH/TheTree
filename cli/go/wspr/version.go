package main

import (
	"context"
	"regexp"
	"runtime"
	"runtime/debug"
	"strings"
)

// version is set when a release is built: -ldflags "-X main.version=v1.2.3".
// go install says it on its own.
var version string

// release is a version somebody tagged. Go makes up longer ones for the rest.
var release = regexp.MustCompile(`^v\d+\.\d+\.\d+$`)

func (a *app) showVersion(_ context.Context, _ []string) error {
	info, _ := debug.ReadBuildInfo()
	a.print("wspr " + a.style.bold(versionOf(version, info)))
	if a.detailed {
		for _, d := range buildDetails(info) {
			a.print("  " + a.style.dim(pad(d[0], 7)) + "  " + d[1])
		}
		if a.log != nil && a.log.path != "" {
			a.print("  " + a.style.dim(pad("log", 7)) + "  " + a.log.path)
		}
	}
	return a.printErr
}

func versionOf(set string, info *debug.BuildInfo) string {
	if set == "" && info != nil {
		set = info.Main.Version
	}
	if !release.MatchString(set) {
		return "not a release"
	}
	return strings.TrimPrefix(set, "v")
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
