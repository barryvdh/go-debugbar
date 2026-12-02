package debugbar

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"sort"
	"strconv"
)

// Member is a single key/value pair of an [Object].
type Member struct {
	Key   string
	Value any
}

// Object is a JSON object that keeps its keys in insertion order.
//
// The frontend relies on the order of collectors and tabs, which a Go map
// cannot keep. Collected data consists of nil, bool, int64, uint64, float64,
// string, []any and Object values; see [ToValue].
type Object []Member

// Lookup returns the value stored under key and whether it exists.
func (o Object) Lookup(key string) (any, bool) {
	for _, m := range o {
		if m.Key == key {
			return m.Value, true
		}
	}
	return nil, false
}

// Get returns the value stored under key, or nil when it is missing.
func (o Object) Get(key string) any {
	v, _ := o.Lookup(key)
	return v
}

// Has reports whether key exists.
func (o Object) Has(key string) bool {
	_, ok := o.Lookup(key)
	return ok
}

// Set stores value under key, replacing an existing value in place.
func (o *Object) Set(key string, value any) {
	for i := range *o {
		if (*o)[i].Key == key {
			(*o)[i].Value = value
			return
		}
	}
	*o = append(*o, Member{Key: key, Value: value})
}

// Delete removes key and reports whether it existed.
func (o *Object) Delete(key string) bool {
	for i := range *o {
		if (*o)[i].Key == key {
			*o = append((*o)[:i:i], (*o)[i+1:]...)
			return true
		}
	}
	return false
}

// Keys returns the keys in insertion order.
func (o Object) Keys() []string {
	keys := make([]string, len(o))
	for i, m := range o {
		keys[i] = m.Key
	}
	return keys
}

// MarshalJSON implements [json.Marshaler], keeping the key order.
func (o Object) MarshalJSON() ([]byte, error) {
	return Encode(o)
}

// UnmarshalJSON implements [json.Unmarshaler], keeping the key order.
func (o *Object) UnmarshalJSON(data []byte) error {
	v, err := Decode(data)
	if err != nil {
		return err
	}
	obj, ok := v.(Object)
	if !ok {
		return errors.New("debugbar: JSON value is not an object")
	}
	*o = obj
	return nil
}

// Encode returns the compact JSON encoding of v. Unlike [json.Marshal] it
// keeps the order of [Object] keys at any depth and does not escape HTML
// characters.
func Encode(v any) ([]byte, error) {
	var buf bytes.Buffer
	e := encoder{buf: &buf, enc: json.NewEncoder(&buf)}
	e.enc.SetEscapeHTML(false)
	e.encode(v)
	return buf.Bytes(), e.err
}

// encodeString encodes v as JSON, replacing values that cannot be encoded by null.
func encodeString(v any) string {
	data, _ := Encode(v)
	return string(data)
}

type encoder struct {
	buf *bytes.Buffer
	enc *json.Encoder
	err error
}

func (e *encoder) encode(v any) {
	switch v := v.(type) {
	case nil:
		e.buf.WriteString("null")
	case Object:
		e.buf.WriteByte('{')
		for i, m := range v {
			if i > 0 {
				e.buf.WriteByte(',')
			}
			e.fallback(m.Key)
			e.buf.WriteByte(':')
			e.encode(m.Value)
		}
		e.buf.WriteByte('}')
	case []any:
		e.buf.WriteByte('[')
		for i, item := range v {
			if i > 0 {
				e.buf.WriteByte(',')
			}
			e.encode(item)
		}
		e.buf.WriteByte(']')
	case []Object:
		e.buf.WriteByte('[')
		for i, item := range v {
			if i > 0 {
				e.buf.WriteByte(',')
			}
			e.encode(item)
		}
		e.buf.WriteByte(']')
	case map[string]any:
		e.encode(sortedObject(v))
	case bool:
		e.buf.WriteString(strconv.FormatBool(v))
	case int:
		e.buf.WriteString(strconv.FormatInt(int64(v), 10))
	case int64:
		e.buf.WriteString(strconv.FormatInt(v, 10))
	default:
		e.fallback(v)
	}
}

func (e *encoder) fallback(v any) {
	if err := e.enc.Encode(v); err != nil {
		if e.err == nil {
			e.err = err
		}
		e.buf.WriteString("null")
		return
	}
	e.buf.Truncate(e.buf.Len() - 1) // the encoder appends a newline
}

func sortedObject[V any](m map[string]V) Object {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	obj := make(Object, len(keys))
	for i, k := range keys {
		obj[i] = Member{Key: k, Value: m[k]}
	}
	return obj
}

