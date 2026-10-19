package agents

import (
	"reflect"
	"testing"
)

func TestRenderJoinsSegmentsWithOneSpaceAndKeepsLineBreaks(t *testing.T) {
	got := Render([]Segment{
		{Kind: SegmentCourtesy, Text: "Hi Ada,  "},
		{Kind: SegmentFact, Text: "We open at nine."},
		{Kind: SegmentCourtesy, Text: "\n\nThanks!"},
	})
	if want := "Hi Ada, We open at nine.\n\nThanks!"; got != want {
		t.Fatalf("Render = %q, want %q", got, want)
	}
}

func TestCitedEntryIDsAreDistinctAndInOrder(t *testing.T) {
	got := CitedEntryIDs([]Segment{
		{Kind: SegmentFact, EntryID: "b"}, {Kind: SegmentCourtesy, EntryID: "ignored"},
		{Kind: SegmentFact, EntryID: "a"}, {Kind: SegmentFact, EntryID: "b"},
	})
	if want := []string{"b", "a"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("CitedEntryIDs = %v, want %v", got, want)
	}
}
