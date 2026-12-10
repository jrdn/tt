package cmd

import (
	"fmt"
	"testing"

	"github.com/jrdn/tt/internal/task"
)

// Negative control for the relation-direction fix. This replicates the exact
// expression main used in show.go/next.go for an INCOMING edge and asserts it
// renders the blocker and the blocked task the wrong way round. If this ever
// stops failing, the fix's premise was wrong.
func TestOldInlineExpressionWasInverted(t *testing.T) {
	// The stored edge: d33qeyb blocks 2h5j5ze (real row from the live server).
	r := task.Relation{FromID: "d33qeyb", ToID: "2h5j5ze", Type: "blocks"}
	self := "2h5j5ze" // showing the BLOCKED task

	// main's expression, verbatim.
	old := fmt.Sprintf("  %s ← %s %s", r.FromID, inverseRelation(r.Type), self)
	want := "  2h5j5ze ← blocked by d33qeyb"
	if old == want {
		t.Fatalf("main's expression now renders correctly (%q); the defect premise is stale", old)
	}
	t.Logf("main rendered %q; correct is %q", old, want)

	// And the fixed helper agrees with the correct rendering.
	if got := formatRelation(self, r); got != want {
		t.Errorf("formatRelation = %q; want %q", got, want)
	}
}
