package debugbar

import "testing"

func TestNoLinkWithoutTemplate(t *testing.T) {
	var links EditorLinks
	if _, ok := links.Link("/nope/main.go", 1); ok || links.Enabled() {
		t.Fatal("expected no link")
	}
	if links.linkValue("/nope/main.go", 1) != nil {
		t.Fatal("expected nil")
	}
}

func TestBuildsLinks(t *testing.T) {
	var links EditorLinks
	if !links.SetEditor("vscode") || links.SetEditor("notepad") {
		t.Fatal("known editors only")
	}
	link, _ := links.Link("/nope/src/main.go", 12)
	eqJSON(t, link, `{"url": "vscode://file/%2Fnope%2Fsrc%2Fmain.go:12", "ajax": false, "filename": "main.go", "line": "12"}`)

	link, _ = links.Link("/nope/src/main.go", 0)
	eq(t, link.Get("url"), "vscode://file/%2Fnope%2Fsrc%2Fmain.go:1")
	eq(t, link.Get("line"), "?")
}

func TestLinkReplacements(t *testing.T) {
	var links EditorLinks
	links.SetTemplate("x://%f:%l", true)
	links.AddReplacement("/nope/remote/", "/tmp/")
	links.AddReplacement("/nope/remote/", "/home/local/")
	if len(links.Replacements()) != 1 {
		t.Fatal(links.Replacements())
	}
	link, _ := links.Link("/nope/remote/app/a.go", 3)
	eq(t, link.Get("url"), "x://%2Fhome%2Flocal%2Fapp%2Fa.go:3")
	eq(t, link.Get("path"), "app/a.go")
	eq(t, link.Get("ajax"), true)
	if got := links.NormalizeFilePath("/nope/remote/app/a.go"); got != "app/a.go" {
		t.Error(got)
	}
	if got := links.NormalizeFilePath("/nope/other/a.go"); got != "nope/other/a.go" {
		t.Error(got)
	}
	if got := links.NormalizeFilePath(""); got != "" {
		t.Error(got)
	}
}
