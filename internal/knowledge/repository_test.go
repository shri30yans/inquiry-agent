package knowledge

import "testing"

func TestKnowledgeTermsBoundsAndSanitizesQuery(t *testing.T) {
	if got := knowledgeTerms("SKU-123 / replacement part"); got != "sku & 123 & replacement & part" {
		t.Fatalf("knowledgeTerms() = %q", got)
	}
	if got := knowledgeTerms("a b c d e f g h i j k l m"); got != "a & b & c & d & e & f & g & h & i & j & k & l" {
		t.Fatalf("knowledgeTerms() should cap terms, got %q", got)
	}
	if got := knowledgeTerms("!? "); got != "" {
		t.Fatalf("knowledgeTerms() = %q, want empty", got)
	}
}
