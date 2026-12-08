// Copyright (c) 2026 Tailscale Inc & AUTHORS All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package hujson

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestParseMaxDepth(t *testing.T) {
	// Exactly maxNestingDepth levels of arrays should succeed.
	atLimitArr := strings.Repeat("[", maxNestingDepth) + "null" + strings.Repeat("]", maxNestingDepth)
	if _, err := Parse([]byte(atLimitArr)); err != nil {
		t.Fatalf("Parse at maxNestingDepth (%d) arrays failed: %v", maxNestingDepth, err)
	}

	// Exceeding maxNestingDepth with arrays should fail with errMaxDepth.
	overLimitArr := strings.Repeat("[", maxNestingDepth+1) + "null" + strings.Repeat("]", maxNestingDepth+1)
	if _, err := Parse([]byte(overLimitArr)); !errors.Is(err, errMaxDepth) {
		t.Fatalf("Parse over maxNestingDepth arrays = %v, want %v", err, errMaxDepth)
	}

	// Exactly maxNestingDepth levels of objects should succeed.
	atLimitObj := strings.Repeat(`{"a":`, maxNestingDepth) + "null" + strings.Repeat("}", maxNestingDepth)
	if _, err := Parse([]byte(atLimitObj)); err != nil {
		t.Fatalf("Parse at maxNestingDepth (%d) objects failed: %v", maxNestingDepth, err)
	}

	// Exceeding maxNestingDepth with objects should fail with errMaxDepth.
	overLimitObj := strings.Repeat(`{"a":`, maxNestingDepth+1) + "null" + strings.Repeat("}", maxNestingDepth+1)
	if _, err := Parse([]byte(overLimitObj)); !errors.Is(err, errMaxDepth) {
		t.Fatalf("Parse over maxNestingDepth objects = %v, want %v", err, errMaxDepth)
	}

	// Deeply nested unclosed input should fail without exhausting the stack.
	hugeUnclosed := strings.Repeat("[", 100_000)
	if _, err := Parse([]byte(hugeUnclosed)); !errors.Is(err, errMaxDepth) {
		t.Fatalf("Parse huge unclosed = %v, want %v", err, errMaxDepth)
	}
}

func TestParseInvalidLiteralErrorTruncated(t *testing.T) {
	// A huge invalid string literal should not produce a megabyte-sized error message.
	huge := `"` + strings.Repeat("a", 1<<20) + "\x00" + `"`
	_, err := Parse([]byte(huge))
	if err == nil {
		t.Fatal("Parse succeeded on invalid string literal, want error")
	}
	if len(err.Error()) > 256 {
		t.Fatalf("error message too long (%d bytes): %s...", len(err.Error()), err.Error()[:120])
	}

	// A huge invalid number literal should also be truncated in the error message.
	hugeNum := "0" + strings.Repeat("1", 1<<20)
	_, err = Parse([]byte(hugeNum))
	if err == nil {
		t.Fatal("Parse succeeded on invalid number literal, want error")
	}
	if len(err.Error()) > 256 {
		t.Fatalf("error message too long (%d bytes): %s...", len(err.Error()), err.Error()[:120])
	}
}

func TestFormatAlignSpaceBlowup(t *testing.T) {
	// One very long key alongside many short keys must not cause quadratic
	// space expansion during column alignment.
	var sb strings.Builder
	sb.WriteString("{\n")
	sb.WriteString(`"` + strings.Repeat("k", 50_000) + `": 1,` + "\n")
	for i := 0; i < 2000; i++ {
		fmt.Fprintf(&sb, `"a%d": 1,`+"\n", i)
	}
	sb.WriteString("}\n")
	in := []byte(sb.String())

	out, err := Format(in)
	if err != nil {
		t.Fatalf("Format error: %v", err)
	}
	if len(out) > len(in)*3 {
		t.Fatalf("Format output expanded unexpectedly: in=%d bytes, out=%d bytes", len(in), len(out))
	}

	// Verify idempotency.
	out2, err := Format(out)
	if err != nil {
		t.Fatalf("second Format error: %v", err)
	}
	if !bytes.Equal(out, out2) {
		t.Fatalf("Format is not idempotent after long-key alignment break")
	}
}

