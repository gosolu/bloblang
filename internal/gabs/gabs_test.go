package gabs

import (
	"testing"

	"github.com/gosolu/bloblang/internal/testutil/assert"
	"github.com/gosolu/bloblang/internal/testutil/require"
)

func TestDotPathToSlice(t *testing.T) {
	assert.Equal(t, []string{"foo", "bar", "baz"}, DotPathToSlice("foo.bar.baz"))
	assert.Equal(t, []string{"foo.bar", "baz~qux"}, DotPathToSlice("foo~1bar.baz~0qux"))
	assert.Equal(t, []string{"a~1b"}, DotPathToSlice("a~01b"))
}

func TestSearchAndExists(t *testing.T) {
	c, err := ParseJSON([]byte(`{"a":{"b":1,"nullField":null},"arr":[{"x":10},{"x":20}],"empty":[]}`))
	require.NoError(t, err)

	assert.Equal(t, float64(1), c.S("a", "b").Data())
	assert.True(t, c.Exists("a", "nullField"))
	assert.Nil(t, c.S("a", "nullField").Data())
	assert.False(t, c.Exists("a", "missing"))
	assert.Nil(t, c.S("a", "missing").Data())
	assert.Equal(t, float64(20), c.Search("arr", "1", "x").Data())
	assert.Equal(t, []any{float64(10), float64(20)}, c.Search("arr", "*", "x").Data())

	// Wildcard '*' only applies to arrays, never maps (must not iterate maps randomly).
	assert.Nil(t, c.Search("a", "*"))
	assert.False(t, c.Exists("a", "*"))

	// Literal "*" key in a map still resolves normally.
	withStar := Wrap(map[string]any{"*": "literal"})
	assert.Equal(t, "literal", withStar.Search("*").Data())

	// Empty wildcard matches return nil (not found), matching upstream gabs.
	assert.Nil(t, c.Search("empty", "*"))
	assert.Nil(t, c.Search("arr", "*", "missing"))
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

	// Non-numeric array segment returns descriptive error, not ErrPathCollision
	_, err = arrObj.Set("bad", "items", "notanindex")
	require.Error(t, err)
	assert.NotErrorIs(t, err, ErrPathCollision)
	assert.Contains(t, err.Error(), "could not be parsed into array index")

	// Out-of-bounds and negative array index errors
	_, err = arrObj.Set("bad", "items", "-1")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "is invalid")
	_, err = arrObj.Set("bad", "items", "99")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "exceeded target array size")

	// Traversing through a nil array element errors instead of auto-creating an object
	nilElem := Wrap(map[string]any{"items": []any{nil}})
	_, err = nilElem.Set("v", "items", "0", "k")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "was not found")

	// Root array append returns sentinel error expected by mapping assignment
	rootArr := Wrap([]any{"first"})
	_, err = rootArr.Set("second", "-")
	require.ErrorIs(t, err, ErrRootArrayAppend)

	// Deleting from a root array fails, matching upstream gabs
	err = rootArr.Delete("0")
	require.Error(t, err)
	assert.EqualError(t, err, "unable to delete array index at root of path")
	assert.Equal(t, []any{"first"}, rootArr.Data())

	// Delete map key and nested slice element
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

	// Merging a non-map source is a no-op (matching upstream gabs).
	target := Wrap(map[string]any{"k": 1})
	require.NoError(t, target.Merge(Wrap(5)))
	require.NoError(t, target.Merge(Wrap("hello")))
	require.NoError(t, target.Merge(Wrap([]any{1, 2})))
	require.NoError(t, target.Merge(Wrap(nil)))
	require.NoError(t, target.Merge(nil))
	assert.Equal(t, map[string]any{"k": 1}, target.Data())

	// MergeFn with non-map source is also a no-op.
	require.NoError(t, target.MergeFn(Wrap(5), assigner))
	assert.Equal(t, map[string]any{"k": 1}, target.Data())

	// Merging a map into a non-map destination returns ErrPathCollision.
	nonMapDest := Wrap(42)
	err := nonMapDest.Merge(Wrap(map[string]any{"a": 1}))
	require.ErrorIs(t, err, ErrPathCollision)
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

	// Keys containing '.' and '~' must NOT be escaped (matches upstream gabs).
	special, err := ParseJSON([]byte(`{"a.b":{"c":1},"t~x":2}`))
	require.NoError(t, err)
	flatSpecial, err := special.Flatten()
	require.NoError(t, err)
	assert.Equal(t, map[string]any{
		"a.b.c": float64(1),
		"t~x":   float64(2),
	}, flatSpecial)

	// Empty root objects/arrays in FlattenIncludeEmpty.
	emptyObj, err := Wrap(map[string]any{}).FlattenIncludeEmpty()
	require.NoError(t, err)
	assert.Equal(t, map[string]any{"": struct{}{}}, emptyObj)

	emptyArr, err := Wrap([]any{}).FlattenIncludeEmpty()
	require.NoError(t, err)
	assert.Equal(t, map[string]any{"": []struct{}{}}, emptyArr)
}

func TestJSONEncoding(t *testing.T) {
	c := Wrap(map[string]any{"a": 1})
	assert.Equal(t, `{"a":1}`, c.String())
	assert.Equal(t, []byte(`{"a":1}`), c.Bytes())
	assert.Equal(t, "{\n  \"a\": 1\n}", c.StringIndent("", "  "))
	assert.Equal(t, "null", (*Container)(nil).String())
}
