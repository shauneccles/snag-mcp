package tools

import (
	"context"
	"crypto/sha256"
	"embed"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/extensions/skills"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// The skills this server ships beside its tools, served through the MCP
// Skills extension (io.modelcontextprotocol/skills): each file of a skill's
// folder is a resource at skill://<name>/<path>. Hosts that do not speak the
// extension never see them.
//
//go:embed skills
var skillFiles embed.FS

//go:embed instructions.md
var instructions string

// ServerOptions are the options the server is made with: instructions for
// every client, including those that load no skills; the Skills extension is
// declared, and the logging capability the SDK would otherwise default to is
// kept.
func ServerOptions() *mcp.ServerOptions {
	caps := &mcp.ServerCapabilities{Logging: &mcp.LoggingCapabilities{}}
	caps.AddExtension(skills.ExtensionID, nil)
	return &mcp.ServerOptions{Capabilities: caps, Instructions: instructions}
}

func registerSkills(s *mcp.Server) {
	names, err := fs.ReadDir(skillFiles, "skills")
	if err != nil {
		panic(err)
	}
	var catalog []*skills.Skill
	for _, n := range names {
		catalog = append(catalog, skillOf(s, n.Name()))
	}
	if err := skills.Add(s, catalog, nil); err != nil {
		panic(err)
	}
}

// skillOf registers every file of one skill as a resource and returns its
// catalog entry, with the SKILL.md's frontmatter and each file's digest.
func skillOf(s *mcp.Server, name string) *skills.Skill {
	root := path.Join("skills", name)
	var files []*skills.Resource
	var front skills.Frontmatter
	err := fs.WalkDir(skillFiles, root, func(p string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		b, err := skillFiles.ReadFile(p)
		if err != nil {
			return err
		}
		rel := strings.TrimPrefix(p, root+"/")
		uri := "skill://" + name + "/" + rel
		if rel == "SKILL.md" {
			front = frontmatter(string(b))
		}
		mime := "text/plain"
		if path.Ext(rel) == ".md" {
			mime = "text/markdown"
		}
		text := string(b)
		s.AddResource(&mcp.Resource{URI: uri, Name: name + "/" + rel, MIMEType: mime},
			func(context.Context, *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
				return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{{URI: uri, MIMEType: mime, Text: text}}}, nil
			})
		files = append(files, &skills.Resource{URI: uri, Digest: fmt.Sprintf("sha256:%x", sha256.Sum256(b)), Size: int64(len(b))})
		return nil
	})
	if err != nil {
		panic(err)
	}
	return &skills.Skill{URI: "skill://" + name + "/SKILL.md", Frontmatter: front, Resources: skills.StaticResources(files...)}
}

// frontmatter reads the "key: value" lines between a SKILL.md's --- fences.
// The skills here are ours, so a malformed one is a build mistake the tests
// catch, not input to recover from.
func frontmatter(md string) skills.Frontmatter {
	out := skills.Frontmatter{}
	lines := strings.Split(md, "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return out
	}
	for _, ln := range lines[1:] {
		if strings.TrimSpace(ln) == "---" {
			break
		}
		if k, v, ok := strings.Cut(ln, ":"); ok && strings.TrimSpace(k) != "" {
			out[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
	}
	return out
}
