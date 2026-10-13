package imapsmtp

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// Threading is built from three headers that other people write, and the ways
// they get it wrong are the tests below: clipped values, empty brackets,
// unbracketed identifiers, duplicate entries, chains long enough to blow a header
// budget. A message identifier is also the thread key in the database, so
// whatever lands here has to be stable, bounded, and never a list.

func TestNormalizeMessageID(t *testing.T) {
	cases := []struct {
		name, in, want string
	}{
		{"bracketed", "<abc@ex.test>", "abc@ex.test"},
		{"surrounding space", "  <abc@ex.test>  ", "abc@ex.test"},
		{"bare", "abc@ex.test", "abc@ex.test"},
		{"empty brackets", "<>", ""},
		{"empty", "", ""},
		{"space inside", "<a b>", ""},
		{"newline inside", "<a\nb>", ""},
		{"nested bracket", "<a<b>", ""},
		{"double close", "a>>", ""},
		{"too long", strings.Repeat("x", maxMessageIDLength+1), ""},
		{"at the limit", strings.Repeat("x", maxMessageIDLength), strings.Repeat("x", maxMessageIDLength)},
	}
	for _, c := range cases {
		if got := normalizeMessageID(c.in); got != c.want {
			t.Errorf("%s: normalizeMessageID(%q) = %q, want %q", c.name, truncateForTest(c.in), got, truncateForTest(c.want))
		}
	}
}

