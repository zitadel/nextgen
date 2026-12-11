package mcp

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// packagesDir is the repository's packages, where each SDK keeps its skill.
const packagesDir = "../../../../packages"

// sdkSkillSources reads every SDK skill of the repository, skill name to its
// files by path within the skill.
func sdkSkillSources(t *testing.T) map[string]map[string][]byte {
	t.Helper()
	dirs, err := filepath.Glob(filepath.Join(packagesDir, "sdk-*", "skills", "*", "SKILL.md"))
	require.NoError(t, err)
	require.NotEmpty(t, dirs, "the SDK skills are read from %s", packagesDir)
	sources := map[string]map[string][]byte{}
	for _, manifest := range dirs {
		dir := filepath.Dir(manifest)
		files := map[string][]byte{}
		require.NoError(t, fs.WalkDir(os.DirFS(dir), ".", func(file string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			content, err := os.ReadFile(filepath.Join(dir, file))
			files[file] = content
			return err
		}))
		sources[filepath.Base(dir)] = files
	}
	return sources
}

// The endpoint serves each SDK's skill as the SDK keeps it, so an agent
// connected to Zitadel learns to add sign-in to an app in every framework
// the SDKs cover. The binary embeds a copy, which must not drift from its
// source.
func TestSDKSkillsAreCopiesOfTheirSource(t *testing.T) {
	t.Parallel()
	const fix = "run `node scripts/sync-mcp-skills.mjs` from the repository root"
	sources := sdkSkillSources(t)
	served := map[string]map[string][]byte{}
	for _, s := range servedSkills(t) {
		name := strings.TrimSuffix(strings.TrimPrefix(s.entry.URI, "skill://"), "/SKILL.md")
		if !strings.HasPrefix(name, "zitadel-sdk-") {
			continue
		}
		files := map[string][]byte{}
		for _, file := range s.files {
			files[strings.TrimPrefix(file.resource.URI, "skill://"+name+"/")] = file.content
		}
		served[name] = files
	}

	for name, files := range sources {
		copied, ok := served[name]
		if !assert.True(t, ok, "the endpoint does not serve %s; %s", name, fix) {
			continue
		}
		for file, content := range files {
			assert.Equal(t, string(content), string(copied[file]), "%s differs from its source; %s", path.Join(name, file), fix)
		}
		for file := range copied {
			_, ok := files[file]
			assert.True(t, ok, "%s has no source; %s", path.Join(name, file), fix)
		}
	}
	for name := range served {
		_, ok := sources[name]
		assert.True(t, ok, "the endpoint serves %s, which no SDK has; %s", name, fix)
	}
}
