// Copyright 2025 Redpanda Data, Inc.

package parser

import (
	"fmt"

	"github.com/gosolu/bloblang/internal/bloblang/query"
	"github.com/gosolu/bloblang/internal/value"
)

var (
	expectedMatch    = []string{"match"}[:1:1]
	expectedIf       = []string{"if"}[:1:1]
	expectedFunction = []string{"function"}[:1:1]
	expectedCtxName  = []string{"context name"}[:1:1]
)

func matchCaseParserWithQuery(qParser Func[query.Function]) Func[query.MatchCase] {
	ignoreToFn := ZeroedFuncAs[string, query.Function]

	p := Sequence(
		OneOf(
			ZeroedFuncAs[[]string, query.Function](Sequence(
				Expect(
					charUnderscore,
					"match case",
				),
				Optional(SpacesAndTabs),
				Term("=>"),
			)),
			TakeOnly(0, Sequence(
				Expect(
					qParser,
					"match case",
				),
				ignoreToFn(Optional(SpacesAndTabs)),
				ignoreToFn(Term("=>")),
			)),
		),
		ignoreToFn(Optional(SpacesAndTabs)),
		qParser,
	)

	return func(input []rune) Result[query.MatchCase] {
		res := p(input)
		if res.Err != nil {
			return Fail[query.MatchCase](res.Err, input)
		}

		var caseFn query.Function

		if p := res.Payload[0]; p == nil {
			caseFn = query.NewLiteralFunction("", true)
		} else if lit, isLiteral := p.(*query.Literal); isLiteral {
			caseFn = query.ClosureFunction("case statement", func(ctx query.FunctionContext) (any, error) {
				v, ok := ctx.ValueRaw()
				if !ok {
					return false, nil
				}
				return value.ICompare(v, lit.Value), nil
			}, nil)
		} else {
			caseFn = p
		}

		return Success(
			query.NewMatchCase(caseFn, res.Payload[2]),
			res.Remaining,
		)
	}
}

func matchExpressionParser(pCtx Context) Func[query.Function] {
	return matchExpressionParserWithQuery(queryParser(pCtx))
}

func matchExpressionParserWithQuery(qParser Func[query.Function]) Func[query.Function] {
	pattern := Sequence(
		FuncAsAny(Term("match")),
		FuncAsAny(SpacesAndTabs),
		FuncAsAny(Optional(qParser)),
		FuncAsAny(DiscardedWhitespaceNewlineComments),
		FuncAsAny(MustBe(
			DelimitedPattern(
				Sequence(
					charSquigOpen,
					DiscardedWhitespaceNewlineComments,
				),
				matchCaseParserWithQuery(qParser),
				Sequence(
					Discard(SpacesAndTabs),
					OneOf(
						charComma,
						NewlineAllowComment,
					),
					DiscardedWhitespaceNewlineComments,
				),
				Sequence(
					DiscardedWhitespaceNewlineComments,
					charSquigClose,
				),
			),
		)),
	)
	return func(input []rune) Result[query.Function] {
		if len(input) < 5 || input[0] != 'm' || input[1] != 'a' || input[2] != 't' || input[3] != 'c' || input[4] != 'h' {
			return Fail[query.Function](newStaticError(input, expectedMatch), input)
		}
		res := pattern(input)
		if res.Err != nil {
			return Fail[query.Function](res.Err, input)
		}

		seqSlice := res.Payload
		contextFn, _ := seqSlice[2].(query.Function)

		cases := seqSlice[4].([]query.MatchCase)

		return Success(query.NewMatchFunction(contextFn, cases...), res.Remaining)
	}
}

var strToQuery = ZeroedFuncAs[string, query.Function]

func ifExpressionParser(pCtx Context) Func[query.Function] {
	return ifExpressionParserWithQuery(queryParser(pCtx))
}

