package tools

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kensantoso/snag-mcp/internal/bunnings"
	"github.com/modelcontextprotocol/go-sdk/extensions/skills"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// A client that speaks the Skills extension finds both skills, and what it
// reads back of each is the file the catalog's digest describes.
func TestSkillsServed(t *testing.T) {
	srv := mcp.NewServer(&mcp.Implementation{Name: "snag", Version: "1"}, ServerOptions())
	Register(srv, &Deps{API: bunnings.New(1), ConfigPath: filepath.Join(t.TempDir(), "config.json")})
	ct, st := mcp.NewInMemoryTransports()
	ctx := context.Background()
	if _, err := srv.Connect(ctx, st, nil); err != nil {
		t.Fatal(err)
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "c", Version: "1"}, nil)
	if err := skills.AddMethods(client); err != nil {
		t.Fatal(err)
	}
	cs, err := client.Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()

	var got []*skills.Skill
	for s, err := range skills.List(ctx, cs, nil, nil) {
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, s)
	}
	if len(got) != 2 || got[0].URI != "skill://cut-list/SKILL.md" || !strings.HasPrefix(got[0].Frontmatter.Description(), "Turn a project's cut list") ||
		got[1].URI != "skill://shopping-trip/SKILL.md" || !strings.HasPrefix(got[1].Frontmatter.Description(), "Plan buying") {
		t.Fatalf("skills = %+v", got)
	}
	for _, s := range got {
		res, err := skills.Get(ctx, cs, &skills.GetSkillParams{URI: s.URI})
		if err != nil {
			t.Fatal(err)
		}
		r, err := cs.ReadResource(ctx, &mcp.ReadResourceParams{URI: res.Skill.URI})
		if err != nil {
			t.Fatal(err)
		}
		if err := skills.VerifySkillMD(res.Skill, []byte(r.Contents[0].Text)); err != nil {
			t.Fatal(err)
		}
	}
	// The tools are all still there beside it.
	tl, err := cs.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(tl.Tools) != 8 {
		t.Errorf("%d tools, want 8", len(tl.Tools))
	}
}
