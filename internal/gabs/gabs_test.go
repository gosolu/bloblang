package gabs

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDotPathToSlice(t *testing.T) {
	assert.Equal(t, []string{"foo", "bar", "baz"}, DotPathToSlice("foo.bar.baz"))
	assert.Equal(t, []string{"foo.bar", "baz~qux"}, DotPathToSlice("foo~1bar.baz~0qux"))
	assert.Equal(t, []string{"a~1b"}, DotPathToSlice("a~01b"))
}

func TestSearchAndExists(t *testing.T) {
	c, err := ParseJSON([]byte(`{"a":{"b":1,"nullField":null},"arr":[{"x":10},{"x":20}]}`))
	require.NoError(t, err)

	assert.Equal(t, float64(1), c.S("a", "b").Data())
	assert.True(t, c.Exists("a", "nullField"))
	assert.Nil(t, c.S("a", "nullField").Data())
	assert.False(t, c.Exists("a", "missing"))
	assert.Nil(t, c.S("a", "missing").Data())
	assert.Equal(t, float64(20), c.Search("arr", "1", "x").Data())
	assert.Equal(t, []any{float64(10), float64(20)}, c.Search("arr", "*", "x").Data())
}

func TestSetAndDelete(t *testing.T) {
	c := New()
	_, err := c.Set("val", "a", "b")
	require.NoError(t, err)
	assert.Equal(t, map[string]any{"a": map[string]any{"b": "val"}}, c.Data())

	// Collision on primitive
	_, err = c.Set("bad", "a", "b", "c")
	require.ErrorIs(t, err, ErrPathCollision)

	// Collision on primitive root
	prim := Wrap("hello")
	_, err = prim.Set("val", "a")
	require.ErrorIs(t, err, ErrPathCollision)

	// Nested array append via "-"
	arrObj := Wrap(map[string]any{"items": []any{"first"}})
	_, err = arrObj.Set("second", "items", "-")
	require.NoError(t, err)
	assert.Equal(t, []any{"first", "second"}, arrObj.S("items").Data())

	// Root array append returns specific sentinel error expected by mapping assignment
	rootArr := Wrap([]any{"first"})
	_, err = rootArr.Set("second", "-")
	require.EqualError(t, err, "unable to append new array index at root of path")

	// Delete map key and slice element
	require.NoError(t, c.Delete("a", "b"))
	assert.False(t, c.Exists("a", "b"))

	require.NoError(t, arrObj.Delete("items", "0"))
	assert.Equal(t, []any{"second"}, arrObj.S("items").Data())
}

func TestMergeAndMergeFn(t *testing.T) {
	a := map[string]any{"first": "val1", "third": []any{3}}
	b := map[string]any{"second": "val2", "third": []any{6}}

	root := New()
	require.NoError(t, root.Merge(Wrap(a)))
	require.NoError(t, root.Merge(Wrap(b)))
	require.NoError(t, root.Merge(Wrap(a)))

	assert.Equal(t, map[string]any{
		"first":  []any{"val1", "val1"},
		"second": "val2",
		"third":  []any{3, 6, 3},
	}, root.Data())
	// Original inputs must not be mutated
	assert.Equal(t, []any{3}, a["third"])

	assigned := New()
	assigner := func(dest, src any) any { return src }
	require.NoError(t, assigned.MergeFn(Wrap(map[string]any{"a": 1, "b": 2}), assigner))
	require.NoError(t, assigned.MergeFn(Wrap(map[string]any{"b": 99, "c": 3}), assigner))
	assert.Equal(t, map[string]any{"a": 1, "b": 99, "c": 3}, assigned.Data())
}

func TestFlatten(t *testing.T) {
	c, err := ParseJSON([]byte(`{"foo":[{"bar":"1"},{"bar":{}},{"bar":"2"},{"bar":[]}]}`))
	require.NoError(t, err)

	flat, err := c.Flatten()
	require.NoError(t, err)
	assert.Equal(t, map[string]any{
		"foo.0.bar": "1",
		"foo.2.bar": "2",
	}, flat)

	flatEmpty, err := c.FlattenIncludeEmpty()
	require.NoError(t, err)
	assert.Equal(t, map[string]any{
		"foo.0.bar": "1",
		"foo.1.bar": struct{}{},
		"foo.2.bar": "2",
		"foo.3.bar": []struct{}{},
	}, flatEmpty)
}

func TestJSONEncoding(t *testing.T) {
	c := Wrap(map[string]any{"a": 1})
	assert.Equal(t, `{"a":1}`, c.String())
	assert.Equal(t, []byte(`{"a":1}`), c.Bytes())
	assert.Equal(t, "{\n  \"a\": 1\n}", c.StringIndent("", "  "))
	assert.Equal(t, "null", (*Container)(nil).String())
}
