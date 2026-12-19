// Copyright 2025 Redpanda Data, Inc.

package mapping

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/gosolu/bloblang/internal/gabs"

	"github.com/gosolu/bloblang/internal/bloblang/query"
	"github.com/gosolu/bloblang/internal/value"
)

//------------------------------------------------------------------------------

type metaMsg interface {
	MetaSetMut(key string, value any)
	MetaDelete(key string)
	MetaIterMut(f func(k string, v any) error) error
}

// AssignmentContext contains references to all potential assignment
// destinations of a given mapping.
type AssignmentContext struct {
	Vars  map[string]any
	Meta  metaMsg
	Value *any
}

// Assignment represents a way of assigning a queried value to something within
// an assignment context. This could be a Benthos message, a variable, a
// metadata field, etc.
type Assignment interface {
	Apply(value any, ctx AssignmentContext) error
	Target() TargetPath
}

//------------------------------------------------------------------------------

// VarAssignment creates a variable and assigns it a value.
type VarAssignment struct {
	name string
}

// NewVarAssignment creates a new variable assignment.
func NewVarAssignment(name string) *VarAssignment {
	return &VarAssignment{
		name: name,
	}
}

// Apply a value to a variable.
func (v *VarAssignment) Apply(val any, ctx AssignmentContext) error {
	if _, deleted := val.(value.Delete); deleted {
		delete(ctx.Vars, v.name)
	} else {
		ctx.Vars[v.name] = val
	}
	return nil
}

// Target returns a representation of what the assignment targets.
func (v *VarAssignment) Target() TargetPath {
	return NewTargetPath(TargetVariable, v.name)
}

//------------------------------------------------------------------------------

// MetaAssignment assigns a value to a metadata key of a message. If the key is
// omitted and the value is an object then the metadata of the message is reset
// to the contents of the value.
type MetaAssignment struct {
	key *string
}

// NewMetaAssignment creates a new meta assignment.
func NewMetaAssignment(key *string) *MetaAssignment {
	return &MetaAssignment{
		key: key,
	}
}

// Apply a value to a metadata key.
func (m *MetaAssignment) Apply(val any, ctx AssignmentContext) error {
	if ctx.Meta == nil {
		return errors.New("unable to assign metadata in the current context")
	}
	_, deleted := val.(value.Delete)
	if !deleted {
		val = value.IClone(val)
	}
	if m.key == nil {
		if deleted {
			_ = ctx.Meta.MetaIterMut(func(k string, _ any) error {
				ctx.Meta.MetaDelete(k)
				return nil
			})
		} else {
			if m, ok := val.(map[string]any); ok {
				_ = ctx.Meta.MetaIterMut(func(k string, _ any) error {
					ctx.Meta.MetaDelete(k)
					return nil
				})
				for k, v := range m {
					ctx.Meta.MetaSetMut(k, v)
				}
			} else {
				return fmt.Errorf("setting root meta object requires object value, received: %T", val)
			}
		}
		return nil
	}
	if deleted {
		ctx.Meta.MetaDelete(*m.key)
	} else {
		ctx.Meta.MetaSetMut(*m.key, val)
	}
	return nil
}

// Target returns a representation of what the assignment targets.
func (m *MetaAssignment) Target() TargetPath {
	var path []string
	if m.key != nil {
		path = []string{*m.key}
	}
	return NewTargetPath(TargetMetadata, path...)
}

//------------------------------------------------------------------------------

// JSONAssignment creates a path within the structured message and assigns it a
// value.
type JSONAssignment struct {
	path []string
}

// NewJSONAssignment creates a new JSON assignment.
func NewJSONAssignment(path ...string) *JSONAssignment {
	return &JSONAssignment{
		path: path,
	}
}

func findTheNonObject(gObj *gabs.Container, allowArray bool, paths ...string) (culprit, typeStr string) {
	if _, isObj := gObj.Data().(map[string]any); !isObj {
		return "", string(value.ITypeOf(gObj.Data()))
	}

	var culpritSlice []string
	for _, path := range paths {
		culpritSlice = append(culpritSlice, query.SliceToDotPath(path))
		gObj = gObj.S(path)

		_, isObj := gObj.Data().(map[string]any)
		_, isArray := gObj.Data().([]any)
		if !isObj && (!isArray || !allowArray) {
			return strings.Join(culpritSlice, "."), string(value.ITypeOf(gObj.Data()))
		}
	}

	return strings.Join(culpritSlice, "."), string(value.ITypeOf(gObj.Data()))
}

// Apply a value to the target JSON path.
func (j *JSONAssignment) Apply(val any, ctx AssignmentContext) error {
	_, deleted := val.(value.Delete)
	if !deleted {
		val = value.IClone(val)
	}
	if len(j.path) == 0 {
		*ctx.Value = val
		return nil
	}
	if _, isNothing := (*ctx.Value).(value.Nothing); isNothing || *ctx.Value == nil {
		*ctx.Value = map[string]any{}
	}

	if deleted {
		newRoot, _ := gabs.DeleteRaw(*ctx.Value, j.path...)
		*ctx.Value = newRoot
		return nil
	}

	if len(j.path) == 1 {
		if m, ok := (*ctx.Value).(map[string]any); ok {
			m[j.path[0]] = val
			return nil
		}
	}

	newRoot, err := gabs.SetRaw(*ctx.Value, val, j.path...)
	if errors.Is(err, gabs.ErrRootArrayAppend) {
		if s, ok := (*ctx.Value).([]any); ok {
			newPath := make([]string, len(j.path))
			copy(newPath, j.path)
			newPath[0] = strconv.Itoa(len(s))
			newRoot, err = gabs.SetRaw(append(s, map[string]any{}), val, newPath...)
		}
	}
	if err != nil {
		if errors.Is(err, gabs.ErrPathCollision) {
			culprit, typeStr := findTheNonObject(gabs.Wrap(*ctx.Value), false, j.path...)
			if culprit == "" {
				return fmt.Errorf(
					"unable to set target path %v as the value of the root was a non-object type (%v)",
					query.SliceToDotPath(j.path...), typeStr,
				)
			}
			return fmt.Errorf(
				"unable to set target path %v as the value of %v was a non-object type (%v)",
				query.SliceToDotPath(j.path...), culprit, typeStr,
			)
		}
		return fmt.Errorf("unable to set target path %v: %w", query.SliceToDotPath(j.path...), err)
	}
	*ctx.Value = newRoot
	return nil
}

// Target returns a representation of what the assignment targets.
func (j *JSONAssignment) Target() TargetPath {
	var path []string
	if len(j.path) > 0 {
		path = make([]string, len(j.path))
		copy(path, j.path)
	}
	return NewTargetPath(TargetValue, path...)
}

//------------------------------------------------------------------------------
