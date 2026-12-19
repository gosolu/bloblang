// Package gabs provides dynamic traversal, mutation, merging, flattening, and
// JSON encoding for arbitrary structured Go values (map[string]any, []any, and
// scalar JSON types).
package gabs

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

var (
	// ErrPathCollision indicates a non-container value blocked traversal while setting a path.
	ErrPathCollision = errors.New("encountered value collision whilst building path")
	// ErrNotObj indicates the target value is not an object.
	ErrNotObj = errors.New("not an object")
	// ErrNotFound indicates a target path could not be resolved.
	ErrNotFound = errors.New("field not found")
	// ErrInvalidPath indicates an empty or malformed path.
	ErrInvalidPath = errors.New("invalid path")
	// ErrOutOfBounds indicates an array index is outside the bounds of a slice.
	ErrOutOfBounds = errors.New("out of bounds")
	// ErrRootArrayAppend indicates an attempt to append to an array at the root of a path.
	ErrRootArrayAppend = errors.New("unable to append new array index at root of path")
)

// Container wraps a dynamic structured value.
type Container struct {
	object any
}

// New creates a Container wrapping an empty JSON object.
func New() *Container {
	return &Container{object: map[string]any{}}
}

// Wrap creates a Container wrapping an existing Go value.
func Wrap(root any) *Container {
	return &Container{object: root}
}

// ParseJSON unmarshals a JSON payload into a Container.
func ParseJSON(sample []byte) (*Container, error) {
	var v any
	if err := json.Unmarshal(sample, &v); err != nil {
		return nil, err
	}
	return &Container{object: v}, nil
}

// Data returns the underlying value held by the container, or nil if g is nil.
func (g *Container) Data() any {
	if g == nil {
		return nil
	}
	return g.object
}

// DotPathToSlice splits a dot-separated path into segments and unescapes
// JSON-Pointer-style escape sequences (~1 -> ".", ~0 -> "~").
func DotPathToSlice(path string) []string {
	parts := strings.Split(path, ".")
	for i, seg := range parts {
		if strings.Contains(seg, "~") {
			seg = strings.ReplaceAll(seg, "~1", ".")
			seg = strings.ReplaceAll(seg, "~0", "~")
			parts[i] = seg
		}
	}
	return parts
}

// S is a shorthand alias for Search.
func (g *Container) S(hierarchy ...string) *Container {
	return g.Search(hierarchy...)
}

// SearchRaw resolves a path of keys and array indices against root without
// allocating a Container wrapper. It returns (val, true) if the path exists
// (even if val is nil), or (nil, false) if any segment does not exist.
func SearchRaw(root any, hierarchy ...string) (any, bool) {
	if len(hierarchy) == 0 {
		return root, true
	}

	obj := root
	for i, seg := range hierarchy {
		switch cur := obj.(type) {
		case map[string]any:
			val, ok := cur[seg]
			if !ok {
				return nil, false
			}
			obj = val
		case []any:
			if seg == "*" {
				var res []any
				if i+1 >= len(hierarchy) {
					res = cur
				} else {
					res = make([]any, 0, len(cur))
					for _, elem := range cur {
						if sub, ok := SearchRaw(elem, hierarchy[i+1:]...); ok {
							res = append(res, sub)
						}
					}
				}
				if len(res) == 0 {
					return nil, false
				}
				return res, true
			}
			idx, err := strconv.Atoi(seg)
			if err != nil || idx < 0 || idx >= len(cur) {
				return nil, false
			}
			obj = cur[idx]
		default:
			return nil, false
		}
	}
	return obj, true
}

// Search resolves a path of keys and array indices against the container.
// It returns nil if any path segment does not exist. A present key whose value
// is nil returns a non-nil Container wrapping nil.
func (g *Container) Search(hierarchy ...string) *Container {
	if g == nil {
		return nil
	}
	if len(hierarchy) == 0 {
		return g
	}
	obj, ok := SearchRaw(g.object, hierarchy...)
	if !ok {
		return nil
	}
	return &Container{object: obj}
}

