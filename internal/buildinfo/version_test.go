package buildinfo

import (
	"runtime/debug"
	"testing"
)

func TestDevelopmentVersion(t *testing.T) {
	for _, tc := range []struct {
		name     string
		vcs      string
		revision string
		modified string
		want     string
	}{
		{"clean", "git", "012345abcdef012345abcdef012345abcdef0123", "false", "0.0.0-dev+g012345abcdef"},
		{"dirty", "git", "012345abcdef012345abcdef012345abcdef0123", "true", "0.0.0-dev+g012345abcdef.dirty"},
		{"uppercase", "git", "ABCDEF0123456789", "false", "0.0.0-dev+gabcdef012345"},
		{"missing revision", "git", "", "true", "0.0.0-dev"},
		{"short revision", "git", "0123", "false", "0.0.0-dev"},
		{"invalid revision", "git", "012345abcdef!", "false", "0.0.0-dev"},
		{"other vcs", "svn", "123456789012", "false", "0.0.0-dev"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			info := &debug.BuildInfo{Settings: []debug.BuildSetting{
				{Key: "vcs", Value: tc.vcs},
				{Key: "vcs.revision", Value: tc.revision},
				{Key: "vcs.modified", Value: tc.modified},
			}}
			if got := resolveVersion("dev", info); got != tc.want {
				t.Fatalf("Version = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestVersionWithoutBuildInfo(t *testing.T) {
	for _, info := range []*debug.BuildInfo{nil, {}} {
		for _, injected := range []string{"", "dev"} {
			if got := resolveVersion(injected, info); got != "0.0.0-dev" {
				t.Fatalf("Version(%q, %v) = %q", injected, info, got)
			}
		}
	}
}

func TestInjectedVersionIsPreserved(t *testing.T) {
	info := &debug.BuildInfo{Settings: []debug.BuildSetting{
		{Key: "vcs", Value: "git"},
		{Key: "vcs.revision", Value: "012345abcdef012345abcdef012345abcdef0123"},
		{Key: "vcs.modified", Value: "true"},
	}}
	for _, injected := range []string{"1.2.3", "0.2.0-rc.1", "0.0.0-ci"} {
		if got := resolveVersion(injected, info); got != injected {
			t.Fatalf("injected %q changed to %q", injected, got)
		}
	}
	if got := Version("0.0.0-ci"); got != "0.0.0-ci" {
		t.Fatalf("public Version changed the linker value to %q", got)
	}
}
