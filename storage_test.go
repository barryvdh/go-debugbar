package debugbar_test

import (
	"fmt"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	debugbar "github.com/barryvdh/go-debugbar"
)

func dataset(t *testing.T, n int, uri, method string) (string, debugbar.Object) {
	id := fmt.Sprintf("id%04d", n)
	data := decode(t, fmt.Sprintf(`{
		"__meta": {"id": %q, "utime": %d.5, "datetime": "2026-01-01 00:00:00", "uri": %q, "ip": "127.0.0.1", "method": %q, "rid": "rid%d"},
		"payload": %d
	}`, id, 1000+n, uri, method, n, n))
	return id, data.(debugbar.Object)
}

func fill(t *testing.T, storage debugbar.Storage) {
	for n, c := range []struct{ uri, method string }{
		{"/foo", "GET"},
		{"/foo/bar", "POST"},
		{"/baz", "GET"},
		{"/foo/qux", "GET"},
	} {
		id, data := dataset(t, n+1, c.uri, c.method)
		must(t, storage.Save(id, data))
	}
}

func find(t *testing.T, storage debugbar.Storage, filters map[string]string, max, offset int) []string {
	t.Helper()
	results, err := storage.Find(filters, max, offset)
	must(t, err)
	return ids(t, results)
}

func sameIDs(t *testing.T, got []string, want ...string) {
	t.Helper()
	if len(got) != len(want) || (len(got) > 0 && !reflect.DeepEqual(got, want)) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// checkStorage checks the behaviour every storage backend shares.
func checkStorage(t *testing.T, storage debugbar.Storage) {
	fill(t, storage)

	data, err := storage.Get("id0002")
	must(t, err)
	eq(t, data.Get("payload"), 2)
	if got := data.Keys(); !reflect.DeepEqual(got, []string{"__meta", "payload"}) {
		t.Fatal(got)
	}
	missing, err := storage.Get("missing")
	must(t, err)
	eq(t, missing, debugbar.Object{})

	// Newest first, with paging
	sameIDs(t, find(t, storage, nil, 20, 0), "id0004", "id0003", "id0002", "id0001")
	sameIDs(t, find(t, storage, nil, 2, 0), "id0004", "id0003")
	sameIDs(t, find(t, storage, nil, 2, 1), "id0003", "id0002")
	sameIDs(t, find(t, storage, nil, 20, 3), "id0001")
	sameIDs(t, find(t, storage, nil, 20, 9))

	// Filters
	sameIDs(t, find(t, storage, map[string]string{"uri": "/foo*"}, 20, 0), "id0004", "id0002", "id0001")
	sameIDs(t, find(t, storage, map[string]string{"uri": "/foo*"}, 1, 1), "id0002")
	sameIDs(t, find(t, storage, map[string]string{"uri": "/foo", "method": "GET"}, 20, 0), "id0001")
	sameIDs(t, find(t, storage, map[string]string{"method": "POST"}, 20, 0), "id0002")
	sameIDs(t, find(t, storage, map[string]string{"rid": "rid3"}, 20, 0), "id0003")
	sameIDs(t, find(t, storage, map[string]string{"utime": "1002.5"}, 20, 0), "id0004", "id0003")
	sameIDs(t, find(t, storage, map[string]string{"utime": "1002.5"}, 20, 1), "id0003")
	sameIDs(t, find(t, storage, map[string]string{"ip": "10.*"}, 20, 0))
	sameIDs(t, find(t, storage, map[string]string{"nope": "*"}, 20, 0))

	// Saving again replaces
	id, data := dataset(t, 2, "/foo/bar", "POST")
	data.Set("payload", "changed")
	must(t, storage.Save(id, data))
	data, err = storage.Get("id0002")
	must(t, err)
	eq(t, data.Get("payload"), "changed")
	if got := find(t, storage, nil, 20, 0); len(got) != 4 {
		t.Fatal(got)
	}

	must(t, storage.Clear())
	sameIDs(t, find(t, storage, nil, 20, 0))
}

func TestMemoryStorage(t *testing.T) {
	checkStorage(t, debugbar.NewMemoryStorage(100))

	storage := debugbar.NewMemoryStorage(2)
	fill(t, storage)
	if storage.Len() != 2 {
		t.Fatal(storage.Len())
	}
	sameIDs(t, find(t, storage, nil, 20, 0), "id0004", "id0003")
	// Everything here is far older than an hour
	must(t, storage.Prune(time.Hour))
	if storage.Len() != 0 {
		t.Fatal(storage.Len())
	}

	// Fresh data survives pruning
	bar := debugbar.New()
	bar.SetStorage(storage)
	bar.Collect()
	must(t, storage.Prune(time.Hour))
	if storage.Len() != 1 {
		t.Fatal(storage.Len())
	}
}

func TestFileStorage(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "nested", "profiles")
	storage := debugbar.NewFileStorage(dir)
	storage.SetAutoPrune(0, 0)
	sameIDs(t, find(t, storage, nil, 20, 0))
	checkStorage(t, storage)
	if _, err := os.Stat(filepath.Join(dir, ".gitignore")); err != nil {
		t.Fatal(err)
	}

	// Ids cannot escape the directory
	if got := storage.Filename("../../etc/passwd"); got != filepath.Join(dir, "passwd.json") {
		t.Fatal(got)
	}

	// Broken files are skipped
	must(t, os.WriteFile(storage.Filename("id9999"), []byte("{not json"), 0o666))
	broken, err := storage.Get("id9999")
	must(t, err)
	eq(t, broken, debugbar.Object{})

	// Files are fresh, so pruning by age keeps them
	fill(t, storage)
	must(t, storage.Prune(time.Hour))
	if got := find(t, storage, nil, 20, 0); len(got) != 4 {
		t.Fatal(got)
	}
	old := time.Now().Add(-2 * time.Hour)
	must(t, os.Chtimes(storage.Filename("id0001"), old, old))
	must(t, storage.Prune(time.Hour))
	sameIDs(t, find(t, storage, nil, 20, 0), "id0004", "id0003", "id0002")
}