// Exists reports whether the target path exists in the container (even if its value is nil).
func (g *Container) Exists(hierarchy ...string) bool {
	if g == nil {
		return false
	}
	_, ok := SearchRaw(g.object, hierarchy...)
	return ok
}

// SetRaw assigns value at the specified path on root, creating intermediate
// objects as needed, and returns the (possibly newly created) root value.
// A "-" segment on an existing nested array appends a new element.
func SetRaw(root any, value any, hierarchy ...string) (any, error) {
	if len(hierarchy) == 0 {
		return value, nil
	}
	if root == nil {
		root = map[string]any{}
	}
	if len(hierarchy) == 1 {
		if m, ok := root.(map[string]any); ok {
			m[hierarchy[0]] = value
			return root, nil
		}
	}

	const (
		parentNone = iota
		parentMap
		parentSlice
	)
	var (
		pKind  int
		pMap   map[string]any
		pKey   string
		pSlice []any
		pIdx   int
	)

	cur := root
	for i, seg := range hierarchy {
		isLast := i == len(hierarchy)-1

		switch node := cur.(type) {
		case map[string]any:
			if isLast {
				node[seg] = value
				return root, nil
			}
			next, exists := node[seg]
			if !exists || next == nil {
				child := map[string]any{}
				node[seg] = child
				next = child
			} else {
				switch next.(type) {
				case map[string]any, []any:
				default:
					return root, ErrPathCollision
				}
			}
			pKind = parentMap
			pMap = node
			pKey = seg
			cur = next

		case []any:
			if seg == "-" {
				if pKind == parentNone {
					return root, ErrRootArrayAppend
				}
				if isLast {
					updated := append(node, value)
					if pKind == parentMap {
						pMap[pKey] = updated
					} else {
						pSlice[pIdx] = updated
					}
					return root, nil
				}
				child := map[string]any{}
				idx := len(node)
				updated := append(node, child)
				if pKind == parentMap {
					pMap[pKey] = updated
				} else {
					pSlice[pIdx] = updated
				}
				pKind = parentSlice
				pSlice = updated
				pIdx = idx
				cur = child
				continue
			}

			idx, err := strconv.Atoi(seg)
			if err != nil {
				return root, fmt.Errorf("failed to resolve path segment '%v': found array but segment value '%v' could not be parsed into array index: %v", i, seg, err)
			}
			if idx < 0 {
				return root, fmt.Errorf("failed to resolve path segment '%v': found array but index '%v' is invalid", i, seg)
			}
			if idx >= len(node) {
				return root, fmt.Errorf("failed to resolve path segment '%v': found array but index '%v' exceeded target array size of '%v'", i, seg, len(node))
			}
			if isLast {
				node[idx] = value
				return root, nil
			}
			next := node[idx]
			if next == nil {
				return root, fmt.Errorf("failed to resolve path segment '%v': field '%v' was not found", i, seg)
			}
			switch next.(type) {
			case map[string]any, []any:
			default:
				return root, ErrPathCollision
			}
			pKind = parentSlice
			pSlice = node
			pIdx = idx
			cur = next

		default:
			return root, ErrPathCollision
		}
	}

	return root, nil
}

// Set assigns value at the specified path, creating intermediate objects as needed.
// A "-" segment on an existing nested array appends a new element.
func (g *Container) Set(value any, hierarchy ...string) (*Container, error) {
	if g == nil {
		return nil, ErrNotObj
	}
	if len(hierarchy) == 0 {
		g.object = value
		return g, nil
	}
	if g.object == nil {
		g.object = map[string]any{}
	}
	newRoot, err := SetRaw(g.object, value, hierarchy...)
	if err != nil {
		return nil, err
	}
	g.object = newRoot
	return &Container{object: value}, nil
}

