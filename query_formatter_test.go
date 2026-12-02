package debugbar

import "testing"

func TestReplacesNamedParams(t *testing.T) {
	var f QueryFormatter
	sql := "select *\n                from geral.exame_part ep\n                where ep.id_exame = :id_exame and \n                      ep.id_exame_situacao = :id_exame_situacao"
	want := "select *\n                from geral.exame_part ep\n                where ep.id_exame = 1 and \n                      ep.id_exame_situacao = 2"
	params := Object{{Key: ":id_exame", Value: 1}, {Key: ":id_exame_situacao", Value: 2}}
	if got := f.FormatSQLWithNamedBindings(sql, params); got != want {
		t.Fatal(got)
	}
}

func TestNamedBindings(t *testing.T) {
	var f QueryFormatter
	hash := "$2y$10$S3Y/kSsx8Z5BPtdd9.k3LOkbQ0egtsUHBT9EGQ.spxsmaEWbrxBW2"
	for _, c := range []struct {
		name, sql string
		params    Object
		want      string
	}{
		{
			"quotes strings",
			"select * from users where id = :id and name = :name",
			Object{{Key: ":id", Value: 1}, {Key: ":name", Value: "Alice"}},
			"select * from users where id = 1 and name = 'Alice'",
		},
		{
			"back reference syntax is kept",
			"UPDATE user SET password = :password",
			Object{{Key: ":password", Value: hash}},
			"UPDATE user SET password = '" + hash + "'",
		},
		{
			"named placeholder inside binding is not replaced",
			"INSERT INTO questions SET question = :question, detail = :string",
			Object{{Key: ":question", Value: "Asking a question with a :string inside"}, {Key: ":string", Value: "Asking for a friend"}},
			"INSERT INTO questions SET question = 'Asking a question with a :string inside', detail = 'Asking for a friend'",
		},
		{
			"null bindings",
			"UPDATE user SET login_failed_reason = :nullable_reason WHERE id = :id",
			Object{{Key: "id", Value: 1234}, {Key: "nullable_reason", Value: nil}},
			"UPDATE user SET login_failed_reason = NULL WHERE id = 1234",
		},
		{
			"repeated and prefixed names",
			"a = :status and b <> :status and c = :status_code and d = :other",
			Object{{Key: ":status", Value: 1}, {Key: ":status_code", Value: "x"}},
			"a = 1 and b <> 1 and c = 'x' and d = :other",
		},
		{
			"placeholders inside literals are untouched",
			"select ':a', x::text, :a",
			Object{{Key: "a", Value: 5}},
			"select ':a', x::text, 5",
		},
	} {
		if got := f.FormatSQLWithNamedBindings(c.sql, c.params); got != c.want {
			t.Errorf("%s: got %s", c.name, got)
		}
	}
}

func TestPositionalBindings(t *testing.T) {
	var f QueryFormatter
	for _, c := range []struct {
		name, sql string
		params    []any
		want      string
	}{
		{
			"question mark inside binding is not a placeholder",
			"INSERT INTO questions SET question = ?, detail = ?",
			[]any{"Asking a question?", "Asking for a friend"},
			"INSERT INTO questions SET question = 'Asking a question?', detail = 'Asking for a friend'",
		},
		{"bool bindings", "a = ? and b = ?", []any{true, false}, "a = TRUE and b = FALSE"},
		{
			"placeholders inside literals are untouched",
			`select '?' , 'it\'s ?', ? ?? ?`,
			[]any{1, 2},
			`select '?' , 'it\'s ?', 1 ?? 2`,
		},
		{"numbered placeholders", "select $2, $1, $9", []any{"a", 2}, "select 2, 'a', $9"},
		{
			"array and object bindings",
			"in ? and ?",
			[]any{[]any{1, "a", []any{2}}, map[string]any{"k": 1}},
			`in '[1,a,[2]]' and '{\"k\":1}'`,
		},
		{"more placeholders than bindings", "a = ? and b = ? and c = 1.5", []any{2.5}, "a = 2.5 and b = ? and c = 1.5"},
	} {
		if got := f.FormatSQLWithBindings(c.sql, c.params); got != c.want {
			t.Errorf("%s: got %s", c.name, got)
		}
	}
}

func TestFormatSQL(t *testing.T) {
	var f QueryFormatter
	if got := f.FormatSQL("  select *  \n     from t \n where a ?? 'b ??'  "); got != "select *\nfrom t\nwhere a ? 'b ??'" {
		t.Fatal(got)
	}
}

func TestFormatSource(t *testing.T) {
	var f QueryFormatter
	if got := f.FormatSource(nil, false); got != "" {
		t.Error(got)
	}
	source := &Source{Namespace: "app", Name: "internal/db/users.go", Line: 7}
	if got := f.FormatSource(source, false); got != "app::internal/db/users.go:7" {
		t.Error(got)
	}
	if got := f.FormatSource(source, true); got != "users.go:7" {
		t.Error(got)
	}
	if got := f.FormatSource(&Source{File: "/a/b/c.go"}, true); got != "c.go:1" {
		t.Error(got)
	}
	if got := f.FormatSource(&Source{}, true); got != "" {
		t.Error(got)
	}
}
