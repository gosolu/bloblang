// Copyright 2025 Redpanda Data, Inc.

package bloblang_test

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/gosolu/bloblang"
	"github.com/gosolu/bloblang/internal/bloblang/mapping"
	"github.com/gosolu/bloblang/internal/message"
	"github.com/gosolu/bloblang/internal/testutil/assert"
	"github.com/gosolu/bloblang/internal/testutil/require"
)

func execMappingOnPart(m *bloblang.Executor, part *message.Part) (*message.Part, error) {
	u, ok := m.XUnwrapper().(interface{ Unwrap() *mapping.Executor })
	if !ok {
		return nil, fmt.Errorf("unexpected executor unwrapper type %T", m.XUnwrapper())
	}
	return u.Unwrap().MapPart(0, message.Batch{part})
}

func TestFunctionExamples(t *testing.T) {
	tmpJSONFile, err := os.CreateTemp(t.TempDir(), "benthos_bloblang_functions_test")
	require.NoError(t, err)
	t.Cleanup(func() {
		os.Remove(tmpJSONFile.Name())
	})

	_, err = tmpJSONFile.WriteString(`{"foo":"bar"}`)
	require.NoError(t, err)

	key := "BENTHOS_TEST_BLOBLANG_FILE"
	t.Setenv(key, tmpJSONFile.Name())

	env := bloblang.GlobalEnvironment()
	env.WalkFunctions(func(name string, view *bloblang.FunctionView) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			spec := view.TemplateData()
			for i, e := range spec.Examples {
				if e.SkipTesting {
					continue
				}

				m, err := env.Parse(e.Mapping)
				require.NoError(t, err)

				for j, io := range e.Results {
					part := message.NewPart([]byte(io[0]))
					p, err := execMappingOnPart(m, part)
					exp := io[1]
					if strings.HasPrefix(exp, "Error(") {
						exp = exp[7 : len(exp)-2]
						require.EqualError(t, err, exp, fmt.Sprintf("%v-%v", i, j))
					} else {
						require.NoError(t, err)
						assert.Equal(t, exp, string(p.AsBytes()), fmt.Sprintf("%v-%v", i, j))
					}
				}
			}
		})
	})
}

func TestMethodExamples(t *testing.T) {
	env := bloblang.GlobalEnvironment()
	env.WalkMethods(func(name string, view *bloblang.MethodView) {
		spec := view.TemplateData()
		t.Run(spec.Name, func(t *testing.T) {
			t.Parallel()
			for i, e := range spec.Examples {
				if e.SkipTesting {
					continue
				}

				m, err := env.Parse(e.Mapping)
				require.NoError(t, err)

				for j, io := range e.Results {
					part := message.NewPart([]byte(io[0]))
					p, err := execMappingOnPart(m, part)
					exp := io[1]
					if strings.HasPrefix(exp, "Error(") {
						exp = exp[7 : len(exp)-2]
						require.EqualError(t, err, exp, fmt.Sprintf("%v-%v", i, j))
					} else if exp == "<Message deleted>" {
						require.NoError(t, err)
						require.Nil(t, p)
					} else {
						require.NoError(t, err)
						assert.Equal(t, exp, string(p.AsBytes()), fmt.Sprintf("%v-%v", i, j))
					}
				}
			}
			for _, target := range spec.Categories {
				for i, e := range target.Examples {
					if e.SkipTesting {
						continue
					}

					m, err := env.Parse(e.Mapping)
					require.NoError(t, err)

					for j, io := range e.Results {
						part := message.NewPart([]byte(io[0]))
						p, err := execMappingOnPart(m, part)
						exp := io[1]
						if strings.HasPrefix(exp, "Error(") {
							exp = exp[7 : len(exp)-2]
							require.EqualError(t, err, exp, fmt.Sprintf("%v-%v", i, j))
						} else if exp == "<Message deleted>" {
							require.NoError(t, err)
							require.Nil(t, p)
						} else {
							require.NoError(t, err)
							assert.Equal(t, exp, string(p.AsBytes()), fmt.Sprintf("%v-%v", i, j))
						}
					}
				}
			}
		})
	})
}
