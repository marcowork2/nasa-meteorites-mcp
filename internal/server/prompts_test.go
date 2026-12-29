package server

import (
	"regexp"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestPromptsUseExistingTools(t *testing.T) {
	cs := connect(t, fakeMeteorites{}, &fakeFireballs{})
	tools, err := cs.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	known := map[string]bool{}
	for _, tool := range tools.Tools {
		known[tool.Name] = true
	}
	list, err := cs.ListPrompts(t.Context(), nil)
	if err != nil || len(list.Prompts) != len(prompts) {
		t.Fatalf("got %d prompts, %v", len(list.Prompts), err)
	}
	for _, p := range list.Prompts {
		args := map[string]string{}
		for _, a := range p.Arguments {
			args[a.Name] = "Utrecht"
		}
		res, err := cs.GetPrompt(t.Context(), &mcp.GetPromptParams{Name: p.Name, Arguments: args})
		if err != nil {
			t.Fatal(err)
		}
		text := res.Messages[0].Content.(*mcp.TextContent).Text
		if strings.ContainsAny(text, "{}") || len(args) > 0 && !strings.Contains(text, "Utrecht") {
			t.Errorf("%s: the argument is not filled in: %s", p.Name, text)
		}
		used := regexp.MustCompile(`[a-z]+_[a-z]+`).FindAllString(text, -1)
		if len(used) == 0 {
			t.Errorf("%s names no tool", p.Name)
		}
		for _, name := range used {
			if !known[name] {
				t.Errorf("%s names the unknown tool %s", p.Name, name)
			}
		}
	}
}

func TestPromptNeedsItsArgument(t *testing.T) {
	cs := connect(t, fakeMeteorites{}, &fakeFireballs{})
	_, err := cs.GetPrompt(t.Context(), &mcp.GetPromptParams{Name: "meteorites-near", Arguments: map[string]string{"place": " "}})
	if err == nil || !strings.Contains(err.Error(), "place") {
		t.Errorf("err = %v", err)
	}
}
