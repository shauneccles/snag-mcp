package tools

import (
	"context"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Every client gets the instructions on connecting, and every tool they name
// is one the server has: a renamed or removed tool would send agents after
// something that is not there.
func TestInstructions(t *testing.T) {
	srv := mcp.NewServer(&mcp.Implementation{Name: "snag", Version: "t"}, ServerOptions())
	Register(srv, &Deps{ConfigPath: filepath.Join(t.TempDir(), "config.json")})
	ct, st := mcp.NewInMemoryTransports()
	ctx := context.Background()
	if _, err := srv.Connect(ctx, st, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "c", Version: "1"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cs.Close()
	got := cs.InitializeResult().Instructions
	if !strings.Contains(got, "set_location") || !strings.Contains(got, "check_list once") {
		t.Fatalf("instructions = %q", got)
	}
	var tools []string
	for tool, err := range cs.Tools(ctx, nil) {
		if err != nil {
			t.Fatal(err)
		}
		tools = append(tools, tool.Name)
	}
	named := regexp.MustCompile(`\b(?:get|search|check|set|plan)_[a-z_]+\b`).FindAllString(got, -1)
	for _, n := range named {
		if !slices.Contains(tools, n) {
			t.Errorf("instructions name %s, which is not a tool (%v)", n, tools)
		}
	}
	if len(named) < 8 {
		t.Errorf("instructions name only %v", named)
	}
}