func TestFileStorageAutoPrune(t *testing.T) {
	storage := debugbar.NewFileStorage(t.TempDir())
	storage.SetAutoPrune(time.Hour, 100)
	fill(t, storage)
	old := time.Now().Add(-2 * time.Hour)
	must(t, os.Chtimes(storage.Filename("id0001"), old, old))
	must(t, os.Chtimes(storage.Filename("id0002"), old, old))

	// Every save prunes with a probability of 100%
	id, data := dataset(t, 5, "/new", "GET")
	must(t, storage.Save(id, data))
	sameIDs(t, find(t, storage, nil, 20, 0), "id0005", "id0004", "id0003")
}

func TestOpenHandler(t *testing.T) {
	bar := debugbar.New()
	_, err := debugbar.NewOpenHandler(bar)
	errorIs(t, err, "DebugBar must have a storage backend to use OpenHandler")

	storage := debugbar.NewMemoryStorage(100)
	fill(t, storage)
	bar.SetStorage(storage)
	handler, err := debugbar.NewOpenHandler(bar)
	must(t, err)

	response, err := handler.Handle(url.Values{"op": {"find"}, "max": {"2"}, "offset": {"1"}, "uri": {"/foo*"}})
	must(t, err)
	if response.ContentType != "application/json" || response.Status != 200 {
		t.Fatal(response)
	}
	eq(t, debugbar.Dig(decode(t, response.Body), 0, "id"), "id0002")
	eq(t, debugbar.Dig(decode(t, response.Body), 1, "id"), "id0001")

	response, err = handler.Handle(url.Values{"op": {"get"}, "id": {"id0003"}})
	must(t, err)
	eq(t, debugbar.Dig(decode(t, response.Body), "payload"), 3)

	_, err = handler.Handle(url.Values{"op": {"get"}})
	errorIs(t, err, "Missing 'id' parameter in 'get' operation")
	_, err = handler.Handle(url.Values{"op": {"nope"}})
	errorIs(t, err, "Invalid operation 'nope'")
	_, err = handler.Handle(url.Values{"id": {"x"}})
	errorIs(t, err, "Missing operation parameter 'op' in request")

	// As a net/http handler
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest("GET", "/open?op=find&method=POST", nil))
	if recorder.Code != 200 || recorder.Header().Get("Content-Type") != "application/json" {
		t.Fatal(recorder.Code, recorder.Header())
	}
	eq(t, debugbar.Dig(decode(t, recorder.Body.String()), 0, "id"), "id0002")
	recorder = httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest("GET", "/open", nil))
	if recorder.Code != 400 || recorder.Body.String() != "Missing operation parameter 'op' in request" {
		t.Fatal(recorder.Code, recorder.Body.String())
	}

	response, err = handler.Handle(url.Values{"op": {"clear"}})
	must(t, err)
	if response.Body != `{"success":true}` {
		t.Fatal(response.Body)
	}
	response, err = handler.Handle(url.Values{"op": {"find"}})
	must(t, err)
	if response.Body != "[]" {
		t.Fatal(response.Body)
	}
}
