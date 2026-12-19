// Copyright 2025 Redpanda Data, Inc.

package parser

import (
	"github.com/gosolu/bloblang/internal/bloblang/query"
)

var (
	expectedArray  = []string{"array"}[:1:1]
	expectedObject = []string{"object"}[:1:1]
)

func dynamicArrayParserWithQuery(qParser Func[query.Function]) Func[any] {
	pattern := DelimitedPattern(
		Expect(Sequence(
			charSquareOpen,
			DiscardedWhitespaceNewlineComments,
		), "array"),
		Expect(qParser, "object"),
		Sequence(
			Discard(SpacesAndTabs),
			charComma,
			DiscardedWhitespaceNewlineComments,
		),
		Sequence(
			DiscardedWhitespaceNewlineComments,
			charSquareClose,
		),
	)
	return func(input []rune) Result[any] {
		if len(input) == 0 || input[0] != '[' {
			return Fail[any](newStaticError(input, expectedArray), input)
		}
		res := pattern(input)
		if res.Err != nil {
			return Fail[any](res.Err, input)
		}
		return Success[any](query.NewArrayLiteral(res.Payload...), res.Remaining)
	}
}

func dynamicObjectParserWithQuery(qParser Func[query.Function]) Func[any] {
	pattern := DelimitedPattern(
		Expect(Sequence(
			charSquigOpen,
			DiscardedWhitespaceNewlineComments,
		), "object"),
		Sequence(
			OneOf(
				FuncAsAny(QuotedString),
				FuncAsAny(Expect(qParser, "object")),
			),
			FuncAsAny(Discard(SpacesAndTabs)),
			FuncAsAny(charColon),
			FuncAsAny(DiscardedWhitespaceNewlineComments),
			FuncAsAny(Expect(qParser, "object")),
		),
		Sequence(
			Discard(SpacesAndTabs),
			charComma,
			DiscardedWhitespaceNewlineComments,
		),
		Sequence(
			DiscardedWhitespaceNewlineComments,
			charSquigClose,
		),
	)
	return func(input []rune) Result[any] {
		if len(input) == 0 || input[0] != '{' {
			return Fail[any](newStaticError(input, expectedObject), input)
		}
		res := pattern(input)
		if res.Err != nil {
			return Fail[any](res.Err, input)
		}

		values := make([][2]any, 0, len(res.Payload))

		for _, sequenceValue := range res.Payload {
			values = append(values, [2]any{sequenceValue[0], sequenceValue[4]})
		}

		lit, err := query.NewMapLiteral(values)
		if err != nil {
			return Fail[any](NewFatalError(input, err), input)
		}

		return Success(lit, res.Remaining)
	}
}

func literalValueParser(pCtx Context) Func[query.Function] {
	return literalValueParserWithQuery(queryParser(pCtx))
}

func literalValueParserWithQuery(qParser Func[query.Function]) Func[query.Function] {
	p := OneOf(
		FuncAsAny(Boolean),
		FuncAsAny(Number),
		FuncAsAny(TripleQuoteString),
		FuncAsAny(QuotedString),
		FuncAsAny(Null),
		FuncAsAny(dynamicArrayParserWithQuery(qParser)),
		FuncAsAny(dynamicObjectParserWithQuery(qParser)),
	)

	return func(input []rune) Result[query.Function] {
		res := p(input)
		if res.Err != nil {
			return Fail[query.Function](res.Err, res.Remaining)
		}

		if f, isFunction := res.Payload.(query.Function); isFunction {
			return Success(f, res.Remaining)
		}

		return Success[query.Function](query.NewLiteralFunction("", res.Payload), res.Remaining)
	}
}
