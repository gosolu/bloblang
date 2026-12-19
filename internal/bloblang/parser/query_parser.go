// Copyright 2025 Redpanda Data, Inc.

package parser

import (
	"github.com/gosolu/bloblang/internal/bloblang/query"
)

var expectedQuery = []string{"query"}[:1:1]

func hasRunePrefix(input []rune, s string) bool {
	if len(input) < len(s) {
		return false
	}
	for i := 0; i < len(s); i++ {
		if input[i] != rune(s[i]) {
			return false
		}
	}
	return true
}

func hasLambdaArrow(input []rune, identLen int) bool {
	rem := input[identLen:]
	i := 0
	for i < len(rem) && (rem[i] == ' ' || rem[i] == '\t') {
		i++
	}
	if i == 0 || i+2 >= len(rem) {
		return false
	}
	if rem[i] != '-' || rem[i+1] != '>' {
		return false
	}
	return rem[i+2] == ' ' || rem[i+2] == '\t'
}

func queryParser(pCtx Context) Func[query.Function] {
	var qParser Func[query.Function]
	lazyQuery := func(input []rune) Result[query.Function] {
		return qParser(input)
	}

	// Sub-parsers are constructed lazily on first use so simple queries and
	// lambda bodies don't pay to construct unused combinator trees.
	var (
		matchP    Func[query.Function]
		ifP       Func[query.Function]
		lambdaP   Func[query.Function]
		bracketsP Func[query.Function]
		dynArrP   Func[any]
		dynObjP   Func[any]
		funcP     Func[query.Function]
	)

	fieldRootP := fieldReferenceRootParser(pCtx)

	primaryParser := func(input []rune) Result[query.Function] {
		if len(input) == 0 {
			return Fail[query.Function](newStaticError(input, expectedQuery), input)
		}

		c := input[0]
		switch {
		case c == '$':
			res := variableReferenceParser(input)
			if res.Err != nil && !res.Err.IsFatal() {
				res.Err.Expected = expectedQuery
			}
			return res

		case c == '@':
			res := metadataReferenceParser(input)
			if res.Err != nil && !res.Err.IsFatal() {
				res.Err.Expected = expectedQuery
			}
			return res

		case c == '(':
			if bracketsP == nil {
				bracketsP = bracketsExpressionParserWithQuery(lazyQuery)
			}
			res := bracketsP(input)
			if res.Err != nil && !res.Err.IsFatal() {
				res.Err.Expected = expectedQuery
			}
			return res

		case c == '[':
			if dynArrP == nil {
				dynArrP = dynamicArrayParserWithQuery(lazyQuery)
			}
			res := dynArrP(input)
			if res.Err != nil {
				if !res.Err.IsFatal() {
					res.Err.Expected = expectedQuery
				}
				return Fail[query.Function](res.Err, input)
			}
			if f, ok := res.Payload.(query.Function); ok {
				return Success(f, res.Remaining)
			}
			return Success[query.Function](query.NewLiteralFunction("", res.Payload), res.Remaining)

		case c == '{':
			if dynObjP == nil {
				dynObjP = dynamicObjectParserWithQuery(lazyQuery)
			}
			res := dynObjP(input)
			if res.Err != nil {
				if !res.Err.IsFatal() {
					res.Err.Expected = expectedQuery
				}
				return Fail[query.Function](res.Err, input)
			}
			if f, ok := res.Payload.(query.Function); ok {
				return Success(f, res.Remaining)
			}
			return Success[query.Function](query.NewLiteralFunction("", res.Payload), res.Remaining)

		case c == '"':
			if len(input) >= 3 && input[1] == '"' && input[2] == '"' {
				res := TripleQuoteString(input)
				if res.Err == nil {
					return Success[query.Function](query.NewLiteralFunction("", res.Payload), res.Remaining)
				}
				if res.Err.IsFatal() {
					return Fail[query.Function](res.Err, input)
				}
			}
			res := QuotedString(input)
			if res.Err != nil {
				if !res.Err.IsFatal() {
					res.Err.Expected = expectedQuery
				}
				return Fail[query.Function](res.Err, input)
			}
			return Success[query.Function](query.NewLiteralFunction("", res.Payload), res.Remaining)

		case c == '-' || (c >= '0' && c <= '9'):
			if c != '-' {
				if idLen := identRunesLen(input); idLen > 0 && hasLambdaArrow(input, idLen) {
					if lambdaP == nil {
						lambdaP = lambdaExpressionParserWithQuery(pCtx, lazyQuery)
					}
					res := lambdaP(input)
					if res.Err == nil || res.Err.IsFatal() {
						return res
					}
				}
			}
			res := Number(input)
			if res.Err != nil {
				if !res.Err.IsFatal() {
					res.Err.Expected = expectedQuery
				}
				return Fail[query.Function](res.Err, input)
			}
			return Success[query.Function](query.NewLiteralFunction("", res.Payload), res.Remaining)

		case (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_':
			if c == 'm' && hasRunePrefix(input, "match") {
				if matchP == nil {
					matchP = matchExpressionParserWithQuery(lazyQuery)
				}
				res := matchP(input)
				if res.Err == nil || res.Err.IsFatal() {
					return res
				}
			}
			if c == 'i' && hasRunePrefix(input, "if") {
				if ifP == nil {
					ifP = ifExpressionParserWithQuery(lazyQuery)
				}
				res := ifP(input)
				if res.Err == nil || res.Err.IsFatal() {
					return res
				}
			}
			idLen := identRunesLen(input)
			if hasLambdaArrow(input, idLen) {
				if lambdaP == nil {
					lambdaP = lambdaExpressionParserWithQuery(pCtx, lazyQuery)
				}
				res := lambdaP(input)
				if res.Err == nil || res.Err.IsFatal() {
					return res
				}
			}
			if c == 't' && hasRunePrefix(input, "true") {
				return Success[query.Function](query.NewLiteralFunction("", true), input[4:])
			}
			if c == 'f' && hasRunePrefix(input, "false") {
				return Success[query.Function](query.NewLiteralFunction("", false), input[5:])
			}
			if c == 'n' && hasRunePrefix(input, "null") {
				return Success[query.Function](query.NewLiteralFunction("", nil), input[4:])
			}
			// Check snake_case followed by '(' for function calls.
			sn := 0
			for sn < len(input) {
				r := input[sn]
				if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' {
					sn++
					continue
				}
				break
			}
			if sn > 0 && sn < len(input) && input[sn] == '(' {
				if funcP == nil {
					funcP = functionParserWithQuery(pCtx, lazyQuery)
				}
				res := funcP(input)
				if res.Err == nil || res.Err.IsFatal() {
					return res
				}
			}
			return fieldRootP(input)

		default:
			return Fail[query.Function](newStaticError(input, expectedQuery), input)
		}
	}

	rootParser := parseWithTailsWithQuery(primaryParser, pCtx, lazyQuery)
	arith := arithmeticParser(rootParser)
	qParser = func(input []rune) Result[query.Function] {
		return arith(discardSpacesAndTabs(input))
	}
	return qParser
}

func tryParseQuery(expr string) (query.Function, *Error) {
	res := queryParser(Context{
		Functions: query.AllFunctions,
		Methods:   query.AllMethods,
	})([]rune(expr))
	if res.Err != nil {
		return nil, res.Err
	}
	return res.Payload, nil
}
