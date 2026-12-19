// Copyright 2025 Redpanda Data, Inc.

package parser

import (
	"errors"
	"fmt"
	"strings"

	"github.com/gosolu/bloblang/internal/bloblang/query"
)

var (
	expectedFunctionArgs = []string{"function arguments"}[:1:1]
	expectedMethod       = []string{"method"}[:1:1]
	expectedMethodOrFld  = []string{"method", "field path"}[:2:2]
	expectedFieldPath    = []string{"field path"}[:1:1]
	expectedVarPath      = []string{"variable path"}[:1:1]
	expectedMetaPath     = []string{"metadata path"}[:1:1]
	expectedColon        = []string{":"}[:1:1]
)

func functionArgsParserWithQuery(qParser Func[query.Function]) Func[[]any] {
	pattern := DelimitedPattern(
		Expect(Sequence(charBracketOpen, DiscardedWhitespaceNewlineComments), "function arguments"),
		MustBe(Expect(
			OneOf(
				FuncAsAny(namedArgParserWithQuery(qParser)),
				FuncAsAny(qParser),
			), "function argument"),
		),
		MustBe(Expect(Sequence(Discard(SpacesAndTabs), charComma, DiscardedWhitespaceNewlineComments), "comma")),
		MustBe(Expect(Sequence(DiscardedWhitespaceNewlineComments, charBracketClose), "closing bracket")),
	)
	return func(input []rune) Result[[]any] {
		if len(input) == 0 || input[0] != '(' {
			return Fail[[]any](newStaticError(input, expectedFunctionArgs), input)
		}
		return pattern(input)
	}
}

type namedArg struct {
	name  string
	value any
}

func namedArgParserWithQuery(qParser Func[query.Function]) Func[namedArg] {
	valParser := MustBe(Expect(qParser, "argument value"))
	return func(input []rune) Result[namedArg] {
		// Fast check for `snake_case:` before constructing anything.
		i := 0
		for i < len(input) {
			r := input[i]
			if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' {
				i++
				continue
			}
			break
		}
		if i == 0 {
			return Fail[namedArg](newStaticError(input, expectedSnakeCase), input)
		}
		rem := input[i:]
		if len(rem) == 0 || rem[0] != ':' {
			return Fail[namedArg](newStaticError(rem, expectedColon), input)
		}
		rem = discardSpacesAndTabs(rem[1:])
		vRes := valParser(rem)
		if vRes.Err != nil {
			return Fail[namedArg](vRes.Err, input)
		}
		return Success(namedArg{name: string(input[:i]), value: vRes.Payload}, vRes.Remaining)
	}
}

