package markers

import (
	"strings"
	"testing"
)

func TestParseIgnoresCodeFencesAndAttrs(t *testing.T) {
	md := "# Title\n\n```md\n<!-- readme-bot:start:fake -->\n<!-- readme-bot:end:fake -->\n```\n\n<!-- readme-bot:start:structure depth=2 -->\nold\n<!-- readme-bot:end:structure -->\n"
	blocks, err := Parse(md)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	if len(blocks) != 1 {
		t.Fatalf("expected 1 block, got %d: %+v", len(blocks), blocks)
	}
	if blocks[0].Name != "structure" || blocks[0].Attrs["depth"] != "2" {
		t.Fatalf("unexpected block: %+v", blocks[0])
	}
}

func TestReplaceIdempotentAndPreservesCRLF(t *testing.T) {
	md := "# Title\r\n\r\n<!-- readme-bot:start:stack -->\r\nold\r\n<!-- readme-bot:end:stack -->\r\n"
	updated, changed, err := Replace(md, func(b Block) (string, bool, error) {
		return "- Go `1.26`", true, nil
	})
	if err != nil {
		t.Fatalf("Replace failed: %v", err)
	}
	if len(changed) != 1 || changed[0] != "stack" {
		t.Fatalf("changed = %v", changed)
	}
	if !strings.Contains(updated, "\r\n") {
		t.Fatalf("expected CRLF to be preserved")
	}

	// Second run must be a no-op.
	updated2, changed2, err := Replace(updated, func(b Block) (string, bool, error) {
		return "- Go `1.26`", true, nil
	})
	if err != nil {
		t.Fatalf("second Replace failed: %v", err)
	}
	if len(changed2) != 0 || updated2 != updated {
		t.Fatalf("expected idempotent replace, changed=%v", changed2)
	}
}

func TestParseErrors(t *testing.T) {
	if _, err := Parse("<!-- readme-bot:start:a -->\n"); err == nil {
		t.Fatal("expected unclosed marker error")
	}
	if _, err := Parse("<!-- readme-bot:start:a -->\n<!-- readme-bot:end:b -->\n"); err == nil {
		t.Fatal("expected mismatched marker error")
	}
}
