// Copyright 2025 Redpanda Data, Inc.

package parser

import (
	"errors"
	"fmt"
	"strings"

	"github.com/gosolu/bloblang/internal/gabs"

	"github.com/gosolu/bloblang/internal/bloblang/mapping"
	"github.com/gosolu/bloblang/internal/bloblang/query"
)

var (
	expectedAssignment = []string{"assignment"}[:1:1]
	expectedTargetPath = []string{"target path"}[:1:1]
	expectedFrom       = []string{"from"}[:1:1]
	expectedMap        = []string{"map"}[:1:1]
	expectedImport     = []string{"import"}[:1:1]
)

// ParseMapping parses a bloblang mapping and returns an executor to run it, or
// an error if the parsing fails.
//
// The filepath is optional and used for relative file imports and error
// messages.
func ParseMapping(pCtx Context, expr string) (*mapping.Executor, *Error) {
	in := []rune(expr)

	resDirectImport := singleRootImport(pCtx)(in)
	if resDirectImport.Err != nil && resDirectImport.Err.IsFatal() {
		return nil, resDirectImport.Err
	}
	if resDirectImport.Err == nil && len(resDirectImport.Remaining) == 0 {
		return resDirectImport.Payload, nil
	}

	resExe := parseExecutor(pCtx)(in)
	if resExe.Err != nil && resExe.Err.IsFatal() {
		return nil, resExe.Err
	}
	if resExe.Err == nil && len(resExe.Remaining) == 0 {
		return resExe.Payload, nil
	}
	resSingle := singleRootMapping(pCtx)(in)

	res := bestMatch(resExe, resSingle)
	if res.Err != nil {
		return nil, res.Err
	}
	return res.Payload, nil
}

//------------------------------------------------------------------------------

func mappingStatement(pCtx Context, enableMeta bool, maps map[string]query.Function) Func[mapping.Statement] {
	return mappingStatementWithQuery(pCtx, enableMeta, maps, queryParser(pCtx))
}

var expectedTopLevelStmt = []string{"import", "map", "assignment"}[:3:3]

func mappingStatementWithQuery(pCtx Context, enableMeta bool, maps map[string]query.Function, qParser Func[query.Function]) Func[mapping.Statement] {
	var (
		impP   Func[string]
		mapP   Func[string]
		letP   Func[mapping.Statement]
		metaP  Func[mapping.Statement]
		rootIf Func[mapping.Statement]
	)
	plainP := plainMappingStatementParserWithQuery(qParser)

	mergeErr := func(best, next *Error) *Error {
		if best == nil || len(best.Input) > len(next.Input) {
			return next
		}
		if len(best.Input) == len(next.Input) {
			best.Add(next)
		}
		return best
	}

	return func(input []rune) Result[mapping.Statement] {
		if len(input) == 0 {
			if maps != nil {
				return Fail[mapping.Statement](newStaticError(input, expectedTopLevelStmt), input)
			}
			return Fail[mapping.Statement](newStaticError(input, expectedAssignment), input)
		}

		var bestErr *Error
		c := input[0]

		if maps != nil {
			if c == 'i' && hasRunePrefix(input, "import") {
				if impP == nil {
					impP = importParser(pCtx, maps)
				}
				res := impP(input)
				if res.Err == nil || res.Err.IsFatal() {
					return ResultInto[mapping.Statement](res)
				}
				bestErr = mergeErr(bestErr, res.Err)
			}
			if c == 'm' && hasRunePrefix(input, "map") {
				if mapP == nil {
					mapP = mapParserWithQuery(pCtx, maps, qParser)
				}
				res := mapP(input)
				if res.Err == nil || res.Err.IsFatal() {
					return ResultInto[mapping.Statement](res)
				}
				bestErr = mergeErr(bestErr, res.Err)
			}
		}

		if c == 'l' && hasRunePrefix(input, "let") {
			if letP == nil {
				letP = letStatementParserWithQuery(qParser)
			}
			res := letP(input)
			if res.Err == nil || res.Err.IsFatal() {
				return res
			}
			bestErr = mergeErr(bestErr, res.Err)
		}

		if c == 'm' && hasRunePrefix(input, "meta") {
			if metaP == nil {
				metaP = metaStatementParserWithQuery(qParser, enableMeta)
			}
			res := metaP(input)
			if res.Err == nil || res.Err.IsFatal() {
				return res
			}
			bestErr = mergeErr(bestErr, res.Err)
		}

		if res := plainP(input); res.Err == nil || res.Err.IsFatal() {
			return res
		} else {
			bestErr = mergeErr(bestErr, res.Err)
		}

		if c == 'i' && hasRunePrefix(input, "if") {
			if rootIf == nil {
				rootIf = rootLevelIfExpressionParserWithQuery(pCtx, qParser)
			}
			res := rootIf(input)
			if res.Err == nil || res.Err.IsFatal() {
				return res
			}
			bestErr = mergeErr(bestErr, res.Err)
		}

		if bestErr == nil {
			if maps != nil {
				bestErr = newStaticError(input, expectedTopLevelStmt)
			} else {
				bestErr = newStaticError(input, expectedAssignment)
			}
		} else if len(bestErr.Input) == len(input) && maps != nil {
			// Match OneOf's expected list at start of statement: import, map, assignment.
			bestErr = newStaticError(input, expectedTopLevelStmt)
		}
		return Fail[mapping.Statement](bestErr, input)
	}
}

