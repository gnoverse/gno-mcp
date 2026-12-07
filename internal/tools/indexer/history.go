package indexer

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/gnoverse/gno-mcp/internal/budget"
	indexerpkg "github.com/gnoverse/gno-mcp/internal/indexer"
	"github.com/gnoverse/gno-mcp/internal/server"
)

// RegisterHistory wires the gno_history tool into s. The resolver maps a
// profile name to the indexerpkg.Client used to satisfy calls.
//
// gno_history returns the full deploy + transaction log for a realm in
// chronological order. Use gno_activity to filter by time range, and
// gno_read (outline) to explore function signatures.
func RegisterHistory(s *server.Server, resolve indexerpkg.Resolver) {
	s.Registry().Add(&server.Tool{
		Name: "gno_history",
		Description: "Return the complete deploy and transaction log for a realm via the tx-indexer. " +
			"Lists every transaction touching the realm in chronological order, including deploys " +
			"(MsgAddPackage), calls (MsgCall), and script runs (MsgRun). " +
			"A failed transaction is marked status=failed with the chain's error. " +
			"Use gno_activity to filter by time range; use gno_read (outline) to explore function signatures.",
		InputSchema: historyInputSchema(s),
		OutputKind:  server.OutputText,
		Capability:  server.CapIndexerRead,
		Annotations: server.Annotations{ReadOnly: true, Idempotent: true, OpenWorld: true},
		Handler:     historyHandler(resolve),
	})
}

func historyHandler(resolve indexerpkg.Resolver) server.Handler {
	return func(ctx context.Context, args map[string]any) (server.Result, error) {
		realm, err := server.StringArg(args, "realm")
		if err != nil {
			return server.Result{}, err
		}
		if realm == "" {
			return server.Result{}, fmt.Errorf("realm: required argument is missing")
		}

		profile, err := server.StringArg(args, "profile")
		if err != nil {
			return server.Result{}, err
		}

		c := resolve(profile)
		if c == nil {
			return server.Result{}, fmt.Errorf("profile %q has no tx-indexer-url configured", profile)
		}

		events, err := c.History(ctx, realm)
		if err != nil {
			return server.Result{}, fmt.Errorf("gno_history: %w", err)
		}

		text, _ := budget.Wrapped(formatEvents(events), "", "history", realm)
		return server.Result{Text: text}, nil
	}
}

// formatEvents renders TxEvents as a markdown-friendly bulleted listing.
// Used by both gno_history and gno_activity.
func formatEvents(events []indexerpkg.TxEvent) string {
	if len(events) == 0 {
		return "No transactions found for this realm."
	}
	var b strings.Builder
	for _, e := range events {
		// The indexer schema exposes no block time, so e.Time is usually zero;
		// only print a timestamp when one is actually populated.
		if e.Time.IsZero() {
			fmt.Fprintf(&b, "- height %d (%s)  kind=%s", e.Height, e.Hash, e.Kind)
		} else {
			fmt.Fprintf(&b, "- %s @ height %d (%s)  kind=%s",
				e.Time.UTC().Format("2006-01-02 15:04:05"), e.Height, e.Hash, e.Kind)
		}
		if e.Caller != "" {
			b.WriteString("  caller=")
			b.WriteString(e.Caller)
		}
		if e.Func != "" {
			b.WriteString("  func=")
			b.WriteString(e.Func)
		}
		if e.Failed {
			fmt.Fprintf(&b, "  status=failed error=%q", capError(e.Error))
		}
		b.WriteString("\n")
	}
	return b.String()
}

// maxErrorBytes caps one failed tx's chain error in a listing: the VM allows
// a panic message up to 1 KiB, and a few at full length would push the whole
// listing past the output budget.
const maxErrorBytes = 160

// capError cuts s to maxErrorBytes on a rune boundary, marking the cut.
func capError(s string) string {
	if len(s) <= maxErrorBytes {
		return s
	}

	n := maxErrorBytes
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n] + "…"
}

func historyInputSchema(s *server.Server) map[string]any {
	props := map[string]any{
		"realm": map[string]any{
			"type":        "string",
			"description": "Realm path to fetch history for (e.g. 'gno.land/r/demo/boards').",
			"pattern":     `^gno\.land/r/[a-z0-9_\-/\.]+$`,
		},
	}
	required := []string{"realm"}
	addProfileArg(s, props, &required)
	schema := map[string]any{
		"type":                 "object",
		"properties":           props,
		"additionalProperties": false,
	}
	if len(required) > 0 {
		schema["required"] = required
	}
	return schema
}
