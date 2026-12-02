package debugbar

import "testing"

func TestMaskValue(t *testing.T) {
	for in, want := range map[any]string{
		"abc":         "***",
		"abcdefg":     "ab***",
		"abcdefghijk": "ab***jk",
		123:           "***",
	} {
		if got := MaskValue(in); got != want {
			t.Errorf("%v: got %s, want %s", in, got, want)
		}
	}
}

func TestHidesSensitiveAndConfiguredKeys(t *testing.T) {
	var masked MaskedKeys
	masked.Add("API_KEY", "db.*", "user.email")
	data := mustDecode(t, `{
		"name": "x",
		"user_password": "hunter2hunter2",
		"api_key": "abcdef",
		"db": {"host": "localhost", "nested": {"a": 1}},
		"user": {"email": "a@b.c", "name": "n"},
		"list": [{"token": "t"}],
		"PHPDEBUGBAR_STACK_DATA": {"id": null}
	}`)
	eqJSON(t, masked.Hide(data), `{
		"name": "x",
		"user_password": "hu***r2",
		"api_key": "ab***",
		"db": {"host": "lo***", "nested": "***"},
		"user": {"email": "*****", "name": "n"},
		"list": [{"token": "*"}],
		"PHPDEBUGBAR_STACK_DATA": "***"
	}`)
	// The input is left alone
	eq(t, Dig(data, "api_key"), "abcdef")
}
