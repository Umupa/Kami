package design

import "testing"

func TestNativeTypefaces(t *testing.T) {
	md := Markdown(For("flexoki-light", false), FontBody)
	if md.Font != "system-ui" || md.CodeFont != "monospace" {
		t.Fatal("body and code must use their system families")
	}
}
