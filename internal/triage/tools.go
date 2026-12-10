package triage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/Aakash-Gupta101/helpdesk-ai/internal/ai"
	"github.com/Aakash-Gupta101/helpdesk-ai/internal/model"
)

const (
	similarLimit = 5 // course, lessons 23.5 and 23.8
	kbLimit      = 3
	snippetLen   = 400 // keep tool results short: a small local model reads every word
)

// draft is filled in by the write tools during one run. Nothing is saved
// to the database here; the worker saves it only if the whole run succeeds.
type draft struct {
	category model.Category
	priority model.Priority
	reply    string
	triaged  bool
	drafted  bool
	// searchStep is the model call that last ran a search. A draft is only
	// accepted from a later call, after the model has read the results.
	searchStep int
}

// tools returns the four tools for one ticket. Two only read (the searches)
// and two only write to the in-memory draft. No tool can send a message,
// change a ticket or read another customer's data.
func (t *Triager) tools(ticket *model.Ticket, d *draft) []ai.ToolSpec {
	return []ai.ToolSpec{
		ai.NewTool("search_similar_tickets",
			"Find resolved tickets like this one, with the staff reply.",
			queryParams("2 to 4 keywords"),
			func(ctx context.Context, args json.RawMessage) (string, error) {
				query, err := parseQuery(args, ticket.Subject)
				if err != nil {
					return "", err
				}
				d.searchStep = ai.StepFromContext(ctx)
				found, err := t.search.SearchSimilar(ctx, ticket.ID, query, similarLimit)
				if err != nil {
					return "", errors.New("search failed, continue without similar tickets")
				}
				if len(found) == 0 {
					return "No similar resolved tickets found. Try fewer or simpler keywords, or continue.", nil
				}
				var b strings.Builder
				fmt.Fprintf(&b, "Found %d similar resolved tickets:\n", len(found))
				for _, s := range found {
					fmt.Fprintf(&b, "\n[#%d] %s (category %s, priority %s)\nStaff reply: %s\n",
						s.ID, s.Subject, s.Category, s.Priority, shorten(s.StaffReply))
				}
				return b.String(), nil
			}),

		ai.NewTool("search_kb",
			"Find knowledge base articles. Base the reply on them.",
			queryParams("2 to 4 keywords"),
			func(ctx context.Context, args json.RawMessage) (string, error) {
				query, err := parseQuery(args, ticket.Subject)
				if err != nil {
					return "", err
				}
				d.searchStep = ai.StepFromContext(ctx)
				found, err := t.search.SearchKB(ctx, query, kbLimit)
				if err != nil {
					return "", errors.New("search failed, continue without knowledge base articles")
				}
				if len(found) == 0 {
					return "No knowledge base articles found. Try fewer or simpler keywords, or continue.", nil
				}
				var b strings.Builder
				fmt.Fprintf(&b, "Found %d articles:\n", len(found))
				for _, a := range found {
					fmt.Fprintf(&b, "\n## %s\n%s\n", a.Title, shorten(a.Body))
				}
				return b.String(), nil
			}),

		ai.NewTool("set_triage",
			"Set category and priority. Call once.",
			map[string]any{
				"type": "object",
				"properties": map[string]any{
					"category": map[string]any{"type": "string", "enum": model.Categories()},
					"priority": map[string]any{"type": "string", "enum": model.Priorities()},
				},
				"required": []string{"category", "priority"},
			},
			func(_ context.Context, args json.RawMessage) (string, error) {
				if d.triaged {
					return "", errors.New("set_triage was already called; do not call it again")
				}
				var in struct {
					Category string `json:"category"`
					Priority string `json:"priority"`
				}
				if err := json.Unmarshal(args, &in); err != nil {
					return "", fmt.Errorf("arguments must be a JSON object: %v", err)
				}
				category := model.Category(strings.ToLower(strings.TrimSpace(in.Category)))
				priority := model.Priority(strings.ToLower(strings.TrimSpace(in.Priority)))
				if !slices.Contains(model.Categories(), category) {
					return "", fmt.Errorf("invalid category %q: must be one of billing, technical, account, other", in.Category)
				}
				if !slices.Contains(model.Priorities(), priority) {
					return "", fmt.Errorf("invalid priority %q: must be one of low, medium, high, urgent", in.Priority)
				}
				d.category, d.priority, d.triaged = category, priority, true
				return "Triage saved. Next, call draft_reply if you have not yet.", nil
			}),

		ai.NewTool("draft_reply",
			"Write the reply to the customer. A human reviews it first. Call once, after searching.",
			map[string]any{
				"type": "object",
				"properties": map[string]any{
					"reply": map[string]any{"type": "string"},
				},
				"required": []string{"reply"},
			},
			func(ctx context.Context, args json.RawMessage) (string, error) {
				if d.drafted {
					return "", errors.New("draft_reply was already called; do not call it again")
				}
				if d.searchStep == 0 || d.searchStep >= ai.StepFromContext(ctx) {
					return "", errors.New("not saved: read the search results first, then call draft_reply again in your next turn")
				}
				var in struct {
					Reply string `json:"reply"`
				}
				if err := json.Unmarshal(args, &in); err != nil {
					return "", fmt.Errorf("arguments must be a JSON object: %v", err)
				}
				if in.Reply = strings.TrimSpace(in.Reply); in.Reply == "" {
					return "", errors.New("reply must not be empty")
				}
				d.reply, d.drafted = in.Reply, true
				return "Draft saved. Call set_triage if you have not yet, then answer with a one-sentence summary.", nil
			}),
	}
}

// reminder tells the model which required step it skipped, if any.
func (d *draft) reminder() string {
	switch {
	case d.searchStep == 0:
		return "You have not searched yet. Call search_kb and search_similar_tickets with 2 to 4 keywords."
	case !d.triaged:
		return "You have not called set_triage yet. Call it now with a category and a priority."
	case !d.drafted:
		return "You have not called draft_reply yet. Use the search results above and call draft_reply now."
	}
	return ""
}

func queryParams(description string) map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"query": map[string]any{"type": "string", "description": description},
		},
		"required": []string{"query"},
	}
}

// parseQuery reads the search words. Small models sometimes send an empty
// query; then the ticket subject is used, so the search still finds something.
func parseQuery(args json.RawMessage, fallback string) (string, error) {
	var in struct {
		Query string `json:"query"`
	}
	if err := json.Unmarshal(args, &in); err != nil {
		return "", fmt.Errorf("arguments must be a JSON object: %v", err)
	}
	if in.Query = strings.TrimSpace(in.Query); in.Query != "" {
		return in.Query, nil
	}
	if fallback = strings.TrimSpace(fallback); fallback != "" {
		return fallback, nil
	}
	return "", errors.New("query must not be empty")
}

func shorten(s string) string {
	if len(s) <= snippetLen {
		return s
	}
	return s[:snippetLen] + "..."
}