func TestFormatIndentDepthCap(t *testing.T) {
	// Deep nesting with many elements or block comment lines must cap leading
	// indentation so output size stays linear.
	const depth = 500
	var sb strings.Builder
	for i := 0; i < depth; i++ {
		sb.WriteString("[\n")
	}
	sb.WriteString("/*\n")
	for i := 0; i < 1000; i++ {
		sb.WriteString("line\n")
	}
	sb.WriteString("*/\n")
	for i := 0; i < 1000; i++ {
		sb.WriteString("0,\n")
	}
	for i := 0; i < depth; i++ {
		sb.WriteString("]\n")
	}
	in := []byte(sb.String())

	out, err := Format(in)
	if err != nil {
		t.Fatalf("Format error: %v", err)
	}
	// Without the indent cap, 2000 lines * 500 tabs would be ~1 MiB of tabs.
	// With maxIndentDepth=64, total output stays well under 300 KiB.
	if len(out) > 300_000 {
		t.Fatalf("Format output too large: %d bytes (in=%d bytes)", len(out), len(in))
	}

	// Verify idempotency.
	out2, err := Format(out)
	if err != nil {
		t.Fatalf("second Format error: %v", err)
	}
	if !bytes.Equal(out, out2) {
		t.Fatalf("Format is not idempotent at depth > maxIndentDepth")
	}
}

func TestFormatDeepNestedSingleLineObjects(t *testing.T) {
	// Deeply nested single-line objects used to trigger O(depth * N) work in
	// alignObjectValues via repeated recursive hasNewline scans.
	const depth = 800
	in := []byte("{\n\"x\": " + strings.Repeat(`{"a":`, depth) + "1" + strings.Repeat("}", depth) + "\n}")
	out, err := Format(in)
	if err != nil {
		t.Fatalf("Format error: %v", err)
	}
	out2, err := Format(out)
	if err != nil {
		t.Fatalf("second Format error: %v", err)
	}
	if !bytes.Equal(out, out2) {
		t.Fatalf("Format is not idempotent on deeply nested objects")
	}
}

func TestFormatDoesNotMutateInput(t *testing.T) {
	inputs := []string{
		"  // hi  \nnull",
		"null /* a */ ",
		"  /* comment */  null  ",
		"{\n  \"a\":   1,\n  \"bb\": 2,\n}",
	}
	for _, s := range inputs {
		in := []byte(s)
		orig := bytes.Clone(in)
		if _, err := Format(in); err != nil {
			t.Fatalf("Format(%q) error: %v", s, err)
		}
		if !bytes.Equal(in, orig) {
			t.Errorf("Format mutated input %q -> %q", orig, in)
		}
	}
}

func TestPatchCopyBombNodes(t *testing.T) {
	// Doubling an array 30 times via copy would create 2^30 elements without a limit.
	v, err := Parse([]byte(`{"a": [1]}`))
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}
	var ops []string
	for i := 0; i < 30; i++ {
		ops = append(ops, `{"op": "copy", "from": "/a", "path": "/a/-"}`)
	}
	patch := "[" + strings.Join(ops, ",") + "]"
	err = v.Patch([]byte(patch))
	if err == nil || !strings.Contains(err.Error(), errPatchCopyLimit.Error()) {
		t.Fatalf("Patch copy bomb error = %v, want %q", err, errPatchCopyLimit)
	}
}

func TestPatchCopyBombBytes(t *testing.T) {
	// Repeatedly copying a large string must hit the byte copy limit.
	bigStr := strings.Repeat("x", 200_000)
	v, err := Parse([]byte(`{"a": "` + bigStr + `", "b": []}`))
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}
	var ops []string
	for i := 0; i < 100; i++ {
		ops = append(ops, `{"op": "copy", "from": "/a", "path": "/b/-"}`)
	}
	patch := "[" + strings.Join(ops, ",") + "]"
	err = v.Patch([]byte(patch))
	if err == nil || !strings.Contains(err.Error(), errPatchCopyLimit.Error()) {
		t.Fatalf("Patch byte copy bomb error = %v, want %q", err, errPatchCopyLimit)
	}
}