func TestFirstMessageID(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"<a> <b>", "a"},
		{"<> <b>", "b"},    // an empty first token must not lose the chain
		{"   ", ""},        //
		{"<a b> <c>", "c"}, // a damaged head is skipped, not fatal
		{"abc", "abc"},     // unbracketed single value
		{"<a><b>", "a"},    // unspaced, as some gateways emit
		{"<a> <b", "a"},    // clipped mid-list
		{"<a b c>", ""},    // a list is not one identifier
		{"<" + strings.Repeat("x", maxMessageIDLength+1) + ">", ""},
	}
	for _, c := range cases {
		if got := firstMessageID(c.in); got != c.want {
			t.Errorf("firstMessageID(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestMessageIDList(t *testing.T) {
	cases := []struct {
		name, in string
		want     []string
	}{
		{"normal", "<a> <b> <c>", []string{"a", "b", "c"}},
		{"unspaced", "<a><b>", []string{"a", "b"}},
		{"duplicates removed", "<a> <b> <a>", []string{"a", "b"}},
		{"empty brackets skipped", "<a> <> <b>", []string{"a", "b"}},
		{"bare list", "a b c", []string{"a", "b", "c"}},
		{"comma list", "a, b,c", []string{"a", "b", "c"}},
		{"clipped tail kept", "<a> <b", []string{"a", "b"}},
		{"nothing usable", "<> <>", nil},
		{"empty input", "", nil},
	}
	for _, c := range cases {
		got := messageIDList(c.in)
		if len(got) != len(c.want) {
			t.Errorf("%s: messageIDList(%q) = %v, want %v", c.name, c.in, got, c.want)
			continue
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("%s: messageIDList(%q)[%d] = %q, want %q", c.name, c.in, i, got[i], c.want[i])
			}
		}
	}
}

func TestBuildReferences(t *testing.T) {
	t.Run("parent chain plus parent", func(t *testing.T) {
		got := buildReferences([]string{"a", "b"}, "<c>")
		want := []string{"a", "b", "c"}
		if strings.Join(got, ",") != strings.Join(want, ",") {
			t.Errorf("buildReferences = %v, want %v", got, want)
		}
	})
	t.Run("no self reference", func(t *testing.T) {
		// The classic client bug is a message whose References contains its own
		// identifier; here the parent is added once and duplicates are dropped.
		got := buildReferences([]string{"a", "b", "b"}, "b")
		if strings.Join(got, ",") != "a,b" {
			t.Errorf("buildReferences = %v, want a,b", got)
		}
	})
	t.Run("nothing to answer", func(t *testing.T) {
		if got := buildReferences(nil, ""); got != nil {
			t.Errorf("buildReferences(nil, \"\") = %v, want nil", got)
		}
	})
	t.Run("parent only", func(t *testing.T) {
		got := buildReferences(nil, "p@ex.test")
		if len(got) != 1 || got[0] != "p@ex.test" {
			t.Errorf("buildReferences = %v, want [p@ex.test]", got)
		}
	})
	t.Run("entry cap keeps the newest", func(t *testing.T) {
		var refs []string
		for i := 0; i < maxReferencesEntries+50; i++ {
			refs = append(refs, fmt.Sprintf("id%03d@ex.test", i))
		}
		got := buildReferences(refs, "tail@ex.test")
		if len(got) != maxReferencesEntries {
			t.Fatalf("len = %d, want %d", len(got), maxReferencesEntries)
		}
		if got[len(got)-1] != "tail@ex.test" {
			t.Errorf("newest identifier was dropped: last = %q", got[len(got)-1])
		}
		if got[0] != "id051@ex.test" {
			t.Errorf("oldest survivor = %q, want id051@ex.test", got[0])
		}
	})
	t.Run("byte cap keeps the newest", func(t *testing.T) {
		var refs []string
		for i := 0; i < maxReferencesEntries; i++ {
			refs = append(refs, fmt.Sprintf("%060d@ex.test", i))
		}
		got := buildReferences(refs, "")
		if len(got) >= maxReferencesEntries {
			t.Fatalf("byte cap did not bite: %d entries", len(got))
		}
		serialized := referencesHeaderValue(got)
		if len(serialized) > maxReferencesLength {
			t.Errorf("serialized References is %d bytes, cap is %d", len(serialized), maxReferencesLength)
		}
		last := got[len(got)-1]
		if !strings.HasSuffix(last, fmt.Sprintf("%060d", maxReferencesEntries-1)+"@ex.test") {
			t.Errorf("newest identifier was dropped: %q", last)
		}
	})
}

func TestTrimReferencesNeverEmptiesAUsableChain(t *testing.T) {
	// One identifier larger than the whole budget still survives: dropping it
	// would disconnect the reply from its parent entirely.
	huge := strings.Repeat("x", maxReferencesLength)
	got := trimReferences([]string{"small@ex.test", huge})
	if len(got) != 1 || got[0] != huge {
		t.Errorf("trimReferences = %v, want the newest identifier kept", truncateAll(got))
	}
	if trimReferences(nil) != nil {
		t.Error("trimReferences(nil) must stay nil")
	}
}

func TestHeaderValues(t *testing.T) {
	if got := referencesHeaderValue([]string{"a", "b"}); got != "<a> <b>" {
		t.Errorf("referencesHeaderValue = %q, want %q", got, "<a> <b>")
	}
	if got := referencesHeaderValue(nil); got != "" {
		t.Errorf("referencesHeaderValue(nil) = %q, want empty", got)
	}
	if got := inReplyToHeaderValue("<a@ex.test>"); got != "<a@ex.test>" {
		t.Errorf("inReplyToHeaderValue = %q, want <a@ex.test>", got)
	}
	// An unusable identifier must produce an empty value, so the caller omits the
	// header instead of sending "In-Reply-To: <>" and creating a broken thread.
	for _, in := range []string{"", "<>", "a b", "<a<b>"} {
		if got := inReplyToHeaderValue(in); got != "" {
			t.Errorf("inReplyToHeaderValue(%q) = %q, want empty", in, got)
		}
	}
}

func TestGenerateMessageID(t *testing.T) {
	now := time.Date(2026, 10, 12, 9, 30, 0, 0, time.UTC)
	if got := generateMessageID("019ab", "mail.example.test", now); got != "019ab@mail.example.test" {
		t.Errorf("generateMessageID = %q", got)
	}
	// No domain is not a silent failure: "localhost" is legal, visibly local, and
	// still unique because the local part is a UUID.
	if got := generateMessageID("019ab", "", now); !strings.HasSuffix(got, "@localhost") {
		t.Errorf("generateMessageID with no domain = %q, want a @localhost suffix", got)
	}
	// An empty local part falls back to a timestamp rather than emitting "@domain".
	withFallback := generateMessageID("", "ex.test", now)
	if !strings.HasPrefix(withFallback, "20261012T093000") || !strings.HasSuffix(withFallback, "@ex.test") {
		t.Errorf("generateMessageID fallback = %q, want a timestamp local part", withFallback)
	}
	if got := generateMessageID("  ", "ex.test", time.Time{}); !strings.Contains(got, "@ex.test") {
		t.Errorf("generateMessageID with zero clock = %q, want it to use the real clock", got)
	}
}

func TestSanitizeLocal(t *testing.T) {
	if got := sanitizeLocal("a b/c@d"); got != "a_b_c_d" {
		t.Errorf("sanitizeLocal = %q, want a_b_c_d", got)
	}
	// The domain separator has to survive; everything else in the allowed
	// dot-atom set is kept as-is.
	if got := sanitizeLocal("019AB-cd_ef=+1.2"); got != "019AB-cd_ef=+1.2" {
		t.Errorf("sanitizeLocal = %q, want it unchanged", got)
	}
	if got := sanitizeLocal("..abc.."); got != "abc" {
		t.Errorf("sanitizeLocal = %q, want abc", got)
	}
	if got := sanitizeLocal(strings.Repeat("a", 300)); len(got) != 180 {
		t.Errorf("sanitizeLocal clipped to %d chars, want 180", len(got))
	}
}

// truncateForTest keeps a table readable when a case is a 512-byte string.
func truncateForTest(s string) string {
	if len(s) > 24 {
		return s[:24] + "…"
	}
	return s
}

func truncateAll(in []string) []string {
	out := make([]string, len(in))
	for i, s := range in {
		out[i] = truncateForTest(s)
	}
	return out
}