func parseExecutor(pCtx Context) Func[*mapping.Executor] {
	return func(input []rune) Result[*mapping.Executor] {
		maps := map[string]query.Function{}
		statements := []mapping.Statement{}

		qParser := queryParser(pCtx)
		statementPattern := mappingStatementWithQuery(pCtx, true, maps, qParser)

		res := statementPattern(discardWhitespaceNewlineComments(input))
		if res.Err != nil {
			res.Remaining = input
			return ResultInto[*mapping.Executor](res)
		}
		if res.Payload != nil {
			statements = append(statements, res.Payload)
		}

		for {
			if res.Remaining = discardSpacesAndTabs(res.Remaining); len(res.Remaining) == 0 {
				break
			}

			if tmpRes := NewlineAllowComment(res.Remaining); tmpRes.Err != nil {
				return Fail[*mapping.Executor](tmpRes.Err, input)
			} else {
				res.Remaining = tmpRes.Remaining
			}

			if res.Remaining = discardWhitespaceNewlineComments(res.Remaining); len(res.Remaining) == 0 {
				break
			}

			if res = statementPattern(res.Remaining); res.Err != nil {
				return Fail[*mapping.Executor](res.Err, input)
			}
			if res.Payload != nil {
				statements = append(statements, res.Payload)
			}
		}
		return Success(mapping.NewExecutor("", input, maps, statements...), res.Remaining)
	}
}

var singleRootImportPattern = TakeOnly(3, Sequence(
	DiscardedWhitespaceNewlineComments,
	Term("from"),
	SpacesAndTabs,
	QuotedString,
	DiscardedWhitespaceNewlineComments,
))

func singleRootImport(pCtx Context) Func[*mapping.Executor] {
	return func(input []rune) Result[*mapping.Executor] {
		trimmed := discardWhitespaceNewlineComments(input)
		if len(trimmed) < 4 || trimmed[0] != 'f' || trimmed[1] != 'r' || trimmed[2] != 'o' || trimmed[3] != 'm' {
			return Fail[*mapping.Executor](newStaticError(trimmed, expectedFrom), input)
		}
		res := singleRootImportPattern(input)
		if res.Err != nil {
			return Fail[*mapping.Executor](res.Err, input)
		}

		fpath := res.Payload
		contents, err := pCtx.importer.Import(fpath)
		if err != nil {
			return Fail[*mapping.Executor](NewFatalError(input, fmt.Errorf("failed to read import: %w", err)), input)
		}

		nextCtx := pCtx.WithImporterRelativeToFile(fpath)

		importContent := []rune(string(contents))
		execRes := parseExecutor(nextCtx)(importContent)
		if execRes.Err != nil {
			return Fail[*mapping.Executor](NewFatalError(input, NewImportError(fpath, importContent, execRes.Err)), input)
		}
		if len(res.Remaining) > 0 {
			return Fail[*mapping.Executor](NewFatalError(input, fmt.Errorf("unexpected content after single root import: %s", string(res.Remaining))), input)
		}
		return Success(execRes.Payload, res.Remaining)
	}
}

