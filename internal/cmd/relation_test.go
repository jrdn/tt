package cmd

import (
	"testing"

	"github.com/jrdn/tt/internal/task"
)

// A relation is stored source -> target, and tt show renders it from the point
// of view of the task being shown. The incoming case used to print the source
// first with the inverse label ("other <- blocked by self"), which states the
// opposite of the stored edge: showing the blocked task claimed it was the
// blocker. Both directions must name the other task on the far side of the
// arrow.
func TestFormatRelation(t *testing.T) {
	for _, tc := range []struct {
		name   string
		selfID string
		rel    task.Relation
		want   string
	}{
		{
			name:   "outgoing blocks",
			selfID: "self",
			rel:    task.Relation{FromID: "self", ToID: "other", Type: "blocks"},
			want:   "  self → blocks other",
		},
		{
			name:   "incoming blocks reads as self blocked by other",
			selfID: "self",
			rel:    task.Relation{FromID: "other", ToID: "self", Type: "blocks"},
			want:   "  self ← blocked by other",
		},
		{
			name:   "outgoing duplicates",
			selfID: "self",
			rel:    task.Relation{FromID: "self", ToID: "other", Type: "duplicates"},
			want:   "  self → duplicates other",
		},
		{
			name:   "incoming duplicates",
			selfID: "self",
			rel:    task.Relation{FromID: "other", ToID: "self", Type: "duplicates"},
			want:   "  self ← duplicated by other",
		},
		{
			// Symmetric types have no inverse wording; the arrow still has to
			// point at self.
			name:   "incoming related",
			selfID: "self",
			rel:    task.Relation{FromID: "other", ToID: "self", Type: "related"},
			want:   "  self ← related other",
		},
	} {
		if got := formatRelation(tc.selfID, tc.rel); got != tc.want {
			t.Errorf("%s: formatRelation(%q, %+v) = %q; want %q", tc.name, tc.selfID, tc.rel, got, tc.want)
		}
	}
}

// The two ends of one stored edge must not contradict each other: the same
// relation read from either task names the other task as the far end, and the
// blocker is the same task in both renderings.
func TestFormatRelationBothEndsAgree(t *testing.T) {
	rel := task.Relation{FromID: "blocker", ToID: "blocked", Type: "blocks"}

	fromBlocker := formatRelation("blocker", rel)
	fromBlocked := formatRelation("blocked", rel)

	if fromBlocker != "  blocker → blocks blocked" {
		t.Errorf("from the blocker: got %q", fromBlocker)
	}
	if fromBlocked != "  blocked ← blocked by blocker" {
		t.Errorf("from the blocked task: got %q", fromBlocked)
	}
}
