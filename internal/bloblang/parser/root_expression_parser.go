// Copyright 2025 Redpanda Data, Inc.

package parser

import (
	"github.com/gosolu/bloblang/internal/bloblang/mapping"
	"github.com/gosolu/bloblang/internal/bloblang/query"
)

func rootLevelIfExpressionParser(pCtx Context) Func[mapping.Statement] {
	return rootLevelIfExpressionParserWithQuery(pCtx, queryParser(pCtx))
}

func rootLevelIfExpressionParserWithQuery(pCtx Context, qParser Func[query.Function]) Func[mapping.Statement] {
	var bodyStmtParser Func[mapping.Statement]
	getBodyStmt := func(input []rune) Result[mapping.Statement] {
		if bodyStmtParser == nil {
			bodyStmtParser = mappingStatementWithQuery(pCtx, true, nil, qParser)
		}
		return bodyStmtParser(input)
	}

	blockParser := DelimitedPattern(
		Sequence(
			charSquigOpen,
			DiscardedWhitespaceNewlineComments,
		),
		getBodyStmt,
		Sequence(
			Discard(SpacesAndTabs),
			NewlineAllowComment,
			DiscardedWhitespaceNewlineComments,
		),
		Sequence(
			DiscardedWhitespaceNewlineComments,
			charSquigClose,
		),
	)

	ifParser := Sequence(
		FuncAsAny(Expect(Term("if"), "assignment")),
		FuncAsAny(SpacesAndTabs),
		FuncAsAny(MustBe(qParser)),
		FuncAsAny(DiscardedWhitespaceNewlineComments),
		FuncAsAny(blockParser),
	)

	elseIfParser := Optional(Sequence(
		FuncAsAny(DiscardedWhitespaceNewlineComments),
		FuncAsAny(Term("else if")),
		FuncAsAny(SpacesAndTabs),
		FuncAsAny(MustBe(qParser)),
		FuncAsAny(DiscardedWhitespaceNewlineComments),
		FuncAsAny(blockParser),
	))

	elseParser := Optional(Sequence(
		FuncAsAny(DiscardedWhitespaceNewlineComments),
		FuncAsAny(Term("else")),
		FuncAsAny(DiscardedWhitespaceNewlineComments),
		FuncAsAny(blockParser),
	))

	return func(input []rune) Result[mapping.Statement] {
		if len(input) < 2 || input[0] != 'i' || input[1] != 'f' {
			return Fail[mapping.Statement](newStaticError(input, expectedAssignment), input)
		}

		res := ifParser(input)
		if res.Err != nil {
			return Fail[mapping.Statement](res.Err, input)
		}

		seqSlice := res.Payload
		stmt := mapping.NewRootLevelIfStatement(input)
		stmt.Add(seqSlice[2].(query.Function), seqSlice[4].([]mapping.Statement)...)

		for {
			res = elseIfParser(res.Remaining)
			if res.Err != nil {
				return Fail[mapping.Statement](res.Err, input)
			}
			if res.Payload == nil {
				break
			}
			seqSlice = res.Payload
			stmt.Add(seqSlice[3].(query.Function), seqSlice[5].([]mapping.Statement)...)
		}

		res = elseParser(res.Remaining)
		if res.Err != nil {
			return Fail[mapping.Statement](res.Err, input)
		}
		if seqSlice = res.Payload; seqSlice != nil {
			stmt.Add(nil, seqSlice[3].([]mapping.Statement)...)
		}
		return Success[mapping.Statement](stmt, res.Remaining)
	}
}