func singleRootMapping(pCtx Context) Func[*mapping.Executor] {
	return func(input []rune) Result[*mapping.Executor] {
		res := queryParser(pCtx)(discardWhitespaceNewlineComments(input))
		if res.Err != nil {
			return Fail[*mapping.Executor](res.Err, input)
		}

		fn := res.Payload
		assignmentRunes := input[:len(input)-len(res.Remaining)]

		// Remove all tailing whitespace and ensure no remaining input.
		testRem := discardWhitespaceNewlineComments(res.Remaining)
		if len(testRem) > 0 {
			assignmentRunes := discardWhitespaceNewlineComments(assignmentRunes)

			var assignmentStr string
			if len(assignmentRunes) > 12 {
				assignmentStr = string(assignmentRunes[:12]) + "..."
			} else {
				assignmentStr = string(assignmentRunes)
			}

			expStr := fmt.Sprintf("the mapping to end here as the beginning is shorthand for `root = %v`, but this shorthand form cannot be followed with more assignments", assignmentStr)
			return Fail[*mapping.Executor](NewError(testRem, expStr), input)
		}

		stmt := mapping.NewSingleStatement(input, mapping.NewJSONAssignment(), fn)
		return Success(mapping.NewExecutor("", input, map[string]query.Function{}, stmt), nil)
	}
}

//------------------------------------------------------------------------------

var varNameParser = identParser(expectedIdentDefault)

var importParserComb = TakeOnly(2, Sequence(
	Term("import"),
	SpacesAndTabs,
	MustBe(
		Expect(
			QuotedString,
			"filepath",
		),
	),
))

func importParser(pCtx Context, maps map[string]query.Function) Func[string] {
	return func(input []rune) Result[string] {
		if len(input) < 6 || input[0] != 'i' || input[1] != 'm' || input[2] != 'p' || input[3] != 'o' || input[4] != 'r' || input[5] != 't' {
			return Fail[string](newStaticError(input, expectedImport), input)
		}
		res := importParserComb(input)
		if res.Err != nil {
			return res
		}

		if maps == nil {
			return Fail[string](
				NewFatalError(input, errors.New("importing mappings is not allowed within this block")),
				input,
			)
		}

		fpath := res.Payload
		contents, err := pCtx.importer.Import(fpath)
		if err != nil {
			return Fail[string](NewFatalError(input, fmt.Errorf("failed to read import: %w", err)), input)
		}

		nextCtx := pCtx.WithImporterRelativeToFile(fpath)

		importContent := []rune(string(contents))
		execRes := parseExecutor(nextCtx)(importContent)
		if execRes.Err != nil {
			return Fail[string](NewFatalError(input, NewImportError(fpath, importContent, execRes.Err)), input)
		}

		exec := execRes.Payload
		if len(exec.Maps()) == 0 {
			err := fmt.Errorf("no maps to import from '%v'", fpath)
			return Fail[string](NewFatalError(input, err), input)
		}

		collisions := []string{}
		for k, v := range exec.Maps() {
			if _, exists := maps[k]; exists {
				collisions = append(collisions, k)
			} else {
				maps[k] = v
			}
		}
		if len(collisions) > 0 {
			err := fmt.Errorf("map name collisions from import '%v': %v", fpath, collisions)
			return Fail[string](NewFatalError(input, err), input)
		}

		return Success(fpath, res.Remaining)
	}
}