func TestPatchCopyBombComments(t *testing.T) {
	// Repeatedly copying a value with a large leading comment must hit the byte copy limit.
	bigComment := "// " + strings.Repeat("c", 200_000) + "\n"
	v, err := Parse([]byte("{\n" + bigComment + `"a": 1, "b": []}`))
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}
	var ops []string
	for i := 0; i < 100; i++ {
		ops = append(ops, `{"op": "copy", "from": "/a", "path": "/b/-"}`)
	}
	patch := "[" + strings.Join(ops, ",") + "]"
	err = v.Patch([]byte(patch))
	if err == nil || !strings.Contains(err.Error(), errPatchCopyLimit.Error()) {
		t.Fatalf("Patch comment copy bomb error = %v, want %q", err, errPatchCopyLimit)
	}
}

func TestPatchDepthLimit(t *testing.T) {
	// Inserting a 600-deep value at depth 600 must be rejected rather than
	// producing an AST deeper than maxNestingDepth.
	doc := strings.Repeat(`{"a":`, 600) + "null" + strings.Repeat("}", 600)
	val := strings.Repeat("[", 600) + "1" + strings.Repeat("]", 600)
	path := strings.Repeat("/a", 600)

	for _, op := range []string{"add", "replace"} {
		t.Run(op, func(t *testing.T) {
			v, err := Parse([]byte(doc))
			if err != nil {
				t.Fatalf("Parse error: %v", err)
			}
			patch := fmt.Sprintf(`[{"op": %q, "path": %q, "value": %s}]`, op, path, val)
			err = v.Patch([]byte(patch))
			if err == nil || !strings.Contains(err.Error(), errMaxDepth.Error()) {
				t.Fatalf("Patch %s over max depth error = %v, want %q", op, err, errMaxDepth)
			}
		})
	}

	// Self-copying to double depth repeatedly must also hit errMaxDepth.
	t.Run("copy depth", func(t *testing.T) {
		v, err := Parse([]byte(`{"a": {"b": 1}}`))
		if err != nil {
			t.Fatalf("Parse error: %v", err)
		}
		var ops []string
		p := "/a/b"
		for i := 0; i < 12; i++ {
			ops = append(ops, fmt.Sprintf(`{"op": "copy", "from": "/a", "path": %q}`, p))
			// After copying /a (depth 2^i) into p, double the path depth for the next copy.
			p = "/a" + strings.Repeat("/b", 1<<(i+1))
		}
		patch := "[" + strings.Join(ops, ",") + "]"
		err = v.Patch([]byte(patch))
		if err == nil || !strings.Contains(err.Error(), errMaxDepth.Error()) {
			t.Fatalf("Patch copy depth bomb error = %v, want %q", err, errMaxDepth)
		}
	})
}

func TestPatchTooManyOps(t *testing.T) {
	v, err := Parse([]byte(`{}`))
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}
	var sb strings.Builder
	sb.WriteByte('[')
	for i := 0; i < maxPatchOps+1; i++ {
		if i > 0 {
			sb.WriteByte(',')
		}
		sb.WriteString(`{"op":"add","path":"/a","value":1}`)
	}
	sb.WriteByte(']')
	err = v.Patch([]byte(sb.String()))
	if !errors.Is(err, errPatchTooManyOps) {
		t.Fatalf("Patch too many ops error = %v, want %v", err, errPatchTooManyOps)
	}
}