func parseWithTailsWithQuery(fnParser Func[query.Function], pCtx Context, qParser Func[query.Function]) Func[query.Function] {
	var (
		mapExprPattern Func[query.Function]
		argsParser     Func[[]any]
	)

	return func(input []rune) Result[query.Function] {
		isNot := false
		rem := input
		if len(rem) > 0 && rem[0] == '!' {
			isNot = true
			rem = discardSpacesAndTabs(rem[1:])
		}

		res := fnParser(rem)
		if res.Err != nil {
			return Fail[query.Function](res.Err, input)
		}

		fn := res.Payload
		remaining := res.Remaining
		for {
			if len(remaining) == 0 || remaining[0] != '.' {
				if isNot {
					fn = query.Not(fn)
				}
				return Success(fn, remaining)
			}
			remaining = discardWhitespaceNewlineComments(remaining[1:])

			// 1. foo.(bar | baz)
			if len(remaining) > 0 && remaining[0] == '(' {
				if mapExprPattern == nil {
					mapExprPattern = TakeOnly(2, Sequence(
						strToQuery(Expect(charBracketOpen, "method")),
						strToQuery(DiscardedWhitespaceNewlineComments),
						qParser,
						strToQuery(DiscardedWhitespaceNewlineComments),
						strToQuery(charBracketClose),
					))
				}
				mRes := mapExprPattern(remaining)
				if mRes.Err != nil {
					if !mRes.Err.IsFatal() {
						mRes.Err.Err = errors.New("required")
					}
					return Fail[query.Function](mRes.Err, input)
				}
				method, err := query.NewMapMethod(fn, mRes.Payload)
				if err != nil {
					return Fail[query.Function](NewFatalError(remaining, err), input)
				}
				fn = method
				remaining = mRes.Remaining
				continue
			}

			// 2. foo.bar(...)
			sn := 0
			for sn < len(remaining) {
				r := remaining[sn]
				if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' {
					sn++
					continue
				}
				break
			}
			if sn > 0 && sn < len(remaining) && remaining[sn] == '(' {
				if argsParser == nil {
					argsParser = functionArgsParserWithQuery(qParser)
				}
				aRes := argsParser(remaining[sn:])
				if aRes.Err != nil {
					if !aRes.Err.IsFatal() {
						aRes.Err.Err = errors.New("required")
					}
					return Fail[query.Function](aRes.Err, input)
				}
				targetMethod := string(remaining[:sn])
				params, err := pCtx.Methods.Params(targetMethod)
				if err != nil {
					return Fail[query.Function](NewFatalError(aRes.Remaining, err), input)
				}
				parsedParams, err := extractArgsParserResult(params, aRes.Payload)
				if err != nil {
					return Fail[query.Function](NewFatalError(aRes.Remaining, err), input)
				}
				method, err := pCtx.InitMethod(targetMethod, fn, parsedParams)
				if err != nil {
					return Fail[query.Function](NewFatalError(aRes.Remaining, err), input)
				}
				fn = method
				remaining = aRes.Remaining
				continue
			}

			// 3. foo.bar or foo."bar"
			if idLen := identRunesLen(remaining); idLen > 0 {
				nextFn, err := query.NewGetMethod(fn, string(remaining[:idLen]))
				if err != nil {
					return Fail[query.Function](NewFatalError(remaining, err), input)
				}
				fn = nextFn
				remaining = remaining[idLen:]
				continue
			}
			if len(remaining) > 0 && remaining[0] == '"' {
				qRes := quotedPathSegmentParser(remaining)
				if qRes.Err != nil {
					if !qRes.Err.IsFatal() {
						qRes.Err.Err = errors.New("required")
					}
					return Fail[query.Function](qRes.Err, input)
				}
				nextFn, err := query.NewGetMethod(fn, qRes.Payload)
				if err != nil {
					return Fail[query.Function](NewFatalError(remaining, err), input)
				}
				fn = nextFn
				remaining = qRes.Remaining
				continue
			}

			return Fail[query.Function](NewFatalError(remaining, errors.New("required"), expectedMethodOrFld...), input)
		}
	}
}

func quotedPathSegmentParser(input []rune) Result[string] {
	res := QuotedString(input)
	if res.Err != nil {
		return res
	}

	// Convert into a JSON pointer style path string.
	rawSegment := res.Payload
	if strings.ContainsAny(rawSegment, "~.") {
		rawSegment = strings.ReplaceAll(rawSegment, "~", "~0")
		rawSegment = strings.ReplaceAll(rawSegment, ".", "~1")
	}

	return Success(rawSegment, res.Remaining)
}

var fieldReferencePattern = Expect(
	OneOf(
		identParser(expectedFieldPath),
		quotedPathSegmentParser,
	),
	"field path",
)

func fieldReferenceParser(ctxFn query.Function) Func[query.Function] {
	return func(input []rune) Result[query.Function] {
		res := fieldReferencePattern(input)
		if res.Err != nil {
			return Fail[query.Function](res.Err, input)
		}

		fn, err := query.NewGetMethod(ctxFn, res.Payload)
		if err != nil {
			return Fail[query.Function](NewFatalError(input, err), input)
		}

		return Success(fn, res.Remaining)
	}
}

func variableReferenceParser(input []rune) Result[query.Function] {
	if len(input) == 0 || input[0] != '$' {
		return Fail[query.Function](newStaticError(input, expectedVarPath), input)
	}
	n := identRunesLen(input[1:])
	if n == 0 {
		return Fail[query.Function](newStaticError(input[1:], expectedVarPath), input)
	}
	return Success(query.NewVarFunction(string(input[1:1+n])), input[1+n:])
}

