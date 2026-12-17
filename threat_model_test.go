package main_test

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	"github.com/turbot/tailpipe-plugin-pipes/config"
)

// THREAT-MODEL.md names the assets, the trust boundaries and the controls that guard the Pipes API token and the release secrets.
// These tests fail when it is missing, when a workflow, a secret or a connection field is not recorded in it, or when a workflow
// stops matching what it says. A change that moves the token somewhere new or widens a workflow's secrets updates the model in
// the same PR.

func readRepoFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err, "%s is missing", path)
	return string(data)
}

// workflow is the part of a workflow file these tests read
type workflow struct {
	On          any                       `yaml:"on"`
	Permissions any                       `yaml:"permissions"`
	Jobs        map[string]map[string]any `yaml:"jobs"`
}

func readWorkflow(t *testing.T, name string) workflow {
	t.Helper()
	var w workflow
	require.NoError(t, yaml.Unmarshal([]byte(readRepoFile(t, filepath.Join(".github", "workflows", name))), &w))
	return w
}

func workflowNames(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(".github", "workflows", "*.yml"))
	require.NoError(t, err)
	more, err := filepath.Glob(filepath.Join(".github", "workflows", "*.yaml"))
	require.NoError(t, err)
	files = append(files, more...)
	require.NotEmpty(t, files)
	var names []string
	for _, f := range files {
		names = append(names, filepath.Base(f))
	}
	sort.Strings(names)
	return names
}

// The model exists and names its parts
func TestThreatModel_NamesAssetsAndBoundaries(t *testing.T) {
	model := readRepoFile(t, "THREAT-MODEL.md")
	for _, want := range []string{
		"## Assets", "## Boundaries and their controls", "## Who can reach what",
		"Pipes API token", "Org handle", "audit log rows", "actor IP", "Release secrets",
		"Authorization", "path-escaped", "pull_request_target", "persist-credentials",
	} {
		assert.Contains(t, model, want, "THREAT-MODEL.md does not mention %q", want)
	}
}

// Every workflow file has a boundary written for it, so a new workflow cannot arrive unrecorded
func TestThreatModel_NamesEveryWorkflow(t *testing.T) {
	model := readRepoFile(t, "THREAT-MODEL.md")
	for _, name := range workflowNames(t) {
		assert.Contains(t, model, "`"+name+"`", "workflow %s is not recorded in THREAT-MODEL.md", name)
	}
}

// Every secret a workflow uses is named as an asset
func TestThreatModel_NamesEverySecret(t *testing.T) {
	model := readRepoFile(t, "THREAT-MODEL.md")
	secretRef := regexp.MustCompile(`secrets\.([A-Za-z0-9_]+)`)
	for _, name := range workflowNames(t) {
		for _, m := range secretRef.FindAllStringSubmatch(readRepoFile(t, filepath.Join(".github", "workflows", name)), -1) {
			if m[1] == "GITHUB_TOKEN" {
				continue
			}
			assert.Contains(t, model, m[1], "secret %s used by %s is not recorded in THREAT-MODEL.md", m[1], name)
		}
	}
}

// The connection carries the token and the org handle, and no host: the plugin cannot be pointed at another server. A new field
// must be recorded in the model first.
func TestThreatModel_ConnectionHasOnlyRecordedFields(t *testing.T) {
	model := readRepoFile(t, "THREAT-MODEL.md")
	typ := reflect.TypeOf(config.PipesConnection{})
	var fields []string
	for i := 0; i < typ.NumField(); i++ {
		tag := typ.Field(i).Tag.Get("hcl")
		fields = append(fields, tag)
		assert.Contains(t, model, "`"+tag+"`", "connection field %q is not recorded in THREAT-MODEL.md", tag)
	}
	assert.ElementsMatch(t, []string{"token", "org_handle"}, fields,
		"the connection gained a field: record it in THREAT-MODEL.md, and check that it cannot move the token to another host")
}