// DeleteRaw removes the field or array element at hierarchy from root.
func DeleteRaw(root any, hierarchy ...string) (any, error) {
	if root == nil {
		return root, ErrNotObj
	}
	if len(hierarchy) == 0 {
		return root, ErrInvalidPath
	}
	if len(hierarchy) == 1 {
		if m, ok := root.(map[string]any); ok {
			if _, exists := m[hierarchy[0]]; !exists {
				return root, ErrNotFound
			}
			delete(m, hierarchy[0])
			return root, nil
		}
	}

	const (
		parentRoot = iota
		parentMap
		parentSlice
	)
	var (
		pKind  int
		pMap   map[string]any
		pKey   string
		pSlice []any
		pIdx   int
	)

	cur := root
	for i := 0; i < len(hierarchy)-1; i++ {
		seg := hierarchy[i]
		switch node := cur.(type) {
		case map[string]any:
			next, ok := node[seg]
			if !ok {
				return root, ErrNotFound
			}
			pKind = parentMap
			pMap = node
			pKey = seg
			cur = next
		case []any:
			idx, err := strconv.Atoi(seg)
			if err != nil || idx < 0 || idx >= len(node) {
				return root, ErrNotFound
			}
			pKind = parentSlice
			pSlice = node
			pIdx = idx
			cur = node[idx]
		default:
			return root, ErrNotFound
		}
	}

	last := hierarchy[len(hierarchy)-1]
	switch node := cur.(type) {
	case map[string]any:
		if _, ok := node[last]; !ok {
			return root, ErrNotFound
		}
		delete(node, last)
		return root, nil
	case []any:
		if len(hierarchy) < 2 {
			return root, errors.New("unable to delete array index at root of path")
		}
		idx, err := strconv.Atoi(last)
		if err != nil {
			return root, fmt.Errorf("failed to parse array index '%v': %v", last, err)
		}
		if idx < 0 || idx >= len(node) {
			return root, ErrOutOfBounds
		}
		updated := make([]any, 0, len(node)-1)
		updated = append(updated, node[:idx]...)
		updated = append(updated, node[idx+1:]...)
		switch pKind {
		case parentRoot:
			root = updated
		case parentMap:
			pMap[pKey] = updated
		case parentSlice:
			pSlice[pIdx] = updated
		}
		return root, nil
	default:
		return root, ErrNotObj
	}
}

// Delete removes the field or array element at hierarchy.
func (g *Container) Delete(hierarchy ...string) error {
	if g == nil || g.object == nil {
		return ErrNotObj
	}
	newRoot, err := DeleteRaw(g.object, hierarchy...)
	if err != nil {
		return err
	}
	g.object = newRoot
	return nil
}

// Merge merges source into g. Nested objects are merged recursively; colliding
// non-object values are combined into a slice.
func (g *Container) Merge(source *Container) error {
	return g.MergeFn(source, defaultMergeCollision)
}

func defaultMergeCollision(dest, src any) any {
	if destSlice, ok := dest.([]any); ok {
		if srcSlice, ok := src.([]any); ok {
			out := make([]any, 0, len(destSlice)+len(srcSlice))
			out = append(out, destSlice...)
			return append(out, srcSlice...)
		}
		out := make([]any, 0, len(destSlice)+1)
		out = append(out, destSlice...)
		return append(out, src)
	}
	if srcSlice, ok := src.([]any); ok {
		out := make([]any, 0, 1+len(srcSlice))
		out = append(out, dest)
		return append(out, srcSlice...)
	}
	return []any{dest, src}
}

// MergeFn merges source into g. Nested objects are merged recursively, and
// key collisions where at least one side is not a map are resolved via collisionFn.
// If source is nil or does not wrap a map[string]any, MergeFn is a no-op.
func (g *Container) MergeFn(source *Container, collisionFn func(destination, source any) any) error {
	srcMap, srcOK := source.Data().(map[string]any)
	if !srcOK {
		return nil
	}
	if g == nil {
		return ErrNotObj
	}
	if len(srcMap) == 0 {
		return nil
	}
	if g.object == nil {
		g.object = map[string]any{}
	}

	destMap, destOK := g.object.(map[string]any)
	if !destOK {
		return ErrPathCollision
	}

	mergeMaps(destMap, srcMap, collisionFn)
	return nil
}

