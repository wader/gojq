package gojq_test

import (
	"io"
	"strconv"
	"testing"

	"github.com/wader/gojq"
)

type customString struct {
	gojq.JQValue
	value any
}

func (s customString) JQValueType() string { return gojq.JQTypeString }
func (s customString) JQValueToGoJQ() any  { return s.value }

type customStringError struct{ customString }

func (*customStringError) Error() string { return "custom string conversion failed" }

func TestQueryRun_AddCustomStrings(t *testing.T) {
	for _, tc := range []struct {
		name  string
		query string
		input any
		want  string
	}{
		{"array", "add", []any{customString{value: "\xff"}, "é", nil, customString{value: "\x00"}}, "\xffé\x00"},
		{"object", "add", map[string]any{"b": customString{value: "\xff"}, "a": "text"}, "text\xff"},
		{"filter", "add(.[])", []any{"text", customString{value: "\xff"}, "é"}, "text\xffé"},
		{"single", "add", []any{customString{value: ""}}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			query, err := gojq.Parse(tc.query)
			if err != nil {
				t.Fatal(err)
			}
			if got, ok := query.Run(tc.input).Next(); !ok || got != tc.want {
				t.Errorf("expected %q, got %#v", tc.want, got)
			}
		})
	}
}

func TestQueryRun_AddCustomStringError(t *testing.T) {
	for _, src := range []string{"add", "add(.[])"} {
		t.Run(src, func(t *testing.T) {
			query, err := gojq.Parse(src)
			if err != nil {
				t.Fatal(err)
			}
			want := &customStringError{customString{value: "diagnostic metadata"}}
			input := []any{customString{value: want}}
			if got, ok := query.Run(input).Next(); !ok || got != want {
				t.Errorf("expected conversion error, got %#v", got)
			}
		})
	}
}

func TestQueryRun_AddOperatorConversionError(t *testing.T) {
	for _, src := range []string{
		"try (.[0] + .[1]) catch .",
		"try (.[1] + .[0]) catch .",
		"try (reduce .[] as $v (null; . + $v)) catch .",
	} {
		t.Run(src, func(t *testing.T) {
			query, err := gojq.Parse(src)
			if err != nil {
				t.Fatal(err)
			}
			input := []any{"prefix", customString{value: io.ErrUnexpectedEOF}}
			if got, ok := query.Run(input).Next(); !ok || got != io.ErrUnexpectedEOF.Error() {
				t.Errorf("expected read error, got %#v", got)
			}
		})
	}
}

func BenchmarkQueryRun_AddCustomStrings(b *testing.B) {
	query, err := gojq.Parse("add")
	if err != nil {
		b.Fatal(err)
	}
	code, err := gojq.Compile(query)
	if err != nil {
		b.Fatal(err)
	}
	for _, size := range []int{1000, 10000} {
		b.Run(strconv.Itoa(size), func(b *testing.B) {
			input := make([]any, size)
			for i := range input {
				input[i] = customString{value: "\xff"}
			}
			b.SetBytes(int64(size))
			b.ReportAllocs()
			for b.Loop() {
				code.Run(input).Next()
			}
		})
	}
}
