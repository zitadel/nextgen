package mcp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"mime"
	"path"
	"regexp"
	"slices"
	"time"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"gopkg.in/yaml.v3"
)

// skillsExtension names the MCP Skills extension (SEP-2640), which the
// endpoint declares among its capabilities: a client that reads it learns
// how to work with the server from the server it talks to, at the version it
// talks to (ADR 092 §10).
const skillsExtension = "io.modelcontextprotocol/skills"

// skillTTL is how long a client may keep a skill's entry or file. A skill
// changes only with the server's version.
const skillTTL = 5 * time.Minute

// embeddedSkills are the skills the endpoint serves, one directory each.
//
// A skill ships in the binary and nowhere else. A host follows what a skill
// tells it, and must follow nothing a project stores (§7), so no skill is read
// from a project's data and a project cannot add one.
//
//go:embed skills
var embeddedSkills embed.FS

// skillName is the Agent Skills specification's rule for a name: lower-case
// letters, digits and single hyphens, at most 64 characters, which a skill's
// directory and its URI repeat.
var skillName = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// skill is one skill as the endpoint serves it: the entry skills/list and
// skills/get answer, and each of its files as a resource.
type skill struct {
	entry skillEntry
	files []skillFile
}

// skillFile is one file of a skill: its resource, and the bytes a read of it
// answers, which its entry's digest and size describe.
type skillFile struct {
	resource *sdk.Resource
	content  []byte
}

// skillEntry is a skill as the extension lists it.
type skillEntry struct {
	// URI is the skill's SKILL.md.
	URI string `json:"uri"`
	// Frontmatter is the SKILL.md's frontmatter as written.
	Frontmatter map[string]any `json:"frontmatter"`
	// Resources is every file of the skill, SKILL.md among them.
	Resources []skillResource `json:"resources"`
}

// skillResource is a file of a skill, with what a host checks its content
// against.
type skillResource struct {
	URI    string `json:"uri"`
	Digest string `json:"digest"`
	Size   int    `json:"size"`
}

type listSkillsParams struct {
	sdk.ParamsBase
	Cursor string `json:"cursor,omitempty"`
}

type listSkillsResult struct {
	sdk.ResultBase
	sdk.Cacheable
	ResultType string       `json:"resultType"`
	Skills     []skillEntry `json:"skills"`
}

type getSkillParams struct {
	sdk.ParamsBase
	URI string `json:"uri"`
}

type getSkillResult struct {
	sdk.ResultBase
	sdk.Cacheable
	ResultType string     `json:"resultType"`
	Skill      skillEntry `json:"skill"`
}

// readSkills reads the skills of fsys: each directory at its root is one
// skill, named by its directory, whose SKILL.md must name it too and say
// what it is for. It fails on a skill the extension could not serve, so a
// broken skill stops the endpoint's tests and not a client.
func readSkills(fsys fs.FS) ([]skill, error) {
	dirs, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, fmt.Errorf("read the skills: %w", err)
	}
	var skills []skill
	for _, dir := range dirs {
		if !dir.IsDir() {
			return nil, fmt.Errorf("skills: %s is no skill's directory", dir.Name())
		}
		read, err := readSkill(fsys, dir.Name())
		if err != nil {
			return nil, fmt.Errorf("skill %s: %w", dir.Name(), err)
		}
		skills = append(skills, read)
	}
	return skills, nil
}

func readSkill(fsys fs.FS, name string) (skill, error) {
	if len(name) > 64 || !skillName.MatchString(name) {
		return skill{}, errors.New("the name is not one the Agent Skills specification allows")
	}
	frontmatter, err := readFrontmatter(fsys, path.Join(name, "SKILL.md"))
	if err != nil {
		return skill{}, err
	}
	if frontmatter["name"] != name {
		return skill{}, errors.New("SKILL.md names another skill than its directory")
	}
	description, _ := frontmatter["description"].(string)
	if description == "" {
		return skill{}, errors.New("SKILL.md says nothing in its description")
	}
	root := "skill://" + name
	s := skill{entry: skillEntry{URI: root + "/SKILL.md", Frontmatter: frontmatter}}
	err = fs.WalkDir(fsys, name, func(file string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		content, err := fs.ReadFile(fsys, file)
		if err != nil {
			return err
		}
		uri := "skill://" + file
		digest := sha256.Sum256(content)
		resource := &sdk.Resource{URI: uri, Name: path.Base(file), MIMEType: mimeTypeOf(file), Size: int64(len(content))}
		if uri == s.entry.URI {
			resource.Name, resource.Description = name, description
		}
		s.files = append(s.files, skillFile{resource: resource, content: content})
		s.entry.Resources = append(s.entry.Resources, skillResource{
			URI:    uri,
			Digest: "sha256:" + hex.EncodeToString(digest[:]),
			Size:   len(content),
		})
		return nil
	})
	if err != nil {
		return skill{}, err
	}
	return s, nil
}