func metadataReferenceParser(input []rune) Result[query.Function] {
	if len(input) == 0 || input[0] != '@' {
		return Fail[query.Function](newStaticError(input, expectedMetaPath), input)
	}
	rem := input[1:]
	if n := identRunesLen(rem); n > 0 {
		return Success(query.NewMetaFunction(string(rem[:n])), rem[n:])
	}
	if len(rem) > 0 && rem[0] == '"' {
		qRes := QuotedString(rem)
		if qRes.Err != nil {
			if qRes.Err.IsFatal() {
				return Fail[query.Function](qRes.Err, input)
			}
			return Success(query.NewMetaFunction(""), rem)
		}
		return Success(query.NewMetaFunction(qRes.Payload), qRes.Remaining)
	}
	return Success(query.NewMetaFunction(""), rem)
}

var fieldReferenceRootPattern = identParser(expectedFieldPath)

func fieldReferenceRootParser(pCtx Context) Func[query.Function] {
	return func(input []rune) Result[query.Function] {
		n := identRunesLen(input)
		if n == 0 {
			return Fail[query.Function](newStaticError(input, expectedFieldPath), input)
		}

		var fn query.Function

		path := string(input[:n])
		switch path {
		case "this":
			fn = query.NewFieldFunction("")
		case "root":
			fn = query.NewRootFieldFunction("")
		default:
			if pCtx.HasNamedContext(path) {
				fn = query.NewNamedContextFieldFunction(path, "")
			} else {
				// TODO V5: Remove this and force this, root, or named contexts
				fn = query.NewFieldFunction(path)
			}
		}

		return Success(fn, input[n:])
	}
}

func extractArgsParserResult(paramsDef query.Params, args []any) (*query.ParsedParams, error) {
	var namelessArgs []any
	var namedArgs map[string]any

	for _, arg := range args {
		namedArg, isNamed := arg.(namedArg)
		if isNamed {
			if namedArgs == nil {
				namedArgs = map[string]any{}
			}
			if _, exists := namedArgs[namedArg.name]; exists {
				return nil, fmt.Errorf("duplicate named arg: %v", namedArg.name)
			}
			namedArgs[namedArg.name] = namedArg.value
		} else {
			namelessArgs = append(namelessArgs, arg)
		}
	}

	if len(namelessArgs) > 0 && len(namedArgs) > 0 {
		return nil, errors.New("cannot mix named and nameless arguments")
	}

	var parsedParams *query.ParsedParams
	var err error
	if len(namedArgs) > 0 {
		parsedParams, err = paramsDef.PopulateNamed(namedArgs)
	} else {
		parsedParams, err = paramsDef.PopulateNameless(namelessArgs...)
	}
	if err != nil {
		return nil, err
	}

	return parsedParams, nil
}

func functionParser(pCtx Context) Func[query.Function] {
	return functionParserWithQuery(pCtx, queryParser(pCtx))
}

func functionParserWithQuery(pCtx Context, qParser Func[query.Function]) Func[query.Function] {
	argsParser := functionArgsParserWithQuery(qParser)

	return func(input []rune) Result[query.Function] {
		sn := 0
		for sn < len(input) {
			r := input[sn]
			if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' {
				sn++
				continue
			}
			break
		}
		if sn == 0 {
			return Fail[query.Function](newStaticError(input, expectedFunction), input)
		}
		afterName := input[sn:]
		if len(afterName) == 0 || afterName[0] != '(' {
			return Fail[query.Function](newStaticError(afterName, expectedFunctionArgs), input)
		}

		aRes := argsParser(afterName)
		if aRes.Err != nil {
			return Fail[query.Function](aRes.Err, input)
		}

		targetFunc := string(input[:sn])
		params, err := pCtx.Functions.Params(targetFunc)
		if err != nil {
			return Fail[query.Function](NewFatalError(aRes.Remaining, err), input)
		}

		parsedParams, err := extractArgsParserResult(params, aRes.Payload)
		if err != nil {
			return Fail[query.Function](NewFatalError(aRes.Remaining, err), input)
		}

		fn, err := pCtx.InitFunction(targetFunc, parsedParams)
		if err != nil {
			return Fail[query.Function](NewFatalError(aRes.Remaining, err), input)
		}
		return Success(fn, aRes.Remaining)
	}
}
