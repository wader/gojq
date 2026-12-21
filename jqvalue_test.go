package gojq_test

import (
	"errors"
	"io"
	"reflect"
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

type customObject struct {
	gojq.JQValue
	value map[string]any
}

func (o *customObject) JQValueType() string        { return gojq.JQTypeObject }
func (o *customObject) JQValueToGoJQ() any         { return o.value }
func (o *customObject) JQValueKey(name string) any { return o.value[name] }

type customArray struct {
	gojq.JQValue
	value []any
}

func (a *customArray) JQValueType() string    { return gojq.JQTypeArray }
func (a *customArray) JQValueToGoJQ() any     { return a.value }
func (a *customArray) JQValueSliceLen() any   { return len(a.value) }
func (a *customArray) JQValueIndex(i int) any { return a.value[i] }

func TestQueryRun_Path(t *testing.T) {
	tests := []struct {
		name  string
		query string
		input any
		want  any
	}{
		{
			name:  "jqvalue object key",
			query: "path(.a)",
			input: &customObject{value: map[string]any{"a": 1}},
			want:  []any{"a"},
		},
		{
			name:  "jqvalue array index",
			query: "path(.[1])",
			input: &customArray{value: []any{10, 20}},
			want:  []any{1},
		},
		{
			name:  "jqvalue array index value",
			query: ". as [$array, $indexes] | $array | path(.[$indexes])",
			input: &customArray{value: []any{
				&customArray{value: []any{10, 20}},
				&customArray{value: []any{0, 1}},
			}},
			want: []any{&customArray{value: []any{0, 1}}},
		},
		{
			name:  "root path same instance",
			query: ". as $o | path($o)",
			input: &customObject{value: map[string]any{"a": 1}},
			want:  []any{},
		},
		{
			name:  "invalid after value change",
			query: ". as $o | path(.a | $o)",
			input: &customObject{value: map[string]any{"a": 1}},
			want:  errors.New(`invalid path against: object ({"a":1})`),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			query, err := gojq.Parse(tc.query)
			if err != nil {
				t.Fatal(err)
			}
			got, ok := query.Run(tc.input).Next()
			if !ok {
				t.Fatal("expected value")
			}
			if wantErr, ok := tc.want.(error); ok {
				err, ok := got.(error)
				if !ok || err.Error() != wantErr.Error() {
					t.Fatalf("expected error %v, got %#v", wantErr, got)
				}
				return
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("expected %#v, got %#v", tc.want, got)
			}
		})
	}
}
