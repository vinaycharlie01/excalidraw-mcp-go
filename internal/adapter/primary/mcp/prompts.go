package mcp

import (
	"context"
	"fmt"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// prompt is a ready-made request people pick from their client's menu.
type prompt struct {
	name, title, description string
	args                     []*mcp.PromptArgument
	text                     func(args map[string]string) string
}

var prompts = []prompt{
	{
		"draw", "Draw something", "Turn a description into a diagram.",
		[]*mcp.PromptArgument{{Name: "what", Title: "What should I draw?", Description: "For example: how a user signs in, or the steps of our release.", Required: true}},
		func(a map[string]string) string {
			return fmt.Sprintf("Draw a clear, friendly diagram of this: %s\n\n"+
				"Pick the kind of picture that explains it best. Use short everyday labels, at most about 12 boxes, and one color per kind of thing. "+
				"Then check it with validate_diagram, fix what it finds, and tell me in two sentences how to read it.", a["what"])
		},
	},
	{
		"explain_project", "Explain a project", "Draw how the parts of the current project fit together.",
		[]*mcp.PromptArgument{{Name: "focus", Title: "Anything to focus on?", Description: "For example: the payment flow. Leave empty for the big picture."}},
		func(a map[string]string) string {
			focus := "the big picture"
			if f := strings.TrimSpace(a["focus"]); f != "" {
				focus = f
			}

			return fmt.Sprintf("Look through this project and draw how it works, focusing on %s.\n\n"+
				"Only show what you found in the project. Name the parts so that someone new understands them, group what belongs together, and say on each arrow what happens. "+
				"Afterwards walk me through the picture in a few plain sentences.", focus)
		},
	},
	{
		"tidy_up", "Tidy up my diagram", "Make the current diagram easier to read without changing what it says.",
		nil,
		func(map[string]string) string {
			return "Tidy up the diagram we are working on, including the edits I made by hand.\n\n" +
				"Look at it with describe_diagram and validate_diagram, then fix overlaps, line things up, make small text bigger and use colors consistently. " +
				"Keep every box, arrow and word. Tell me briefly what you improved."
		},
	},
}

func registerPrompts(s *mcp.Server) {
	for _, p := range prompts {
		s.AddPrompt(&mcp.Prompt{Name: p.name, Title: p.title, Description: p.description, Arguments: p.args},
			func(_ context.Context, r *mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
				for _, a := range p.args {
					if a.Required && strings.TrimSpace(r.Params.Arguments[a.Name]) == "" {
						return nil, fmt.Errorf("please say what you would like: %q is empty", a.Name)
					}
				}

				return &mcp.GetPromptResult{
					Description: p.description,
					Messages:    []*mcp.PromptMessage{{Role: "user", Content: &mcp.TextContent{Text: p.text(r.Params.Arguments)}}},
				}, nil
			})
	}
}