func TestPatchWorkLimit(t *testing.T) {
	// Quadratic array front-insertions must be stopped by the work budget.
	t.Run("array shift", func(t *testing.T) {
		doc := "[" + strings.Repeat("0,", 5000) + "0]"
		v, err := Parse([]byte(doc))
		if err != nil {
			t.Fatalf("Parse error: %v", err)
		}
		var ops []string
		for i := 0; i < 5000; i++ {
			ops = append(ops, `{"op": "add", "path": "/0", "value": 0}`)
		}
		patch := "[" + strings.Join(ops, ",") + "]"
		err = v.Patch([]byte(patch))
		if err == nil || !strings.Contains(err.Error(), errPatchWorkLimit.Error()) {
			t.Fatalf("Patch array shift error = %v, want %q", err, errPatchWorkLimit)
		}
	})

	// Repeated linear scans of a large object must be stopped by the work budget.
	t.Run("object scan", func(t *testing.T) {
		var doc strings.Builder
		doc.WriteByte('{')
		for i := 0; i < 5000; i++ {
			if i > 0 {
				doc.WriteByte(',')
			}
			fmt.Fprintf(&doc, `"k%d":0`, i)
		}
		doc.WriteByte('}')
		v, err := Parse([]byte(doc.String()))
		if err != nil {
			t.Fatalf("Parse error: %v", err)
		}
		var ops []string
		for i := 0; i < 5000; i++ {
			ops = append(ops, `{"op": "add", "path": "/k4999", "value": 1}`)
		}
		patch := "[" + strings.Join(ops, ",") + "]"
		err = v.Patch([]byte(patch))
		if err == nil || !strings.Contains(err.Error(), errPatchWorkLimit.Error()) {
			t.Fatalf("Patch object scan error = %v, want %q", err, errPatchWorkLimit)
		}
	})

	// Repeated test operations on a large value must be stopped by the work budget.
	t.Run("repeated test", func(t *testing.T) {
		doc := "[" + strings.Repeat("1,", 5000) + "1]"
		v, err := Parse([]byte(doc))
		if err != nil {
			t.Fatalf("Parse error: %v", err)
		}
		op := fmt.Sprintf(`{"op": "test", "path": "", "value": %s}`, doc)
		var ops []string
		for i := 0; i < 50; i++ {
			ops = append(ops, op)
		}
		patch := "[" + strings.Join(ops, ",") + "]"
		err = v.Patch([]byte(patch))
		if err == nil || !strings.Contains(err.Error(), errPatchWorkLimit.Error()) {
			t.Fatalf("Patch repeated test error = %v, want %q", err, errPatchWorkLimit)
		}
	})
}

func TestFindHardening(t *testing.T) {
	// Leading zeros on non-zero array indices must be rejected by Patch too.
	v, err := Parse([]byte(`[1, 2]`))
	if err != nil {
		t.Fatalf("Parse error: %v", err)
	}
	if err := v.Patch([]byte(`[{"op": "replace", "path": "/01", "value": 3}]`)); err == nil {
		t.Fatal("Patch accepted leading-zero array index /01, want error")
	}

	// An oversized invalid array index must be truncated in the error message.
	hugeIdx := "/0" + strings.Repeat("1", 1<<16)
	err = v.Patch([]byte(fmt.Sprintf(`[{"op": "replace", "path": %q, "value": 3}]`, hugeIdx)))
	if err == nil {
		t.Fatal("Patch accepted oversized invalid array index, want error")
	}
	if len(err.Error()) > 256 {
		t.Fatalf("error message too long (%d bytes): %s...", len(err.Error()), err.Error()[:120])
	}

	// Find, Patch copy, and Patch test on a cyclic hand-constructed AST must
	// terminate with maxNestingDepth instead of recursing deeply.
	obj := &Object{}
	root := Value{Value: obj}
	obj.Members = []ObjectMember{{
		Name:  Value{Value: String("a")},
		Value: root,
	}}
	if got := root.Find(strings.Repeat("/a", maxNestingDepth+10)); got != nil {
		t.Fatalf("Find on cyclic AST = %v, want nil", got)
	}
	if err := root.Patch([]byte(`[{"op": "copy", "from": "/a", "path": "/b"}]`)); err == nil || !strings.Contains(err.Error(), errMaxDepth.Error()) {
		t.Fatalf("Patch copy on cyclic AST = %v, want %q", err, errMaxDepth)
	}
	if err := root.Patch([]byte(`[{"op": "test", "path": "/a", "value": {}}]`)); err == nil || !strings.Contains(err.Error(), errMaxDepth.Error()) {
		t.Fatalf("Patch test on cyclic AST = %v, want %q", err, errMaxDepth)
	}
}

func TestCloneZeroValue(t *testing.T) {
	var v Value
	got := v.Clone()
	if got.Value != nil {
		t.Fatalf("Clone of zero Value = %#v, want nil Value", got)
	}
}
