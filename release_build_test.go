package main_test

import (
	"debug/buildinfo"
	"debug/elf"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

// The plugin ships as a static, pure-Go binary that any Linux runs, whatever its glibc, built with the Go version go.mod's
// `toolchain` line pins. These tests fail a change that would make a release binary dynamic, or built with another Go version.

var toolchainLine = regexp.MustCompile(`(?m)^toolchain (go\d+\.\d+\.\d+)\s*$`)

// pinnedGoVersion is the Go version go.mod's toolchain line pins
func pinnedGoVersion(t *testing.T) string {
	t.Helper()
	mod, err := os.ReadFile("go.mod")
	require.NoError(t, err)
	m := toolchainLine.FindSubmatch(mod)
	require.NotNil(t, m, "go.mod has no `toolchain goX.Y.Z` line that pins the Go version the release is built with")
	return string(m[1])
}

// The Linux release binaries are statically linked and report the pinned Go version
func TestReleaseBinaries_LinuxIsStaticAndBuiltWithPinnedGo(t *testing.T) {
	pinned := pinnedGoVersion(t)

	for _, arch := range []string{"amd64", "arm64"} {
		t.Run(arch, func(t *testing.T) {
			bin := filepath.Join(t.TempDir(), "plugin")
			// built as the release builds it: for Linux, with cgo off
			cmd := exec.Command("go", "build", "-ldflags", "-s -w", "-o", bin, ".")
			cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS=linux", "GOARCH="+arch)
			output, err := cmd.CombinedOutput()
			require.NoError(t, err, "building the plugin with cgo off failed:\n%s", output)

			assertStaticLinuxBinary(t, bin)

			info, err := buildinfo.ReadFile(bin)
			require.NoError(t, err)
			assert.Equal(t, pinned, info.GoVersion, "the binary is built with another Go version than the one go.mod pins")
		})
	}
}

// assertStaticLinuxBinary checks a Linux binary has no program interpreter (the dynamic loader) and needs no shared library
func assertStaticLinuxBinary(t *testing.T, path string) {
	t.Helper()
	f, err := elf.Open(path)
	require.NoError(t, err)
	defer func() { _ = f.Close() }()

	for _, p := range f.Progs {
		assert.NotEqual(t, elf.PT_INTERP, p.Type, "the binary names a program interpreter, so it is dynamically linked")
	}
	libs, err := f.ImportedLibraries()
	require.NoError(t, err)
	assert.Empty(t, libs, "the binary needs shared libraries")
}

// The release config builds every binary with cgo off and names no C compiler
func TestReleaseConfig_GoreleaserBuildsWithCgoOff(t *testing.T) {
	data, err := os.ReadFile(".goreleaser.yml")
	require.NoError(t, err)
	assert.Empty(t, goreleaserProblems(t, data))
}

// The tag's publish builds with cgo off: it does not ask the shared workflow for its cgo build
func TestReleaseConfig_PublishWorkflowBuildsWithCgoOff(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(".github", "workflows", "registry-publish.yml"))
	require.NoError(t, err)
	assert.Empty(t, publishWorkflowProblems(t, data))

	candidate, err := os.ReadFile(filepath.Join(".github", "workflows", "test-candidate.yml"))
	require.NoError(t, err)
	assert.NotContains(t, string(candidate), "CGO_ENABLED=1", "the candidate snapshot builds with cgo on")
}

// goreleaserProblems lists what in a .goreleaser.yml would build a binary with cgo on
func goreleaserProblems(t *testing.T, data []byte) []string {
	t.Helper()
	var cfg struct {
		Builds []struct {
			ID    string   `yaml:"id"`
			Goos  []string `yaml:"goos"`
			Env   []string `yaml:"env"`
			Flags []string `yaml:"flags"`
		} `yaml:"builds"`
	}
	require.NoError(t, yaml.Unmarshal(data, &cfg))
	require.NotEmpty(t, cfg.Builds, "the config has no builds")

	var problems []string
	linux := 0
	for _, b := range cfg.Builds {
		off := false
		for _, e := range b.Env {
			switch {
			case e == "CGO_ENABLED=0":
				off = true
			case strings.HasPrefix(e, "CGO_ENABLED="):
				problems = append(problems, fmt.Sprintf("build %s sets %s", b.ID, e))
				off = false
			case strings.HasPrefix(e, "CC=") || strings.HasPrefix(e, "CXX="):
				problems = append(problems, fmt.Sprintf("build %s names a C compiler: %s", b.ID, e))
			}
		}
		if !off {
			problems = append(problems, fmt.Sprintf("build %s does not set CGO_ENABLED=0", b.ID))
		}
		for _, goos := range b.Goos {
			if goos == "linux" {
				linux++
			}
		}
	}
	if linux < 2 {
		problems = append(problems, fmt.Sprintf("expected a linux build for amd64 and one for arm64, found %d", linux))
	}
	return problems
}

// publishWorkflowProblems lists what in the tag's publish workflow would build with cgo on
func publishWorkflowProblems(t *testing.T, data []byte) []string {
	t.Helper()
	var wf struct {
		Jobs map[string]struct {
			With map[string]any `yaml:"with"`
		} `yaml:"jobs"`
	}
	require.NoError(t, yaml.Unmarshal(data, &wf))
	require.NotEmpty(t, wf.Jobs, "the workflow has no jobs")

	var problems []string
	for name, job := range wf.Jobs {
		if v, ok := job.With["useCgo"]; ok && fmt.Sprint(v) != "false" {
			problems = append(problems, fmt.Sprintf("job %s sets useCgo: %v", name, v))
		}
	}
	return problems
}

// The checks above catch a config that would build with cgo on
func TestReleaseConfig_ChecksCatchCgoOn(t *testing.T) {
	cgoGoreleaser := `
builds:
  - id: linux-amd64
    goos: [linux]
    goarch: [amd64]
    env:
      - CC=x86_64-linux-gnu-gcc
  - id: linux-arm64
    goos: [linux]
    goarch: [arm64]
    env:
      - CGO_ENABLED=1
`
	problems := goreleaserProblems(t, []byte(cgoGoreleaser))
	assert.Contains(t, problems, "build linux-amd64 names a C compiler: CC=x86_64-linux-gnu-gcc")
	assert.Contains(t, problems, "build linux-amd64 does not set CGO_ENABLED=0")
	assert.Contains(t, problems, "build linux-arm64 sets CGO_ENABLED=1")

	assert.Equal(t, []string{"job registry_publish_workflow_ghcr sets useCgo: true"},
		publishWorkflowProblems(t, []byte("jobs:\n  registry_publish_workflow_ghcr:\n    with:\n      useCgo: true\n")))
	assert.Empty(t, publishWorkflowProblems(t, []byte("jobs:\n  registry_publish_workflow_ghcr:\n    with:\n      pipeling: tailpipe\n")))
}