func mapParserWithQuery(pCtx Context, maps map[string]query.Function, qParser Func[query.Function]) Func[string] {
	p := Sequence(
		FuncAsAny(Term("map")),
		FuncAsAny(SpacesAndTabs),
		// Prevents a missing path from being captured by the next parser
		FuncAsAny(MustBe(
			Expect(
				OneOf(
					QuotedString,
					varNameParser,
				),
				"map name",
			),
		)),
		FuncAsAny(SpacesAndTabs),
		FuncAsAny(DelimitedPattern(
			Sequence(
				charSquigOpen,
				DiscardedWhitespaceNewlineComments,
			),
			// Prevent imports, maps and metadata assignments.
			mappingStatementWithQuery(pCtx, false, nil, qParser),
			Sequence(
				Discard(SpacesAndTabs),
				NewlineAllowComment,
				DiscardedWhitespaceNewlineComments,
			),
			Sequence(
				DiscardedWhitespaceNewlineComments,
				charSquigClose,
			),
		)),
	)

	return func(input []rune) Result[string] {
		if len(input) < 3 || input[0] != 'm' || input[1] != 'a' || input[2] != 'p' {
			return Fail[string](newStaticError(input, expectedMap), input)
		}
		res := p(input)
		if res.Err != nil {
			return Fail[string](res.Err, input)
		}

		if maps == nil {
			return Fail[string](
				NewFatalError(input, errors.New("defining maps is not allowed within this block")),
				input,
			)
		}

		seqSlice := res.Payload
		ident := seqSlice[2].(string)
		stmtSlice := seqSlice[4].([]mapping.Statement)

		if _, exists := maps[ident]; exists {
			return Fail[string](NewFatalError(input, fmt.Errorf("map name collision: %v", ident)), input)
		}

		maps[ident] = mapping.NewExecutor("map "+ident, input, maps, stmtSlice...)
		return Success(ident, res.Remaining)
	}
}

func letStatementParserWithQuery(qParser Func[query.Function]) Func[mapping.Statement] {
	p := Sequence(
		FuncAsAny(Expect(Term("let"), "assignment")),
		FuncAsAny(SpacesAndTabs),
		// Prevents a missing path from being captured by the next parser
		FuncAsAny(MustBe(
			Expect(
				OneOf(
					QuotedString,
					varNameParser,
				),
				"variable name",
			),
		)),
		FuncAsAny(SpacesAndTabs),
		FuncAsAny(charEquals),
		FuncAsAny(SpacesAndTabs),
		FuncAsAny(qParser),
	)

	return func(input []rune) Result[mapping.Statement] {
		if len(input) < 3 || input[0] != 'l' || input[1] != 'e' || input[2] != 't' {
			return Fail[mapping.Statement](newStaticError(input, expectedAssignment), input)
		}
		res := p(input)
		if res.Err != nil {
			return Fail[mapping.Statement](res.Err, input)
		}
		return Success[mapping.Statement](mapping.NewSingleStatement(
			input,
			mapping.NewVarAssignment(res.Payload[2].(string)),
			res.Payload[6].(query.Function),
		), res.Remaining)
	}
}

var nameLiteralParser = identParser(expectedIdentDefault)

func metaStatementParserWithQuery(qParser Func[query.Function], enabled bool) Func[mapping.Statement] {
	p := Sequence(
		FuncAsAny(Expect(Term("meta"), "assignment")),
		FuncAsAny(SpacesAndTabs),
		FuncAsAny(OptionalPtr(OneOf(
			QuotedString,
			nameLiteralParser,
		))),
		// TODO: Break out root assignment so we can make this mandatory
		FuncAsAny(Optional(SpacesAndTabs)),
		FuncAsAny(charEquals),
		FuncAsAny(SpacesAndTabs),
		FuncAsAny(qParser),
	)

	return func(input []rune) Result[mapping.Statement] {
		if len(input) < 4 || input[0] != 'm' || input[1] != 'e' || input[2] != 't' || input[3] != 'a' {
			return Fail[mapping.Statement](newStaticError(input, expectedAssignment), input)
		}
		res := p(input)
		if res.Err != nil {
			return Fail[mapping.Statement](res.Err, input)
		}
		if !enabled {
			return Fail[mapping.Statement](
				NewFatalError(input, errors.New("setting meta fields is not allowed within this block")),
				input,
			)
		}
		resSlice := res.Payload

		return Success[mapping.Statement](mapping.NewSingleStatement(
			input,
			mapping.NewMetaAssignment(resSlice[2].(*string)),
			resSlice[6].(query.Function),
		), res.Remaining)
	}
}