// Decode parses JSON into nil, bool, int64, uint64, float64, string, []any
// and [Object] values, keeping the order of object keys.
func Decode(data []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	v, err := decodeValue(dec)
	if err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errors.New("debugbar: unexpected data after JSON value")
	}
	return v, nil
}

func decodeValue(dec *json.Decoder) (any, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	switch t := tok.(type) {
	case json.Delim:
		if t == '{' {
			obj := Object{}
			for dec.More() {
				key, err := dec.Token()
				if err != nil {
					return nil, err
				}
				value, err := decodeValue(dec)
				if err != nil {
					return nil, err
				}
				name, _ := key.(string)
				obj = append(obj, Member{Key: name, Value: value})
			}
			_, err := dec.Token()
			return obj, err
		}
		arr := []any{}
		for dec.More() {
			value, err := decodeValue(dec)
			if err != nil {
				return nil, err
			}
			arr = append(arr, value)
		}
		_, err := dec.Token()
		return arr, err
	case json.Number:
		return numberValue(t), nil
	default:
		return tok, nil
	}
}

func numberValue(n json.Number) any {
	if i, err := strconv.ParseInt(string(n), 10, 64); err == nil {
		return i
	}
	if u, err := strconv.ParseUint(string(n), 10, 64); err == nil {
		return u
	}
	if f, err := n.Float64(); err == nil {
		return f
	}
	return string(n)
}

// ToValue converts any Go value to the JSON data model used for collected
// data: nil, bool, int64, uint64, float64, string, []any and [Object].
//
// Maps become objects with sorted keys, errors become their message, and
// other types (structs, typed slices, ...) are converted through
// [json.Marshal], so struct tags apply and fields keep their order. Values
// that cannot be marshalled are rendered with [fmt.Sprint].
func ToValue(v any) any {
	switch v := v.(type) {
	case nil:
		return nil
	case bool, string, int64:
		return v
	case int:
		return int64(v)
	case int8:
		return int64(v)
	case int16:
		return int64(v)
	case int32:
		return int64(v)
	case uint:
		return unsignedValue(uint64(v))
	case uint8:
		return int64(v)
	case uint16:
		return int64(v)
	case uint32:
		return int64(v)
	case uint64:
		return unsignedValue(v)
	case float32:
		return floatValue(float64(v))
	case float64:
		return floatValue(v)
	case json.Number:
		return numberValue(v)
	case Object:
		out := make(Object, len(v))
		for i, m := range v {
			out[i] = Member{Key: m.Key, Value: ToValue(m.Value)}
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = ToValue(item)
		}
		return out
	case []Object:
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = ToValue(item)
		}
		return out
	case []string:
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = item
		}
		return out
	case map[string]any:
		return ToValue(sortedObject(v))
	case map[string]string:
		return ToValue(sortedObject(v))
	case error:
		return v.Error()
	}
	data, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprint(v)
	}
	out, err := Decode(data)
	if err != nil {
		return fmt.Sprint(v)
	}
	return out
}

func unsignedValue(v uint64) any {
	if v <= math.MaxInt64 {
		return int64(v)
	}
	return v
}

func floatValue(v float64) any {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return nil
	}
	return v
}

// toObject converts v to an object; anything that is not an object becomes
// an empty one.
func toObject(v any) Object {
	if obj, ok := ToValue(v).(Object); ok {
		return obj
	}
	return Object{}
}

// Dig walks into nested collected data: a string selects an object key and
// an int an array index. It returns nil when the path does not exist.
//
//	count := debugbar.Dig(bar.Collect(), "messages", "count")
func Dig(v any, path ...any) any {
	for _, step := range path {
		switch key := step.(type) {
		case string:
			switch node := v.(type) {
			case Object:
				v = node.Get(key)
			case map[string]any:
				v = node[key]
			default:
				return nil
			}
		case int:
			switch node := v.(type) {
			case []any:
				if key < 0 || key >= len(node) {
					return nil
				}
				v = node[key]
			case []Object:
				if key < 0 || key >= len(node) {
					return nil
				}
				v = node[key]
			default:
				return nil
			}
		default:
			return nil
		}
	}
	return v
}

func toFloat(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case int64:
		return float64(n), true
	case int:
		return float64(n), true
	case uint64:
		return float64(n), true
	}
	return 0, false
}

func toInt(v any) (int64, bool) {
	switch n := v.(type) {
	case int64:
		return n, true
	case int:
		return int64(n), true
	case uint64:
		return int64(n), true
	case float64:
		return int64(n), true
	}
	return 0, false
}

// scalarString renders a scalar the way it appears in JSON, without quotes
// around strings.
func scalarString(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return encodeString(v)
}