func ifExpressionParserWithQuery(qParser Func[query.Function]) Func[query.Function] {
	ifParser := Sequence(
		strToQuery(Term("if")),
		strToQuery(SpacesAndTabs),
		MustBe(qParser),
		strToQuery(DiscardedWhitespaceNewlineComments),
		strToQuery(MustBe(charSquigOpen)),
		strToQuery(DiscardedWhitespaceNewlineComments),
		MustBe(qParser),
		strToQuery(DiscardedWhitespaceNewlineComments),
		strToQuery(MustBe(charSquigClose)),
	)

	elseIfParser := Optional(Sequence(
		strToQuery(DiscardedWhitespaceNewlineComments),
		strToQuery(Term("else if")),
		strToQuery(SpacesAndTabs),
		MustBe(qParser),
		strToQuery(DiscardedWhitespaceNewlineComments),
		strToQuery(MustBe(charSquigOpen)),
		strToQuery(DiscardedWhitespaceNewlineComments),
		MustBe(qParser),
		strToQuery(DiscardedWhitespaceNewlineComments),
		strToQuery(MustBe(charSquigClose)),
	))

	elseParser := Optional(Sequence(
		strToQuery(DiscardedWhitespaceNewlineComments),
		strToQuery(Term("else")),
		strToQuery(DiscardedWhitespaceNewlineComments),
		strToQuery(MustBe(charSquigOpen)),
		strToQuery(DiscardedWhitespaceNewlineComments),
		MustBe(qParser),
		strToQuery(DiscardedWhitespaceNewlineComments),
		strToQuery(MustBe(charSquigClose)),
	))

	return func(input []rune) Result[query.Function] {
		if len(input) < 2 || input[0] != 'i' || input[1] != 'f' {
			return Fail[query.Function](newStaticError(input, expectedIf), input)
		}

		res := ifParser(input)
		if res.Err != nil {
			return Fail[query.Function](res.Err, input)
		}

		seqSlice := res.Payload
		queryFn := seqSlice[2]
		ifFn := seqSlice[6]

		var elseIfs []query.ElseIf
		for {
			res = elseIfParser(res.Remaining)
			if res.Err != nil {
				return Fail[query.Function](res.Err, input)
			}
			if res.Payload == nil {
				break
			}
			seqSlice = res.Payload
			elseIfs = append(elseIfs, query.ElseIf{
				QueryFn: seqSlice[3],
				MapFn:   seqSlice[7],
			})
		}

		var elseFn query.Function

		res = elseParser(res.Remaining)
		if res.Err != nil {
			return Fail[query.Function](res.Err, input)
		}
		if res.Payload != nil {
			elseFn = res.Payload[5]
		}

		return Success(query.NewIfFunction(queryFn, ifFn, elseIfs, elseFn), res.Remaining)
	}
}

func bracketsExpressionParser(pCtx Context) Func[query.Function] {
	return bracketsExpressionParserWithQuery(queryParser(pCtx))
}

func bracketsExpressionParserWithQuery(qParser Func[query.Function]) Func[query.Function] {
	pattern := Sequence(
		strToQuery(Expect(
			charBracketOpen,
			"function",
		)),
		strToQuery(DiscardedWhitespaceNewlineComments),
		qParser,
		strToQuery(DiscardedWhitespaceNewlineComments),
		strToQuery(MustBe(Expect(charBracketClose, "closing bracket"))),
	)
	return func(input []rune) Result[query.Function] {
		if len(input) == 0 || input[0] != '(' {
			return Fail[query.Function](newStaticError(input, expectedFunction), input)
		}
		res := pattern(input)
		if res.Err != nil {
			return Fail[query.Function](res.Err, input)
		}
		return Success(res.Payload[2], res.Remaining)
	}
}

var contextNameParser = identParser(expectedCtxName)

func parseLambdaPrefix(input []rune) (string, []rune, *Error) {
	n := identRunesLen(input)
	if n == 0 {
		return "", input, newStaticError(input, expectedFunction)
	}
	rem := input[n:]
	i := 0
	for i < len(rem) && (rem[i] == ' ' || rem[i] == '\t') {
		i++
	}
	if i == 0 {
		return "", input, newStaticError(rem, expectedFunction)
	}
	rem = rem[i:]
	if len(rem) < 2 || rem[0] != '-' || rem[1] != '>' {
		return "", input, newStaticError(rem, expectedFunction)
	}
	rem = rem[2:]
	j := 0
	for j < len(rem) && (rem[j] == ' ' || rem[j] == '\t') {
		j++
	}
	if j == 0 {
		return "", input, newStaticError(rem, expectedFunction)
	}
	return string(input[:n]), rem[j:], nil
}

func lambdaExpressionParser(pCtx Context) Func[query.Function] {
	return lambdaExpressionParserWithQuery(pCtx, queryParser(pCtx))
}

func lambdaExpressionParserWithQuery(pCtx Context, qParser Func[query.Function]) Func[query.Function] {
	return func(input []rune) Result[query.Function] {
		name, rem, pErr := parseLambdaPrefix(input)
		if pErr != nil {
			return Fail[query.Function](pErr, input)
		}

		bodyParser := qParser
		if name != "_" {
			if pCtx.HasNamedContext(name) {
				return Fail[query.Function](
					NewFatalError(input, fmt.Errorf("context label `%v` would shadow a parent context", name)),
					input,
				)
			}
			if name == "root" || name == "this" {
				return Fail[query.Function](NewFatalError(input, fmt.Errorf("context label `%v` is not allowed", name)), input)
			}
			bodyParser = queryParser(pCtx.WithNamedContext(name))
		}

		queryRes := MustBe(bodyParser)(rem)
		if queryRes.Err != nil {
			return queryRes
		}

		queryFn := queryRes.Payload
		if chained, isChained := queryFn.(*query.NamedContextFunction); isChained {
			err := fmt.Errorf("it would be in poor taste to capture the same context under both '%v' and '%v'", name, chained.Name())
			return Fail[query.Function](NewFatalError(input, err), input)
		}
		return Success(query.NewNamedContextFunction(name, queryFn), queryRes.Remaining)
	}
}