var pathLiteralSegmentParser = identParser(expectedIdentDefault)

func quotedPathLiteralSegmentParser(input []rune) Result[string] {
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

func pathParser(input []rune) Result[[]string] {
	n := identRunesLen(input)
	if n == 0 {
		return Fail[[]string](newStaticError(input, expectedAssignment), input)
	}
	first := string(input[:n])
	rem := input[n:]

	if len(rem) == 0 || rem[0] != '.' {
		return Success([]string{first}, rem)
	}

	// Parse optional `.segment(.segment)*`. If a non-fatal error occurs right
	// after the leading `.`, backtrack to before `.` (matching Optional).
	afterDot := rem[1:]
	var segs []string
	var firstSeg string
	var nextRem []rune

	if len(afterDot) > 0 && afterDot[0] == '"' {
		qRes := quotedPathLiteralSegmentParser(afterDot)
		if qRes.Err != nil {
			if qRes.Err.IsFatal() {
				return Fail[[]string](qRes.Err, input)
			}
			return Success([]string{first}, rem)
		}
		firstSeg = qRes.Payload
		nextRem = qRes.Remaining
	} else if idLen := identRunesLen(afterDot); idLen > 0 {
		firstSeg = string(afterDot[:idLen])
		nextRem = afterDot[idLen:]
	} else {
		return Success([]string{first}, rem)
	}

	segs = make([]string, 0, 4)
	segs = append(segs, first)
	if strings.ContainsAny(firstSeg, ".~") {
		segs = append(segs, gabs.DotPathToSlice(firstSeg)...)
	} else {
		segs = append(segs, firstSeg)
	}
	rem = nextRem

	for len(rem) > 0 && rem[0] == '.' {
		after := rem[1:]
		var seg string
		if len(after) > 0 && after[0] == '"' {
			qRes := quotedPathLiteralSegmentParser(after)
			if qRes.Err != nil {
				if qRes.Err.IsFatal() {
					return Fail[[]string](qRes.Err, input)
				}
				return Success([]string{first}, input[n:])
			}
			seg = qRes.Payload
			rem = qRes.Remaining
		} else if idLen := identRunesLen(after); idLen > 0 {
			seg = string(after[:idLen])
			rem = after[idLen:]
		} else {
			return Success([]string{first}, input[n:])
		}
		if strings.ContainsAny(seg, ".~") {
			segs = append(segs, gabs.DotPathToSlice(seg)...)
		} else {
			segs = append(segs, seg)
		}
	}

	return Success(segs, rem)
}

var expectedEquals = []string{"="}[:1:1]

func plainMappingStatementParserWithQuery(qParser Func[query.Function]) Func[mapping.Statement] {
	return func(input []rune) Result[mapping.Statement] {
		pathRes := pathParser(input)
		if pathRes.Err != nil {
			return Fail[mapping.Statement](pathRes.Err, input)
		}
		rem := pathRes.Remaining
		sp1 := discardSpacesAndTabs(rem)
		if len(sp1) == len(rem) {
			return Fail[mapping.Statement](newStaticError(rem, expectedWhitespace), input)
		}
		if len(sp1) == 0 || sp1[0] != '=' {
			return Fail[mapping.Statement](newStaticError(sp1, expectedEquals), input)
		}
		afterEq := sp1[1:]
		sp2 := discardSpacesAndTabs(afterEq)
		if len(sp2) == len(afterEq) {
			return Fail[mapping.Statement](newStaticError(afterEq, expectedWhitespace), input)
		}
		qRes := qParser(sp2)
		if qRes.Err != nil {
			return Fail[mapping.Statement](qRes.Err, input)
		}

		path := pathRes.Payload
		// TODO V5: Enforce root here
		if len(path) > 0 && path[0] == "root" {
			path = path[1:]
		}

		return Success[mapping.Statement](mapping.NewSingleStatement(
			input,
			mapping.NewJSONAssignment(path...),
			qRes.Payload,
		), qRes.Remaining)
	}
}
