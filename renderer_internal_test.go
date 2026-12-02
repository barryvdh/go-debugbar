package debugbar

import "testing"

func TestJSONIsSafeForScriptTags(t *testing.T) {
	// The escapes are spelled with \x5c for the backslash
	want := "\"\x5cu003C/script\x5cu003E\x5cu003C!--\x5cu0026\x5cu0027\x5cu2028\x5cu2029\""
	if got := jsJSON("</script><!--&'" + string(rune(0x2028)) + string(rune(0x2029))); got != want {
		t.Fatal(got)
	}
}

func TestNonceIsAddedToTagsWithoutOne(t *testing.T) {
	html := `<script>a</script><STYLE media=x>b</style><script nonce="z">c</script><p>`
	want := `<script nonce="n">a</script><STYLE nonce="n" media=x>b</style><script nonce="z">c</script><p>`
	if got := addNonce(html, ` nonce="n"`); got != want {
		t.Fatal(got)
	}
}

func TestAbsoluteURIs(t *testing.T) {
	for uri, want := range map[string]bool{
		"/foo":           true,
		"https://x/y.js": true,
		`C:\x\y.js`:      true,
		"C:/x/y.js":      true,
		"foo/bar.js":     false,
		"":               false,
	} {
		if got := isAbsolute(uri); got != want {
			t.Errorf("isAbsolute(%q) = %v", uri, got)
		}
	}
	if got := relative("a.js", "/base/", true); got != "/base/a.js" {
		t.Error(got)
	}
	if got := relative("/a.js", "/base/", true); got != "/a.js" {
		t.Error(got)
	}
	if got := relative("a.js", "", false); got != "a.js" {
		t.Error(got)
	}
}

func TestAllDistIncludedFilesAreBundled(t *testing.T) {
	files := append(append([]string{"dist/debugbar.min.css", "dist/debugbar.min.js"}, cssFiles...), jsFiles...)
	for file := range distIncluded {
		files = append(files, file)
	}
	for _, v := range jsVendors {
		files = append(files, v.file)
	}
	for _, file := range files {
		if content, ok := BundledAsset(file); !ok || content == "" {
			t.Errorf("%s is not bundled", file)
		}
	}
	if _, ok := BundledAsset("../go.mod"); ok {
		t.Error("paths cannot escape the resources")
	}
	if _, err := Resources().Open("debugbar.js"); err != nil {
		t.Error(err)
	}
}
