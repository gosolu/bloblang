// Copyright 2025 Redpanda Data, Inc.

package parser

import (
	"github.com/gosolu/bloblang/internal/bloblang/query"
)

var expectedArithOps = []string{"+", "-", "/", "*", "%", "&&", "||", "==", "!=", ">=", "<=", ">", "<", "|"}[:14:14]

func parseArithmeticOp(input []rune) (query.ArithmeticOperator, []rune, bool) {
	if len(input) == 0 {
		return 0, input, false
	}
	switch input[0] {
	case '+':
		return query.ArithmeticAdd, input[1:], true
	case '-':
		return query.ArithmeticSub, input[1:], true
	case '/':
		return query.ArithmeticDiv, input[1:], true
	case '*':
		return query.ArithmeticMul, input[1:], true
	case '%':
		return query.ArithmeticMod, input[1:], true
	case '&':
		if len(input) >= 2 && input[1] == '&' {
			return query.ArithmeticAnd, input[2:], true
		}
	case '|':
		if len(input) >= 2 && input[1] == '|' {
			return query.ArithmeticOr, input[2:], true
		}
		return query.ArithmeticPipe, input[1:], true
	case '=':
		if len(input) >= 2 && input[1] == '=' {
			return query.ArithmeticEq, input[2:], true
		}
	case '!':
		if len(input) >= 2 && input[1] == '=' {
			return query.ArithmeticNeq, input[2:], true
		}
	case '>':
		if len(input) >= 2 && input[1] == '=' {
			return query.ArithmeticGte, input[2:], true
		}
		return query.ArithmeticGt, input[1:], true
	case '<':
		if len(input) >= 2 && input[1] == '=' {
			return query.ArithmeticLte, input[2:], true
		}
		return query.ArithmeticLt, input[1:], true
	}
	return 0, input, false
}

func arithmeticOpParser(input []rune) Result[query.ArithmeticOperator] {
	op, rem, ok := parseArithmeticOp(input)
	if !ok {
		return Fail[query.ArithmeticOperator](newStaticError(input, expectedArithOps), input)
	}
	return Success(op, rem)
}

func parseArithmeticOperand(fnParser Func[query.Function], input []rune) (query.Function, []rune, *Error) {
	negated := false
	rem := input
	if len(rem) > 0 && rem[0] == '-' {
		negated = true
		rem = discardWhitespaceNewlineComments(rem[1:])
	}
	res := fnParser(rem)
	if res.Err != nil {
		return nil, input, res.Err
	}
	fn := res.Payload
	if negated {
		var err error
		if fn, err = query.NewArithmeticExpression(
			[]query.Function{
				query.NewLiteralFunction("", int64(0)),
				fn,
			},
			[]query.ArithmeticOperator{
				query.ArithmeticSub,
			},
		); err != nil {
			return nil, input, NewFatalError(input, err)
		}
	}
	return fn, res.Remaining, nil
}

func arithmeticParser(fnParser Func[query.Function]) Func[query.Function] {
	return func(input []rune) Result[query.Function] {
		firstFn, rem, pErr := parseArithmeticOperand(fnParser, input)
		if pErr != nil {
			return Fail[query.Function](pErr, input)
		}

		afterSpaces := discardSpacesAndTabs(rem)
		op, afterOp, ok := parseArithmeticOp(afterSpaces)
		if !ok {
			return Success(firstFn, rem)
		}

		fns := make([]query.Function, 1, 4)
		fns[0] = firstFn
		ops := make([]query.ArithmeticOperator, 0, 3)

		for {
			ops = append(ops, op)
			nextIn := discardWhitespaceNewlineComments(afterOp)
			nextFn, nextRem, nextErr := parseArithmeticOperand(fnParser, nextIn)
			if nextErr != nil {
				return Fail[query.Function](nextErr, input)
			}
			fns = append(fns, nextFn)
			rem = nextRem

			afterSpaces = discardSpacesAndTabs(rem)
			op, afterOp, ok = parseArithmeticOp(afterSpaces)
			if !ok {
				break
			}
		}

		fn, err := query.NewArithmeticExpression(fns, ops)
		if err != nil {
			return Fail[query.Function](NewFatalError(input, err), input)
		}
		return Success(fn, rem)
	}
}
