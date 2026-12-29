package server

import (
	"context"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// prompt is a question that a client can offer in its menu. A name in braces
// in the text is an argument; all arguments are required.
type prompt struct {
	name, title, description, text string
	arguments                      []*mcp.PromptArgument
}

var prompts = []prompt{
	{
		name: "meteorites-near", title: "Meteorites near a place",
		description: "Which meteorites came down near a town, and what is special about them?",
		arguments:   []*mcp.PromptArgument{{Name: "place", Description: "a town or region", Required: true}},
		text: `Find the meteorites near {place}. Look up its coordinates and use meteorite_search with a radius of 100 km. If there are none, use a larger radius and say so. ` +
			`Tell which ones were seen falling, name the heaviest, and explain their classes in plain words. End with the source and its date.`,
	},
	{
		name: "sky-this-month", title: "The sky this month",
		description: "What passes the Earth soon, and is it dangerous?",
		text: `Use asteroid_approaches for the next 30 days and fireball_search for the latest fireballs. ` +
			`Name the closest and the largest passage, and compare the distances with that to the Moon. ` +
			`Look up the closest one with impact_risk. Be factual: a close passage is not a danger.`,
	},
	{
		name: "meteorite-report", title: "Report about one meteorite",
		description: "Everything that the data says about one meteorite.",
		arguments:   []*mcp.PromptArgument{{Name: "name", Description: "the name, for example Hoba", Required: true}},
		text: `Use meteorite_get for {name}. If the name is not exact, find it with meteorite_search. ` +
			`Compare its mass with the rest of its class with meteorite_stats. Mention every note about unusable values, and mark what you add from your own knowledge.`,
	},
}

func addPrompts(srv *mcp.Server) {
	for _, p := range prompts {
		srv.AddPrompt(&mcp.Prompt{
			Name: p.name, Title: p.title, Description: p.description, Arguments: p.arguments,
		}, p.get)
	}
}

func (p prompt) get(_ context.Context, req *mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
	text := p.text
	for _, a := range p.arguments {
		value := strings.TrimSpace(req.Params.Arguments[a.Name])
		if value == "" {
			return nil, fmt.Errorf("%s needs the argument %s", p.name, a.Name)
		}
		text = strings.ReplaceAll(text, "{"+a.Name+"}", value)
	}
	return &mcp.GetPromptResult{
		Description: p.description,
		Messages:    []*mcp.PromptMessage{{Role: "user", Content: &mcp.TextContent{Text: text}}},
	}, nil
}
