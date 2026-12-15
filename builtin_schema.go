// Copyright 2025 Redpanda Data, Inc.

package bloblang

import (
	"github.com/gosolu/bloblang/internal/bloblang/query"
	"github.com/gosolu/bloblang/schema"
)

func init() {
	MustRegisterMethodV2("infer_schema",
		NewPluginSpec().
			Category(query.MethodCategoryParsing).
			Description("Attempt to infer the schema of a given value. The resulting schema can then be used as an input to schema conversion and enforcement methods.").Version("4.62.0"),
		func(args *ParsedParams) (Method, error) {
			return func(v any) (any, error) {
				s, err := schema.InferFromAny(v)
				if err != nil {
					return nil, err
				}
				return s.ToAny(), nil
			}, nil
		})
}
