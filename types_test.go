package hujson

import (
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestAll(t *testing.T) {
	v, err := Parse([]byte(`["fizz", {"key": ["value", {"foo": "bar"}]}, [1,2,3], "buzz"]`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	var got []string
	for v2 := range v.All() {
		got = append(got, v2.String())
	}
	want := []string{
		`["fizz", {"key": ["value", {"foo": "bar"}]}, [1,2,3], "buzz"]`,
		`"fizz"`,
		` {"key": ["value", {"foo": "bar"}]}`,
		`"key"`,
		` ["value", {"foo": "bar"}]`,
		`"value"`,
		` {"foo": "bar"}`,
		`"foo"`,
		` "bar"`,
		` [1,2,3]`,
		`1`,
		`2`,
		`3`,
		` "buzz"`,
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("mismatch (-want +got):\n%s", diff)
	}
}

func TestClonePreservesTrailingCommas(t *testing.T) {
	tests := []struct {
		name string
		in   string
		std  string
	}{
		{
			name: "object",
			in:   "{\n\t\"a\": 1,\n}\n",
			std:  "{\n\t\"a\": 1 \n}\n",
		},
		{
			name: "array",
			in:   "[\n\t1,\n]\n",
			std:  "[\n\t1 \n]\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v, err := Parse([]byte(tt.in))
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			c := v.Clone()
			if got := string(c.Pack()); got != tt.in {
				t.Errorf("Clone().Pack() = %q, want %q", got, tt.in)
			}
			if c.IsStandard() != v.IsStandard() {
				t.Errorf("Clone().IsStandard() = %v, want %v", c.IsStandard(), v.IsStandard())
			}
			c.Standardize()
			if got := string(c.Pack()); got != tt.std {
				t.Errorf("Clone().Standardize().Pack() = %q, want %q", got, tt.std)
			}
		})
	}

	t.Run("patch_copy", func(t *testing.T) {
		v, err := Parse([]byte("{\n\t\"a\": {\n\t\t\"x\": 1,\n\t},\n}\n"))
		if err != nil {
			t.Fatalf("Parse: %v", err)
		}
		if err := v.Patch([]byte(`[{"op":"copy","from":"/a","path":"/b"}]`)); err != nil {
			t.Fatalf("Patch: %v", err)
		}
		want := "{\n\t\"a\": {\n\t\t\"x\": 1,\n\t},\"b\":{\n\t\t\"x\": 1,\n\t}\n}\n"
		if got := string(v.Pack()); got != want {
			t.Errorf("Patch copy Pack() = %q, want %q", got, want)
		}
	})
}

func BenchmarkAll(b *testing.B) {
	v, err := Parse([]byte(`["fizz", {"key": ["value", {"foo": "bar"}]}, [1,2,3], "buzz"]`))
	if err != nil {
		b.Fatalf("Parse: %v", err)
	}

	b.ReportAllocs()

	for b.Loop() {
		for range v.All() {
			// no-op
		}
	}
}
