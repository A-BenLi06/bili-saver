// Package buildinfo distinguishes local builds from injected release versions.
package buildinfo

import (
	"runtime/debug"
	"strings"
)

// Version preserves an explicitly injected version. Unstamped builds use the
// compiler's VCS metadata when available, without executing Git at runtime.
func Version(injected string) string {
	info, _ := debug.ReadBuildInfo()
	return resolveVersion(injected, info)
}

func resolveVersion(injected string, info *debug.BuildInfo) string {
	if injected != "" && injected != "dev" {
		return injected
	}
	const development = "0.0.0-dev"
	if info == nil {
		return development
	}
	var vcs, revision, modified string
	for _, setting := range info.Settings {
		switch setting.Key {
		case "vcs":
			vcs = setting.Value
		case "vcs.revision":
			revision = strings.ToLower(setting.Value)
		case "vcs.modified":
			modified = setting.Value
		}
	}
	if vcs != "git" || len(revision) < 12 {
		return development
	}
	for _, digit := range revision {
		if !(digit >= '0' && digit <= '9' || digit >= 'a' && digit <= 'f') {
			return development
		}
	}
	result := development + "+g" + revision[:12]
	if modified == "true" {
		result += ".dirty"
	}
	return result
}