// MergeObjects returns a new map created by cloning base and merging src into
// it (when src is a map[string]any). Collisions are resolved via collisionFn
// (or defaultMergeCollision if collisionFn is nil).
func MergeObjects(base map[string]any, src any, collisionFn func(destination, source any) any) map[string]any {
	srcMap, srcOK := src.(map[string]any)
	initCap := len(base)
	if srcOK {
		initCap += len(srcMap)
	}
	out := make(map[string]any, initCap)
	for k, v := range base {
		out[k] = cloneValue(v)
	}
	if srcOK && len(srcMap) > 0 {
		if collisionFn == nil {
			collisionFn = defaultMergeCollision
		}
		mergeMaps(out, srcMap, collisionFn)
	}
	return out
}

func mergeMaps(dest, src map[string]any, collisionFn func(destination, source any) any) {
	for k, srcVal := range src {
		destVal, exists := dest[k]
		if !exists {
			dest[k] = cloneValue(srcVal)
			continue
		}
		destChild, destIsMap := destVal.(map[string]any)
		srcChild, srcIsMap := srcVal.(map[string]any)
		if destIsMap && srcIsMap {
			mergeMaps(destChild, srcChild, collisionFn)
			continue
		}
		dest[k] = collisionFn(destVal, cloneValue(srcVal))
	}
}

func cloneValue(v any) any {
	switch t := v.(type) {
	case map[string]any:
		cp := make(map[string]any, len(t))
		for k, val := range t {
			cp[k] = cloneValue(val)
		}
		return cp
	case []any:
		cp := make([]any, len(t))
		for i, val := range t {
			cp[i] = cloneValue(val)
		}
		return cp
	default:
		return v
	}
}

// Flatten flattens nested objects and arrays into a single-level map with
// dot-separated keys, omitting empty objects and arrays.
func (g *Container) Flatten() (map[string]any, error) {
	return g.flatten(false)
}

// FlattenIncludeEmpty flattens nested objects and arrays into a single-level map
// with dot-separated keys, preserving empty objects (as struct{}{}) and empty
// arrays (as []struct{}{}).
func (g *Container) FlattenIncludeEmpty() (map[string]any, error) {
	return g.flatten(true)
}

func (g *Container) flatten(includeEmpty bool) (map[string]any, error) {
	if g == nil {
		return nil, ErrNotObj
	}
	var initCap int
	switch cur := g.object.(type) {
	case map[string]any:
		initCap = len(cur)
	case []any:
		initCap = len(cur)
	default:
		return nil, ErrNotObj
	}

	out := make(map[string]any, initCap)
	flattenInto(g.object, "", includeEmpty, out)
	return out, nil
}

func flattenInto(v any, prefix string, includeEmpty bool, out map[string]any) {
	switch cur := v.(type) {
	case map[string]any:
		if len(cur) == 0 {
			if includeEmpty {
				out[prefix] = struct{}{}
			}
			return
		}
		for k, val := range cur {
			next := k
			if prefix != "" {
				next = prefix + "." + k
			}
			flattenInto(val, next, includeEmpty, out)
		}
	case []any:
		if len(cur) == 0 {
			if includeEmpty {
				out[prefix] = []struct{}{}
			}
			return
		}
		for i, val := range cur {
			seg := strconv.Itoa(i)
			next := seg
			if prefix != "" {
				next = prefix + "." + seg
			}
			flattenInto(val, next, includeEmpty, out)
		}
	default:
		out[prefix] = v
	}
}

// Bytes marshals the wrapped value as compact JSON bytes.
func (g *Container) Bytes() []byte {
	if g == nil {
		return []byte("null")
	}
	b, err := json.Marshal(g.object)
	if err != nil {
		return []byte("null")
	}
	return b
}

// String marshals the wrapped value as a compact JSON string.
func (g *Container) String() string {
	return string(g.Bytes())
}

// StringIndent marshals the wrapped value as an indented JSON string.
func (g *Container) StringIndent(prefix, indent string) string {
	if g == nil {
		return "null"
	}
	b, err := json.MarshalIndent(g.object, prefix, indent)
	if err != nil {
		return "null"
	}
	return string(b)
}