// readFrontmatter reads the YAML between a SKILL.md's opening and closing
// `---` lines as written, which the extension hands a host verbatim.
func readFrontmatter(fsys fs.FS, file string) (map[string]any, error) {
	content, err := fs.ReadFile(fsys, file)
	if err != nil {
		return nil, fmt.Errorf("read SKILL.md: %w", err)
	}
	const fence = "---\n"
	rest, ok := bytes.CutPrefix(content, []byte(fence))
	if !ok {
		return nil, errors.New("SKILL.md does not open with frontmatter")
	}
	block, _, ok := bytes.Cut(rest, []byte("\n"+fence))
	if !ok {
		return nil, errors.New("SKILL.md does not close its frontmatter")
	}
	var frontmatter map[string]any
	if err := yaml.Unmarshal(block, &frontmatter); err != nil {
		return nil, fmt.Errorf("SKILL.md's frontmatter: %w", err)
	}
	return frontmatter, nil
}

// mimeTypeOf is a skill file's media type: markdown as the extension asks,
// and what its extension names otherwise.
func mimeTypeOf(file string) string {
	if path.Ext(file) == ".md" {
		return "text/markdown"
	}
	if byExtension := mime.TypeByExtension(path.Ext(file)); byExtension != "" {
		return byExtension
	}
	return "text/plain"
}

// serveSkills adds the skills to the server: each file as a resource a
// client reads with resources/read, and skills/list and skills/get, which
// say which files make up each skill and what their content must be.
func serveSkills(server *sdk.Server, skills []skill) error {
	for _, s := range skills {
		for _, file := range s.files {
			server.AddResource(file.resource, readSkillFile(file))
		}
	}
	cacheable := sdk.Cacheable{TTLMs: int(skillTTL / time.Millisecond), CacheScope: "public"}
	if err := sdk.AddReceivingCustomMethod(server, "skills/list",
		func(_ context.Context, _ *sdk.ServerSession, params *listSkillsParams) (*listSkillsResult, error) {
			// Every skill fits one page, so a cursor is one this server never
			// gave out.
			if params != nil && params.Cursor != "" {
				return nil, &jsonrpc.Error{Code: jsonrpc.CodeInvalidParams, Message: "no page follows this cursor"}
			}
			entries := make([]skillEntry, 0, len(skills))
			for _, s := range skills {
				entries = append(entries, s.entry)
			}
			return &listSkillsResult{Cacheable: cacheable, ResultType: "complete", Skills: entries}, nil
		}); err != nil {
		return err
	}
	return sdk.AddReceivingCustomMethod(server, "skills/get",
		func(_ context.Context, _ *sdk.ServerSession, params *getSkillParams) (*getSkillResult, error) {
			i := slices.IndexFunc(skills, func(s skill) bool { return params != nil && s.entry.URI == params.URI })
			if i < 0 {
				return nil, &jsonrpc.Error{Code: jsonrpc.CodeInvalidParams, Message: "no skill of this server has that SKILL.md"}
			}
			return &getSkillResult{Cacheable: cacheable, ResultType: "complete", Skill: skills[i].entry}, nil
		})
}

// readSkillFile answers a read of one file of a skill with the bytes its
// entry describes.
func readSkillFile(file skillFile) sdk.ResourceHandler {
	return func(context.Context, *sdk.ReadResourceRequest) (*sdk.ReadResourceResult, error) {
		return &sdk.ReadResourceResult{Contents: []*sdk.ResourceContents{{
			URI:      file.resource.URI,
			MIMEType: file.resource.MIMEType,
			Text:     string(file.content),
		}}}, nil
	}
}