// The API token goes only in the Authorization header, and the plugin never sets a host or turns on the SDK's request dump
func TestThreatModel_TokenOnlyInAuthorizationHeader(t *testing.T) {
	tokenField := regexp.MustCompile(`\.Token\b`)
	var uses []string
	err := filepath.Walk(".", func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		src := readRepoFile(t, path)
		if tokenField.MatchString(src) {
			uses = append(uses, path)
		}
		for _, banned := range []string{"Debug = true", ".Host =", "Scheme =", "Servers =", "Servers[", "OperationServers", "ContextServer"} {
			assert.NotContains(t, src, banned, "%s sets %q: the model says the API host is the SDK's fixed default and no request dump is on", path, banned)
		}
		return nil
	})
	require.NoError(t, err)
	assert.Equal(t, []string{filepath.Join("config", "pipes_connection.go"), filepath.Join("sources", "audit_log_api", "audit_log_api_source.go")}, uses,
		"the token is read in another file: record the new place in THREAT-MODEL.md")

	src := readRepoFile(t, filepath.Join("sources", "audit_log_api", "audit_log_api_source.go"))
	assert.Equal(t, 1, strings.Count(src, "Connection.Token"), "the token is used more than once in the source")
	assert.Contains(t, src, `AddDefaultHeader("Authorization", fmt.Sprintf("Bearer %s", s.Connection.Token))`)
}

// The workflows that hold or can reach secrets still have the controls the model records
func TestThreatModel_WorkflowControlsHold(t *testing.T) {
	pinnedUses := regexp.MustCompile(`(?m)^\s*uses:\s*\S+@[0-9a-f]{40}\b`)
	var secretsLine = regexp.MustCompile(`(?m)^\s*secrets:`)

	t.Run("shipyard-pr takes no secret and checks out nothing of its own", func(t *testing.T) {
		src := readRepoFile(t, ".github/workflows/shipyard-pr.yml")
		assert.False(t, secretsLine.MatchString(src), "shipyard-pr.yml passes secrets, but runs on pull_request_target")
		assert.NotContains(t, src, "actions/checkout")
		assert.Equal(t, map[string]any{}, readWorkflow(t, "shipyard-pr.yml").Permissions, "top-level permissions must stay empty")
	})

	t.Run("pull_request_target is used by shipyard-pr only", func(t *testing.T) {
		for _, name := range workflowNames(t) {
			if name == "shipyard-pr.yml" {
				continue
			}
			assert.NotContains(t, readRepoFile(t, filepath.Join(".github", "workflows", name)), "pull_request_target", name)
		}
	})

	t.Run("registry-publish passes no secret and is pinned to a commit", func(t *testing.T) {
		src := readRepoFile(t, ".github/workflows/registry-publish.yml")
		assert.False(t, secretsLine.MatchString(src), "registry-publish.yml passes secrets")
		assert.NotContains(t, src, "secrets.")
		assert.Regexp(t, pinnedUses, src, "the shared publish workflow must be pinned to a commit, not a branch")
	})

	t.Run("shipyard-release names its secrets and never inherits", func(t *testing.T) {
		src := readRepoFile(t, ".github/workflows/shipyard-release.yml")
		assert.NotContains(t, src, "secrets: inherit")
		assert.Equal(t, map[string]any{}, readWorkflow(t, "shipyard-release.yml").Permissions, "top-level permissions must stay empty")
	})

	t.Run("test workflows hold no secret and a read-only token", func(t *testing.T) {
		for _, name := range []string{"test-pr.yml", "test-candidate.yml"} {
			src := readRepoFile(t, filepath.Join(".github", "workflows", name))
			assert.NotContains(t, src, "secrets.", name)
			assert.False(t, secretsLine.MatchString(src), name)
			assert.Equal(t, map[string]any{"contents": "read"}, readWorkflow(t, name).Permissions, name)
			checkouts := 0
			for jobName, job := range readWorkflow(t, name).Jobs {
				steps, _ := job["steps"].([]any)
				for i, s := range steps {
					step, _ := s.(map[string]any)
					uses, _ := step["uses"].(string)
					if !strings.HasPrefix(uses, "actions/checkout@") {
						continue
					}
					checkouts++
					with, _ := step["with"].(map[string]any)
					assert.Equal(t, false, with["persist-credentials"], "%s job %s step %d: checkout must set persist-credentials: false", name, jobName, i+1)
				}
			}
			assert.NotZero(t, checkouts, "%s has no checkout step: update this check", name)
		}
	})

	t.Run("actions: write is held by the shipyard workflows only", func(t *testing.T) {
		for _, name := range workflowNames(t) {
			if strings.HasPrefix(name, "shipyard-") {
				continue
			}
			assert.NotContains(t, readRepoFile(t, filepath.Join(".github", "workflows", name)), "actions: write", "only the shipyard workflows hold actions: write (%s does)", name)
		}
	})

	t.Run("no workflow inherits secrets", func(t *testing.T) {
		for _, name := range workflowNames(t) {
			assert.NotContains(t, readRepoFile(t, filepath.Join(".github", "workflows", name)), "secrets: inherit", name)
		}
	})
}
