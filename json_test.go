package debugbar

import (
	"encoding/json"
	"errors"
	"math"
	"reflect"
	"testing"
)

func TestObjectKeepsOrder(t *testing.T) {
	var o Object
	o.Set("b", 1)
	o.Set("a", 2)
	o.Set("b", 3)
	if got := encodeString(o); got != `{"b":3,"a":2}` {
		t.Fatal(got)
	}
	if !reflect.DeepEqual(o.Keys(), []string{"b", "a"}) {
		t.Fatal(o.Keys())
	}
	if !o.Has("a") || o.Has("c") || o.Get("c") != nil {
		t.Fatal("lookup")
	}
	if !o.Delete("b") || o.Delete("b") || len(o) != 1 {
		t.Fatal("delete")
	}
	if got := encodeString(Object(nil)); got != "{}" {
		t.Fatal(got)
	}
}

func TestEncodeDoesNotEscapeHTML(t *testing.T) {
	got := encodeString(Object{{Key: "<k>", Value: []any{"</script>&", nil, true, 1.5, int64(2)}}})
	if got != `{"<k>":["</script>&",null,true,1.5,2]}` {
		t.Fatal(got)
	}
	if got := encodeString(map[string]any{"b": 1, "a": []Object{{{Key: "x", Value: "y"}}}}); got != `{"a":[{"x":"y"}],"b":1}` {
		t.Fatal(got)
	}
	if _, err := Encode(make(chan int)); err == nil {
		t.Fatal("expected an error")
	}
}

func TestStandardMarshalKeepsOrder(t *testing.T) {
	data, err := json.Marshal(struct{ O Object }{Object{{Key: "z", Value: 1}, {Key: "a", Value: Object{}}}})
	if err != nil || string(data) != `{"O":{"z":1,"a":{}}}` {
		t.Fatal(string(data), err)
	}
	var o Object
	if err := json.Unmarshal([]byte(`{"z":1,"a":[{"y":null,"b":2.5}]}`), &o); err != nil {
		t.Fatal(err)
	}
	if got := encodeString(o); got != `{"z":1,"a":[{"y":null,"b":2.5}]}` {
		t.Fatal(got)
	}
	if err := json.Unmarshal([]byte(`[1]`), &o); err == nil {
		t.Fatal("expected an error")
	}
}

func TestDecode(t *testing.T) {
	v, err := Decode([]byte(` {"b": [1, 2.5, "x", true, null, 18446744073709551615], "a": {}} `))
	if err != nil {
		t.Fatal(err)
	}
	want := Object{
		{Key: "b", Value: []any{int64(1), 2.5, "x", true, nil, uint64(math.MaxUint64)}},
		{Key: "a", Value: Object{}},
	}
	if !reflect.DeepEqual(v, want) {
		t.Fatalf("%#v", v)
	}
	for _, invalid := range []string{"", "{", `{"a":1} x`, "[1,]"} {
		if _, err := Decode([]byte(invalid)); err == nil {
			t.Fatalf("expected an error for %q", invalid)
		}
	}
}

func TestToValue(t *testing.T) {
	type inner struct {
		Z int    `json:"z"`
		A string `json:"a,omitempty"`
	}
	got := toObject(map[string]any{
		"struct": inner{Z: 1},
		"list":   []int{1, 2},
		"nil":    []any(nil),
		"err":    errors.New("boom"),
		"nan":    math.NaN(),
		"uint":   uint8(7),
		"map":    map[string]string{"b": "2", "a": "1"},
		"chan":   make(chan int),
	})
	chanText := str(t, Dig(got, "chan"))
	if len(chanText) == 0 {
		t.Fatal("unmarshallable values are rendered as text")
	}
	got.Delete("chan")
	want := `{"err":"boom","list":[1,2],"map":{"a":"1","b":"2"},"nan":null,"nil":[],"struct":{"z":1},"uint":7}`
	if encodeString(got) != want {
		t.Fatalf("got  %s\nwant %s", encodeString(got), want)
	}
}

func TestDig(t *testing.T) {
	data := mustDecode(t, `{"a": [{"b": 1}, 2]}`)
	eq(t, Dig(data, "a", 0, "b"), 1)
	eq(t, Dig(data, "a", 1), 2)
	for _, path := range [][]any{{"x"}, {"a", 5}, {"a", "b"}, {"a", 0, 0}, {1.5}} {
		if got := Dig(data, path...); got != nil {
			t.Fatalf("%v: %v", path, got)
		}
	}
}
