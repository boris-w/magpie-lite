package edit

import (
	"testing"
)

func TestTOMLWritesAcceptQuotedNames(t *testing.T) {
	const name = `mcp_servers."my server"`
	p := tmpFile(t, "config.toml", "# keep\n")
	if err := SetTOMLTable(p, name, KV{Path: `"display name"`, Value: "old"}); err != nil {
		t.Fatal(err)
	}
	if err := SetTOMLKey(p, name, "display name", "new"); err != nil {
		t.Fatal(err)
	}
	assertTOMLContent(t, p, "# keep\n\n["+name+"]\n\"display name\" = \"new\"\n")
}
