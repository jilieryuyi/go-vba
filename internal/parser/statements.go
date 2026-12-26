package parser

import (
	"strconv"
	"strings"

	"github.com/jilieryuyi/go-vba/internal/ast"
	"github.com/jilieryuyi/go-vba/internal/source"
	"github.com/jilieryuyi/go-vba/internal/token"
)

// ParseStatements parses a sequence of VBA statements up to EOF. Newlines and
// colons are statement separators; comments are ignored by the parser.
func (p *Parser) ParseStatements() ([]ast.Statement, []source.Diagnostic) {
	statements := p.parseStatementList(nil)
	for _, extra := range p.pendingNext {
		p.errorAt(extra, diagPAR123, "Next clause has more counters than enclosing For loops")
	}
	p.pendingNext = nil
	return statements, append([]source.Diagnostic(nil), p.diagnostics...)
}

func (p *Parser) applyCurrentErlLine(statement ast.Statement) {
	if lineNode, ok := statement.(ast.ErlLineNode); ok {
		lineNode.SetErlLine(p.currentErlLine)
	}
}

func (p *Parser) parseStatementList(stop map[string]bool) []ast.Statement {
	previousErlLine := p.currentErlLine
	defer func() { p.currentErlLine = previousErlLine }()
	var statements []ast.Statement
	p.skipSeparators()
	for p.peek().Kind != token.EOF {
		if stop != nil && len(p.pendingNext) > 0 {
			break
		}
		if stop != nil && (stop[strings.ToLower(p.peek().Lexeme)] || p.isBlockTerminator()) {
			break
		}
		before := p.current
		stmt := p.parseStatement()
		if stmt != nil {
			if label, ok := stmt.(*ast.LabelStatement); ok && label != nil && label.NumericLine {
				if number, parseErr := strconv.ParseInt(label.Name, 10, 32); parseErr == nil && number > 0 {
					p.currentErlLine = int32(number)
				} else {
					p.currentErlLine = 0
				}
			}
			p.applyCurrentErlLine(stmt)
			statements = append(statements, stmt)
		} else if !p.atStatementBoundary(stop) {
			// A failed statement may have consumed only its prefix. Discard the
			// remaining tokens on that physical statement so they cannot be
			// reinterpreted as unrelated statements.
			p.synchronizeStatement()
		}
		if p.current == before {
			p.errorAt(p.peek(), diagPAR101, "unable to make progress while parsing statement")
			p.advance()
		}
		p.skipSeparators()
	}
	return statements
}

func (p *Parser) parseStatement() ast.Statement {
	t := p.peek()
	if strings.EqualFold(t.Lexeme, "lset") {
		return p.parseLSetStatement()
	}
	if strings.EqualFold(t.Lexeme, "rset") {
		return p.parseRSetStatement()
	}
	if strings.EqualFold(t.Lexeme, "randomize") {
		return p.parseRandomizeStatement()
	}
	// A leading dot is only valid inside a With block. Consume the entire
	// malformed statement so its member name cannot be misread as a new
	// standalone assignment (for example, ".Name = value").
	if t.Kind == token.Dot && p.withDepth == 0 {
		p.errorAt(t, diagPAR141, "leading-dot member reference is only valid inside With")
		p.synchronizeStatement()
		return nil
	}
	if t.Kind == token.Comment {
		p.advance()
		return nil
	}
	if t.Kind == token.Identifier || t.Kind == token.IntegerLiteral {
		next := p.peekN(1)
		isNumericLine := t.Kind == token.IntegerLiteral &&
			(next.Kind == token.Colon || next.Kind == token.Identifier ||
				next.Kind == token.Keyword || next.Kind == token.Dot ||
				next.Kind == token.Newline || next.Kind == token.EOF || next.Kind == token.Comment)
		if next.Kind == token.Colon || isNumericLine {
			p.advance()
			if t.Kind == token.IntegerLiteral {
				lineNumber, err := strconv.ParseUint(t.Lexeme, 10, 32)
				if err != nil || lineNumber > 2147483647 {
					p.errorAt(t, diagPAR252, "numeric statement label must be in the range 0 through 2147483647")
					// A rejected numeric label invalidates its entire physical
					// statement. Consume an optional label colon and discard the
					// statement body so it cannot be reparsed as an unlabeled line.
					if p.peek().Kind == token.Colon {
						p.advance()
					}
					// Unlike ordinary syntax recovery, an invalid numeric
					// line label invalidates everything through the physical
					// newline, including any colon-separated statements.
					for p.peek().Kind != token.Newline && p.peek().Kind != token.EOF {
						p.advance()
					}
					return nil
				}
			}
			end := t.Span.End
			if next.Kind == token.Colon {
				end = p.advance().Span.End
			}
			return &ast.LabelStatement{
				NodeBase:    ast.NodeBase{Span: source.Span{Start: t.Span.Start, End: end}},
				Name:        t.Lexeme,
				NumericLine: t.Kind == token.IntegerLiteral,
			}
		}
	}
	if strings.EqualFold(t.Lexeme, "open") {
		return p.parseOpenFileStatement()
	}
	if strings.EqualFold(t.Lexeme, "name") && p.peekN(1).Kind != token.Equal {
		// Name is also a valid Property Get result/variable identifier. Prefer
		// ordinary assignment parsing for "Name = value"; the file-rename
		// statement begins with a pathname expression followed by As.
		return p.parseRenameFileStatement()
	}
	if strings.EqualFold(t.Lexeme, "close") {
		return p.parseCloseFileStatement()
	}
	if strings.EqualFold(t.Lexeme, "reset") {
		return p.parseResetFileStatement()
	}
	if strings.EqualFold(t.Lexeme, "width") {
		return p.parseWidthFileStatement()
	}
	if strings.EqualFold(t.Lexeme, "print") && p.peekN(1).Kind == token.Hash {
		return p.parsePrintFileStatement()
	}
	if strings.EqualFold(t.Lexeme, "line") && strings.EqualFold(p.peekN(1).Lexeme, "input") {
		return p.parseLineInputFileStatement()
	}
	if strings.EqualFold(t.Lexeme, "write") && p.peekN(1).Kind == token.Hash {
		return p.parseWriteFileStatement()
	}
	if strings.EqualFold(t.Lexeme, "input") && p.peekN(1).Kind == token.Hash {
		return p.parseInputFileStatement()
	}
	// MS-VBAL file-number operands may be marked with # or unmarked for
	// Open/Close/Get/Put/Seek. These statement keywords are unambiguous,
	// so dispatch independently of the optional marker.
	if strings.EqualFold(t.Lexeme, "get") {
		return p.parseGetFileStatement()
	}
	if strings.EqualFold(t.Lexeme, "put") {
		return p.parsePutFileStatement()
	}
	if strings.EqualFold(t.Lexeme, "seek") {
		return p.parseSeekFileStatement()
	}
	if strings.EqualFold(t.Lexeme, "lock") {
		return p.parseLockUnlockFileStatement(true)
	}
	if strings.EqualFold(t.Lexeme, "unlock") {
		return p.parseLockUnlockFileStatement(false)
	}
	if t.Kind == token.Keyword {
		switch strings.ToLower(t.Lexeme) {
		case "dim", "static", "const":
			return p.parseLocalDeclarationStatement()
		case "if":
			return p.parseIfStatement()
		case "for":
			return p.parseForStatement()
		case "do":
			return p.parseDoStatement()
		case "while":
			return p.parseWhileStatement()
		case "select":
			return p.parseSelectStatement()
		case "with":
			return p.parseWithStatement()
		case "let", "set":
			return p.parseAssignmentStatement()
		case "call":
			return p.parseCallStatement()
		case "error":
			return p.parseErrorStatement()
		case "on":
			return p.parseOnErrorStatement()
		case "resume":
			return p.parseResumeStatement()
		case "goto":
			return p.parseGoToStatement()
		case "gosub":
			return p.parseGoSubStatement()
		case "return":
			return p.parseReturnStatement()
		case "raiseevent":
			return p.parseRaiseEventStatement()
		case "redim":
			return p.parseReDimStatement()
		case "erase":
			return p.parseEraseStatement()
		case "exit":
			return p.parseExitStatement()
		}
	}
	return p.parseSimpleStatement()
}

// parseLocalDeclarationStatement parses procedure-local Dim, Static, and Const
// declarations and preserves them as statement nodes in the procedure body.

func (p *Parser) parseOpenFileStatement() ast.Statement {
	start := p.advance()
	path := p.parse(0)
	if path == nil {
		p.errorAt(p.peek(), diagPAR102, "expected path expression after Open")
		return nil
	}
	// MS-VBAL permits the entire mode-clause to be omitted. In that case
	// Open behaves as Random with the standard 128-byte record length.
	mode := ast.VBAFileRandom
	if p.matchKeyword("for") {
		modeToken := p.peek()
		switch strings.ToLower(modeToken.Lexeme) {
		case "input":
			mode = ast.VBAFileInput
		case "output":
			mode = ast.VBAFileOutput
		case "append":
			mode = ast.VBAFileAppend
		case "binary":
			mode = ast.VBAFileBinary
		case "random":
			mode = ast.VBAFileRandom
		default:
			p.errorAt(modeToken, diagPAR102, "expected Input, Output, Append, Binary, or Random file mode")
			return nil
		}
		p.advance()
	}

	access := ast.VBAFileReadWrite
	switch mode {
	case ast.VBAFileInput:
		access = ast.VBAFileRead
	case ast.VBAFileOutput:
		access = ast.VBAFileWrite
	}
	if p.matchWord("access") {
		switch strings.ToLower(p.peek().Lexeme) {
		case "read":
			p.advance()
			if p.matchWord("write") {
				access = ast.VBAFileReadWrite
			} else {
				access = ast.VBAFileRead
			}
		case "write":
			p.advance()
			access = ast.VBAFileWrite
		default:
			p.errorAt(p.peek(), diagPAR102, "expected Read, Write, or Read Write after Access")
			return nil
		}
	}
	lockMode := ast.VBAFileShared
	lockSpecified := false
	if p.matchWord("shared") {
		lockSpecified = true
		lockMode = ast.VBAFileShared
	} else if p.matchWord("lock") {
		lockSpecified = true
		switch strings.ToLower(p.peek().Lexeme) {
		case "read":
			p.advance()
			if p.matchWord("write") {
				lockMode = ast.VBAFileLockReadWrite
			} else {
				lockMode = ast.VBAFileLockRead
			}
		case "write":
			p.advance()
			lockMode = ast.VBAFileLockWrite
		case "shared":
			p.advance()
			lockMode = ast.VBAFileShared
		default:
			p.errorAt(p.peek(), diagPAR102, "expected Read, Write, Read Write, or Shared after Lock")
			return nil
		}
	}
	if !p.matchWord("as") {
		p.errorAt(p.peek(), diagPAR102, "expected As file-number after Open mode/access/lock")
		return nil
	}
	// The MS-VBAL file-number grammar accepts both marked and unmarked
	// operands: "As #1" and "As 1" are equivalent.
	if p.peek().Kind == token.Hash {
		p.advance()
	}
	number := p.parse(0)
	if number == nil {
		p.errorAt(p.peek(), diagPAR102, "expected file number after As")
		return nil
	}
	var recordLength ast.Expression
	if p.matchWord("len") {
		if p.peek().Kind != token.Equal {
			p.errorAt(p.peek(), diagPAR102, "expected '=' after Len in Open statement")
			return nil
		}
		p.advance()
		recordLength = p.parse(0)
		if recordLength == nil {
			p.errorAt(p.peek(), diagPAR102, "expected record length after Len =")
			return nil
		}
	}
	end := number.GetSpan().End
	if recordLength != nil {
		end = recordLength.GetSpan().End
	}
	return &ast.OpenFileStatement{
		NodeBase:      ast.NodeBase{Span: source.Span{Start: start.Span.Start, End: end}},
		Path:          path,
		Mode:          mode,
		Access:        access,
		Lock:          lockMode,
		LockSpecified: lockSpecified,
		FileNumber:    number,
		RecordLength:  recordLength,
	}
}

func (p *Parser) parseWidthFileStatement() ast.Statement {
	start := p.advance()
	if p.peek().Kind != token.Hash {
		p.errorAt(p.peek(), diagPAR102, "expected #file-number after Width")
		return nil
	}
	p.advance() // #
	number := p.parse(0)
	if number == nil || p.peek().Kind != token.Comma {
		p.errorAt(p.peek(), diagPAR102, "expected marked file number followed by comma in Width #")
		return nil
	}
	p.advance()
	lineWidth := p.parse(0)
	if lineWidth == nil {
		p.errorAt(p.peek(), diagPAR102, "expected line width after Width # file number")
		return nil
	}
	return &ast.WidthFileStatement{
		NodeBase: ast.NodeBase{Span: source.Span{Start: start.Span.Start, End: lineWidth.GetSpan().End}},
		FileNumber: number,
		LineWidth: lineWidth,
	}
}

func (p *Parser) parseResetFileStatement() ast.Statement {
	start := p.advance()
	if p.peek().Kind != token.Newline && p.peek().Kind != token.Colon &&
		p.peek().Kind != token.EOF && p.peek().Kind != token.Comment {
		p.errorAt(p.peek(), diagPAR102, "Reset does not accept operands")
		return nil
	}
	return &ast.ResetFileStatement{
		NodeBase: ast.NodeBase{Span: start.Span},
	}
}

func (p *Parser) parseCloseFileStatement() ast.Statement {
	start := p.advance()
	statement := &ast.CloseFileStatement{All: true}
	if p.peek().Kind == token.Newline || p.peek().Kind == token.Colon || p.peek().Kind == token.EOF || p.peek().Kind == token.Comment {
		statement.Span = source.Span{Start: start.Span.Start, End: start.Span.End}
		return statement
	}
	statement.All = false
	for {
		// Close's file-number-list uses the same optional marker syntax as
		// the MS-VBAL file-number production: #1 and 1 are both valid.
		if p.peek().Kind == token.Hash {
			p.advance()
		}
		number := p.parse(0)
		if number == nil {
			p.errorAt(p.peek(), diagPAR102, "expected file number after Close")
			return nil
		}
		statement.FileNumbers = append(statement.FileNumbers, number)
		if p.peek().Kind != token.Comma {
			break
		}
		p.advance()
	}
	statement.Span = source.Span{Start: start.Span.Start, End: statement.FileNumbers[len(statement.FileNumbers)-1].GetSpan().End}
	return statement
}

func (p *Parser) parsePrintFileStatement() ast.Statement {
	start := p.advance()
	p.advance() // #
	number := p.parse(0)
	if number == nil {
		p.errorAt(p.peek(), diagPAR102, "expected file number after Print #")
		return nil
	}
	if p.peek().Kind != token.Comma {
		p.errorAt(p.peek(), diagPAR102, "expected comma after Print file number")
		return nil
	}
	p.advance()
	stmt := &ast.PrintFileStatement{FileNumber: number}
	for p.peek().Kind != token.Newline && p.peek().Kind != token.Colon &&
		p.peek().Kind != token.EOF && p.peek().Kind != token.Comment {
		if p.peek().Kind == token.Comma || p.peek().Kind == token.Semicolon {
			sep := p.advance()
			stmt.Items = append(stmt.Items, &ast.PrintFileItem{Separator: sep.Kind, NodeBase: ast.NodeBase{Span: sep.Span}})
			stmt.TrailingSeparator = sep.Kind
			continue
		}
		expr := p.parse(0)
		if expr == nil {
			p.errorAt(p.peek(), diagPAR102, "expected expression in Print file output list")
			return nil
		}
		item := &ast.PrintFileItem{Expression: expr, NodeBase: ast.NodeBase{Span: expr.GetSpan()}}
		if p.peek().Kind == token.Comma || p.peek().Kind == token.Semicolon {
			sep := p.advance()
			item.Separator = sep.Kind
			stmt.TrailingSeparator = sep.Kind
		} else {
			stmt.TrailingSeparator = token.Illegal
		}
		stmt.Items = append(stmt.Items, item)
		if item.Separator == token.Illegal {
			break
		}
	}
	end := number.GetSpan().End
	if len(stmt.Items) > 0 {
		end = stmt.Items[len(stmt.Items)-1].GetSpan().End
	}
	stmt.NodeBase = ast.NodeBase{Span: source.Span{Start: start.Span.Start, End: end}}
	return stmt
}

func (p *Parser) parseWriteFileStatement() ast.Statement {
	start := p.advance()
	p.advance() // #
	number := p.parse(0)
	if number == nil || p.peek().Kind != token.Comma {
		p.errorAt(p.peek(), diagPAR102, "expected file number followed by comma in Write #")
		return nil
	}
	comma := p.advance()
	stmt := &ast.WriteFileStatement{FileNumber: number}
	if p.peek().Kind == token.Newline || p.peek().Kind == token.EOF ||
		p.peek().Kind == token.Colon || p.peek().Kind == token.Comment {
		// Write # with an empty output list writes an empty record. Keep the
		// required comma, but do not require a value after it.
		stmt.NodeBase = ast.NodeBase{Span: source.Span{Start: start.Span.Start, End: comma.Span.End}}
		return stmt
	}
	for {
		value := p.parse(0)
		if value == nil {
			p.errorAt(p.peek(), diagPAR102, "expected value in Write # field list")
			return nil
		}
		stmt.Values = append(stmt.Values, value)
		if p.peek().Kind != token.Comma {
			break
		}
		p.advance()
		if p.peek().Kind == token.Newline || p.peek().Kind == token.EOF ||
			p.peek().Kind == token.Colon || p.peek().Kind == token.Comment {
			p.errorAt(p.peek(), diagPAR102, "expected value after comma in Write # field list")
			return nil
		}
	}
	end := stmt.Values[len(stmt.Values)-1].GetSpan().End
	stmt.NodeBase = ast.NodeBase{Span: source.Span{Start: start.Span.Start, End: end}}
	return stmt
}

func (p *Parser) parseInputFileStatement() ast.Statement {
	start := p.advance()
	p.advance() // #
	number := p.parse(0)
	if number == nil || p.peek().Kind != token.Comma {
		p.errorAt(p.peek(), diagPAR102, "expected file number followed by comma in Input #")
		return nil
	}
	p.advance()
	stmt := &ast.InputFileStatement{FileNumber: number}
	for {
		target := p.parse(0)
		if target == nil {
			p.errorAt(p.peek(), diagPAR102, "expected target in Input # field list")
			return nil
		}
		stmt.Targets = append(stmt.Targets, target)
		if p.peek().Kind != token.Comma {
			break
		}
		p.advance()
		if p.peek().Kind == token.Newline || p.peek().Kind == token.EOF ||
			p.peek().Kind == token.Colon || p.peek().Kind == token.Comment {
			p.errorAt(p.peek(), diagPAR102, "expected target after comma in Input # field list")
			return nil
		}
	}
	end := stmt.Targets[len(stmt.Targets)-1].GetSpan().End
	stmt.NodeBase = ast.NodeBase{Span: source.Span{Start: start.Span.Start, End: end}}
	return stmt
}

func (p *Parser) parseLineInputFileStatement() ast.Statement {
	start := p.advance()
	p.advance() // Input
	if p.peek().Kind != token.Hash {
		p.errorAt(p.peek(), diagPAR102, "expected #file-number after Line Input")
		return nil
	}
	p.advance()
	number := p.parse(0)
	if number == nil || p.peek().Kind != token.Comma {
		p.errorAt(p.peek(), diagPAR102, "expected file number and target separated by comma")
		return nil
	}
	p.advance()
	target := p.parse(0)
	if target == nil {
		p.errorAt(p.peek(), diagPAR102, "expected assignment target after Line Input file number")
		return nil
	}
	return &ast.LineInputFileStatement{
		NodeBase:   ast.NodeBase{Span: source.Span{Start: start.Span.Start, End: target.GetSpan().End}},
		FileNumber: number,
		Target:     target,
	}
}

func (p *Parser) parseGetFileStatement() ast.Statement {
	start := p.advance()
	if p.peek().Kind == token.Hash {
		p.advance()
	}
	number := p.parse(0)
	if number == nil || p.peek().Kind != token.Comma {
		p.errorAt(p.peek(), diagPAR102, "expected file number and comma in Get #")
		return nil
	}
	p.advance()
	stmt := &ast.GetFileStatement{FileNumber: number}
	if p.peek().Kind == token.Comma {
		p.advance() // omitted record number
	} else {
		first := p.parse(0)
		if first == nil {
			p.errorAt(p.peek(), diagPAR102, "expected record number or target in Get #")
			return nil
		}
		if p.peek().Kind == token.Comma {
			stmt.RecordNumber = first
			p.advance()
		} else {
			stmt.Target = first
			stmt.NodeBase = ast.NodeBase{Span: source.Span{Start: start.Span.Start, End: first.GetSpan().End}}
			return stmt
		}
	}
	target := p.parse(0)
	if target == nil {
		p.errorAt(p.peek(), diagPAR102, "expected target after Get # file number")
		return nil
	}
	stmt.Target = target
	stmt.NodeBase = ast.NodeBase{Span: source.Span{Start: start.Span.Start, End: target.GetSpan().End}}
	return stmt
}

func (p *Parser) parsePutFileStatement() ast.Statement {
	start := p.advance()
	if p.peek().Kind == token.Hash {
		p.advance()
	}
	number := p.parse(0)
	if number == nil || p.peek().Kind != token.Comma {
		p.errorAt(p.peek(), diagPAR102, "expected file number and comma in Put #")
		return nil
	}
	p.advance()
	stmt := &ast.PutFileStatement{FileNumber: number}
	if p.peek().Kind == token.Comma {
		p.advance() // omitted record number
	} else {
		first := p.parse(0)
		if first == nil {
			p.errorAt(p.peek(), diagPAR102, "expected record number or value in Put #")
			return nil
		}
		if p.peek().Kind == token.Comma {
			stmt.RecordNumber = first
			p.advance()
		} else {
			stmt.Value = first
			stmt.NodeBase = ast.NodeBase{Span: source.Span{Start: start.Span.Start, End: first.GetSpan().End}}
			return stmt
		}
	}
	value := p.parse(0)
	if value == nil {
		p.errorAt(p.peek(), diagPAR102, "expected value after Put # file number")
		return nil
	}
	stmt.Value = value
	stmt.NodeBase = ast.NodeBase{Span: source.Span{Start: start.Span.Start, End: value.GetSpan().End}}
	return stmt
}

func (p *Parser) parseSeekFileStatement() ast.Statement {
	start := p.advance()
	if p.peek().Kind == token.Hash {
		p.advance()
	}
	number := p.parse(0)
	if number == nil || p.peek().Kind != token.Comma {
		p.errorAt(p.peek(), diagPAR102, "expected file number and comma in Seek #")
		return nil
	}
	p.advance()
	position := p.parse(0)
	if position == nil {
		p.errorAt(p.peek(), diagPAR102, "expected position after Seek # file number")
		return nil
	}
	return &ast.SeekFileStatement{
		NodeBase:   ast.NodeBase{Span: source.Span{Start: start.Span.Start, End: position.GetSpan().End}},
		FileNumber: number,
		Position:   position,
	}
}

func (p *Parser) parseLocalDeclarationStatement() ast.Statement {
	declaration := p.parseDeclaration()
	if declaration == nil {
		return nil
	}
	return &ast.LocalDeclarationStatement{
		NodeBase:    ast.NodeBase{Span: declaration.GetSpan()},
		Declaration: declaration,
	}
}

func (p *Parser) parseIfStatement() ast.Statement {
	start := p.advance()
	condition := p.parse(0)
	if condition == nil {
		p.errorAt(p.peek(), diagPAR102, "expected condition after If")
		return nil
	}
	if !p.matchKeyword("then") {
		p.errorAt(p.peek(), diagPAR103, "expected Then after If condition")
		return nil
	}

	// A newline after Then begins a block If. Otherwise parse all
	// colon-separated statements belonging to each single-line branch.
	if p.peek().Kind != token.Newline && p.peek().Kind != token.EOF {
		body := p.parseSingleLineIfBody()
		var elseBody []ast.Statement
		if p.matchKeyword("else") {
			elseBody = p.parseSingleLineIfBody()
		}
		end := condition.GetSpan().End
		if len(body) > 0 {
			end = body[len(body)-1].GetSpan().End
		}
		if len(elseBody) > 0 {
			end = elseBody[len(elseBody)-1].GetSpan().End
		}
		branch := &ast.IfBranch{
			NodeBase:  ast.NodeBase{Span: source.Span{Start: condition.GetSpan().Start, End: end}},
			Condition: condition,
			Body:      body,
		}
		return &ast.IfStatement{
			NodeBase: ast.NodeBase{Span: source.Span{Start: start.Span.Start, End: end}},
			Branches: []*ast.IfBranch{branch},
			ElseBody: elseBody,
		}
	}

	p.skipSeparators()
	body := p.parseStatementList(map[string]bool{"elseif": true, "else": true, "end": true})
	branchEnd := condition.GetSpan().End
	if len(body) > 0 {
		branchEnd = body[len(body)-1].GetSpan().End
	}
	branch := &ast.IfBranch{
		NodeBase:  ast.NodeBase{Span: source.Span{Start: condition.GetSpan().Start, End: branchEnd}},
		Condition: condition,
		Body:      body,
	}
	branches := []*ast.IfBranch{branch}
	for p.matchKeyword("elseif") {
		branchStart := p.tokens[p.current-1]
		cond := p.parse(0)
		if cond == nil || !p.matchKeyword("then") {
			p.errorAt(p.peek(), diagPAR104, "expected ElseIf condition and Then")
			break
		}
		p.skipSeparators()
		body := p.parseStatementList(map[string]bool{"elseif": true, "else": true, "end": true})
		end := cond.GetSpan().End
		if len(body) > 0 {
			end = body[len(body)-1].GetSpan().End
		}
		branches = append(branches, &ast.IfBranch{
			NodeBase:  ast.NodeBase{Span: source.Span{Start: branchStart.Span.Start, End: end}},
			Condition: cond,
			Body:      body,
		})
	}
	var elseBody []ast.Statement
	if p.matchKeyword("else") {
		p.skipSeparators()
		elseBody = p.parseStatementList(map[string]bool{"end": true})
	}
	if p.matchEndBlock("if") {
		end := p.tokens[p.current-1].Span.End
		return &ast.IfStatement{
			NodeBase: ast.NodeBase{Span: source.Span{Start: start.Span.Start, End: end}},
			Branches: branches,
			ElseBody: elseBody,
		}
	}

	// A missing End If must not extend the recovered node to an enclosing
	// terminator (Next, Loop, or Wend), which belongs to another block parser.
	p.errorAt(p.peek(), diagPAR105, "expected End If")
	end := condition.GetSpan().End
	if len(branches) > 0 {
		end = branches[len(branches)-1].GetSpan().End
	}
	if len(elseBody) > 0 {
		end = elseBody[len(elseBody)-1].GetSpan().End
	}
	return &ast.IfStatement{
		NodeBase: ast.NodeBase{Span: source.Span{Start: start.Span.Start, End: end}},
		Branches: branches,
		ElseBody: elseBody,
	}
}

// parseSingleLineIfBody parses the colon-separated statements in one
// single-line If branch. An Else keyword is left for the nearest enclosing
// single-line If parser, which gives nested If statements the usual dangling-Else binding.
func (p *Parser) parseSingleLineIfBody() []ast.Statement {
	var body []ast.Statement
	for p.peek().Kind != token.Newline && p.peek().Kind != token.EOF {
		if p.peek().Kind == token.Keyword && strings.EqualFold(p.peek().Lexeme, "else") {
			break
		}
		if p.peek().Kind == token.Colon {
			p.advance()
			continue
		}
		if p.peek().Kind == token.Comment {
			p.advance()
			break
		}
		before := p.current
		stmt := p.parseStatement()
		if stmt != nil {
			p.applyCurrentErlLine(stmt)
			body = append(body, stmt)
		}
		if p.current == before {
			p.errorAt(p.peek(), diagPAR101, "unable to make progress while parsing single-line If branch")
			p.advance()
		}
		if p.peek().Kind != token.Colon && p.peek().Kind != token.Newline &&
			p.peek().Kind != token.EOF && !(p.peek().Kind == token.Keyword && strings.EqualFold(p.peek().Lexeme, "else")) {
			p.synchronizeStatement()
		}
	}
	return body
}

// parseNextClause consumes a Next clause and carries additional counters to
// enclosing For parsers, matching VBA's "Next inner, outer" syntax.
func (p *Parser) parseNextClause(variable token.Token, diagnosticCode, message string) (bool, source.Position) {
	var actual token.Token
	var end source.Position
	if len(p.pendingNext) > 0 {
		actual = p.pendingNext[0]
		p.pendingNext = p.pendingNext[1:]
		end = actual.Span.End
	} else {
		if !p.matchKeyword("next") {
			return false, source.Position{}
		}
		end = p.tokens[p.current-1].Span.End
		if p.peek().Kind == token.Identifier {
			actual = p.advance()
			end = actual.Span.End
		} else if p.peek().Kind == token.Comma {
			// Preserve the positional meaning of a malformed multi-counter
			// clause: "Next , outer" omits the current (innermost) counter,
			// but the following counter can still close an enclosing loop.
			comma := p.advance()
			p.errorAt(comma, diagnosticCode, "expected loop variable before comma in Next clause")
			if p.peek().Kind == token.Identifier {
				nextCounter := p.advance()
				p.pendingNext = append(p.pendingNext, nextCounter)
				end = nextCounter.Span.End
			}
		}
		for p.peek().Kind == token.Comma {
			comma := p.advance()
			if p.peek().Kind != token.Identifier {
				p.errorAt(comma, diagnosticCode, "expected loop variable after comma in Next clause")
				// Continue over repeated commas so a later valid counter is
				// still associated with its enclosing For statement.
				if p.peek().Kind == token.Comma {
					continue
				}
				break
			}
			// Counters after the first one close enclosing loops, so they must
			// not extend the span of the loop that owns this clause.
			nextCounter := p.advance()
			p.pendingNext = append(p.pendingNext, nextCounter)
		}
	}
	if actual.Kind == token.Identifier && !strings.EqualFold(actual.Lexeme, variable.Lexeme) {
		p.errorAt(actual, diagnosticCode, message)
	}
	return true, end
}

func (p *Parser) parseForStatement() ast.Statement {
	start := p.advance()
	isEach := p.matchKeyword("each")
	variable := p.peek()
	if variable.Kind != token.Identifier {
		p.errorAt(variable, diagPAR112, "expected loop variable after For")
		return nil
	}
	p.advance()

	if isEach {
		if !strings.EqualFold(p.peek().Lexeme, "in") {
			p.errorAt(p.peek(), diagPAR113, "expected In after For Each variable")
			return nil
		}
		p.advance()
		collection := p.parse(0)
		if collection == nil {
			p.errorAt(p.peek(), diagPAR114, "expected collection after In")
			return nil
		}
		p.skipSeparators()
		body := p.parseStatementList(map[string]bool{"next": true})
		matchedNext, nextEnd := p.parseNextClause(variable, diagPAR116, "Next variable does not match For Each variable")
		end := lastStatementEnd(collection.GetSpan().End, body)
		if matchedNext {
			end = nextEnd
		} else {
			p.errorAt(p.peek(), diagPAR115, "expected Next to terminate For Each")
		}
		return &ast.ForEachStatement{
			NodeBase: ast.NodeBase{Span: source.Span{Start: start.Span.Start, End: end}},
			Variable: variable.Lexeme, Collection: collection, Body: body,
		}
	}

	if p.peek().Kind != token.Equal {
		p.errorAt(p.peek(), diagPAR117, "expected '=' after For loop variable")
		return nil
	}
	p.advance()
	from := p.parse(0)
	if from == nil {
		p.errorAt(p.peek(), diagPAR118, "expected initial value in For loop")
		return nil
	}
	if !p.matchKeyword("to") {
		p.errorAt(p.peek(), diagPAR119, "expected To after For initial value")
		return nil
	}
	to := p.parse(0)
	if to == nil {
		p.errorAt(p.peek(), diagPAR120, "expected final value after To")
		return nil
	}
	var step ast.Expression
	if p.matchKeyword("step") {
		step = p.parse(0)
		if step == nil {
			p.errorAt(p.peek(), diagPAR121, "expected step expression after Step")
			return nil
		}
	}
	p.skipSeparators()
	body := p.parseStatementList(map[string]bool{"next": true})
	matchedNext, nextEnd := p.parseNextClause(variable, diagPAR123, "Next variable does not match For variable")
	end := to.GetSpan().End
	if step != nil {
		end = step.GetSpan().End
	}
	if len(body) > 0 {
		end = body[len(body)-1].GetSpan().End
	}
	if matchedNext {
		end = nextEnd
	} else {
		p.errorAt(p.peek(), diagPAR122, "expected Next to terminate For loop")
	}
	return &ast.ForStatement{
		NodeBase: ast.NodeBase{Span: source.Span{Start: start.Span.Start, End: end}},
		Variable: variable.Lexeme, From: from, To: to, Step: step, Body: body,
	}
}

// parseWhileStatement parses a While...Wend block.
func (p *Parser) parseWhileStatement() ast.Statement {
	start := p.advance()
	condition := p.parse(0)
	if condition == nil {
		p.errorAt(p.peek(), diagPAR127, "expected condition after While")
		return nil
	}
	p.skipSeparators()
	body := p.parseStatementList(map[string]bool{"wend": true})
	if !p.matchKeyword("wend") {
		p.errorAt(p.peek(), diagPAR128, "expected Wend to terminate While block")
		return &ast.WhileStatement{
			NodeBase:  ast.NodeBase{Span: source.Span{Start: start.Span.Start, End: lastStatementEnd(condition.GetSpan().End, body)}},
			Condition: condition,
			Body:      body,
		}
	}
	end := p.tokens[p.current-1].Span.End
	return &ast.WhileStatement{
		NodeBase:  ast.NodeBase{Span: source.Span{Start: start.Span.Start, End: end}},
		Condition: condition,
		Body:      body,
	}
}

// parseDoStatement parses both pre-test and post-test Do...Loop forms.
func (p *Parser) parseDoStatement() ast.Statement {
	start := p.advance()
	var preCondition ast.Expression
	preUntil := false
	postUntil := false
	until := false
	if p.matchKeyword("while") || p.matchKeyword("until") {
		until = strings.EqualFold(p.tokens[p.current-1].Lexeme, "until")
		preUntil = until
		preCondition = p.parse(0)
		if preCondition == nil {
			p.errorAt(p.peek(), diagPAR124, "expected condition after Do While/Until")
			return nil
		}
	}
	p.skipSeparators()
	body := p.parseStatementList(map[string]bool{"loop": true})
	if !p.matchKeyword("loop") {
		p.errorAt(p.peek(), diagPAR125, "expected Loop to terminate Do block")
		return &ast.DoStatement{
			NodeBase:     ast.NodeBase{Span: source.Span{Start: start.Span.Start, End: lastStatementEnd(start.Span.End, body)}},
			PreCondition: preCondition,
			PreUntil:     preUntil,
			Until:        until,
			Body:         body,
		}
	}
	var postCondition ast.Expression
	if p.matchKeyword("while") || p.matchKeyword("until") {
		until = strings.EqualFold(p.tokens[p.current-1].Lexeme, "until")
		postUntil = until
		postCondition = p.parse(0)
		if postCondition == nil {
			p.errorAt(p.peek(), diagPAR126, "expected condition after Loop While/Until")
		}
	}
	end := p.tokens[p.current-1].Span.End
	return &ast.DoStatement{
		NodeBase:      ast.NodeBase{Span: source.Span{Start: start.Span.Start, End: end}},
		PreCondition:  preCondition,
		PostCondition: postCondition,
		PreUntil:      preUntil,
		PostUntil:     postUntil,
		Until:         until,
		Body:          body,
	}
}

func lastStatementEnd(fallback source.Position, body []ast.Statement) source.Position {
	if len(body) == 0 {
		return fallback
	}
	return body[len(body)-1].GetSpan().End
}

func (p *Parser) parseRSetStatement() ast.Statement {
	start := p.advance()
	target := p.parsePrefix()
	if target == nil {
		p.errorAt(p.peek(), diagPAR106, "expected assignment target after RSet")
		return nil
	}
	target = p.parsePostfix(target)
	if p.peek().Kind != token.Equal {
		p.errorAt(p.peek(), diagPAR106, "expected '=' in RSet statement")
		return nil
	}
	p.advance()
	value := p.parse(0)
	if value == nil {
		p.errorAt(p.peek(), diagPAR107, "expected source expression after RSet '='")
		return nil
	}
	return &ast.RSetStatement{
		NodeBase: ast.NodeBase{Span: source.Span{Start: start.Span.Start, End: value.GetSpan().End}},
		Target:   target,
		Value:    value,
	}
}

func (p *Parser) parseLSetStatement() ast.Statement {
	start := p.advance()
	target := p.parsePrefix()
	if target == nil {
		p.errorAt(p.peek(), diagPAR106, "expected assignment target after LSet")
		return nil
	}
	target = p.parsePostfix(target)
	if p.peek().Kind != token.Equal {
		p.errorAt(p.peek(), diagPAR106, "expected '=' in LSet statement")
		return nil
	}
	p.advance()
	value := p.parse(0)
	if value == nil {
		p.errorAt(p.peek(), diagPAR107, "expected source expression after LSet '='")
		return nil
	}
	return &ast.LSetStatement{
		NodeBase: ast.NodeBase{Span: source.Span{Start: start.Span.Start, End: value.GetSpan().End}},
		Target:   target,
		Value:    value,
	}
}

func (p *Parser) parseAssignmentStatement() ast.Statement {
	start := p.advance()
	target := p.parsePrefix()
	if target == nil {
		return nil
	}
	target = p.parsePostfix(target)
	if p.peek().Kind != token.Equal {
		p.errorAt(p.peek(), diagPAR106, "expected '=' in assignment")
		return nil
	}
	p.advance()
	value := p.parse(0)
	if value == nil {
		p.errorAt(p.peek(), diagPAR107, "expected assignment value")
		return nil
	}
	kind := ast.LetAssignment
	if strings.EqualFold(start.Lexeme, "set") {
		kind = ast.SetAssignment
	}
	return &ast.AssignmentStatement{
		NodeBase: ast.NodeBase{Span: source.Span{Start: start.Span.Start, End: value.GetSpan().End}},
		Target:   target,
		Value:    value,
		Kind:     kind,
	}
}

func (p *Parser) parseRaiseEventStatement() ast.Statement {
	start := p.advance()
	target := p.parsePrefix()
	if target == nil {
		p.errorAt(p.peek(), diagPAR110, "expected event name after RaiseEvent")
		return nil
	}
	target = p.parsePostfix(target)
	name, ok := eventExpressionName(target)
	if !ok {
		p.errorAt(start, diagPAR111, "RaiseEvent target must be an event name")
		return nil
	}
	var arguments []*ast.Argument
	end := target.GetSpan().End
	if call, ok := target.(*ast.CallExpression); ok {
		arguments = call.Arguments
		end = call.GetSpan().End
	}
	return &ast.RaiseEventStatement{
		NodeBase:  ast.NodeBase{Span: source.Span{Start: start.Span.Start, End: end}},
		Name:      name,
		Arguments: arguments,
	}
}

func eventExpressionName(expr ast.Expression) (string, bool) {
	switch value := expr.(type) {
	case *ast.IdentifierExpression:
		return value.Name, true
	case *ast.MemberExpression:
		receiver, ok := eventExpressionName(value.Receiver)
		if !ok {
			return "", false
		}
		return receiver + "." + value.Name, true
	case *ast.CallExpression:
		return eventExpressionName(value.Callee)
	default:
		return "", false
	}
}

func (p *Parser) parseOnErrorStatement() ast.Statement {
	start := p.advance()
	if !p.matchKeyword("error") {
		// MS-VBAL §5.4.2.13 and §5.4.2.16: computed On...GoTo and
		// On...GoSub statements select a procedure label by a 1-based index.
		expression := p.parse(0)
		if expression == nil {
			p.errorAt(p.peek(), diagPAR142, "expected expression after On")
			return nil
		}
		goSub := false
		if p.matchKeyword("goto") {
			goSub = false
		} else if p.matchKeyword("gosub") {
			goSub = true
		} else {
			p.errorAt(p.peek(), diagPAR144, "expected GoTo or GoSub after On expression")
			return nil
		}
		labels := make([]string, 0, 2)
		for {
			label := p.peek()
			if label.Kind != token.Identifier && label.Kind != token.IntegerLiteral {
				p.errorAt(label, diagPAR145, "expected label in On...GoTo/GoSub destination list")
				return nil
			}
			p.advance()
			labels = append(labels, label.Lexeme)
			if p.peek().Kind != token.Comma {
				break
			}
			p.advance()
		}
		return &ast.OnBranchStatement{
			NodeBase: ast.NodeBase{Span: source.Span{Start: start.Span.Start, End: p.tokens[p.current-1].Span.End}},
			Expression: expression, Labels: labels, GoSub: goSub,
		}
	}
	if p.matchKeyword("resume") {
		if !p.matchKeyword("next") {
			p.errorAt(p.peek(), diagPAR143, "expected Next after On Error Resume")
			return nil
		}
		end := p.tokens[p.current-1].Span.End
		return &ast.OnErrorStatement{NodeBase: ast.NodeBase{Span: source.Span{Start: start.Span.Start, End: end}}, Mode: ast.OnErrorResumeNext}
	}
	if !p.matchKeyword("goto") {
		p.errorAt(p.peek(), diagPAR144, "expected GoTo or Resume Next after On Error")
		return nil
	}
	target := p.peek()
	if target.Kind == token.Minus && p.peekN(1).Kind == token.IntegerLiteral && isOneLineNumber(p.peekN(1).Lexeme) {
		p.advance()
		end := p.advance()
		return &ast.OnErrorStatement{NodeBase: ast.NodeBase{Span: source.Span{Start: start.Span.Start, End: end.Span.End}}, Mode: ast.OnErrorReset}
	}
	if target.Kind == token.IntegerLiteral && isZeroLineNumber(target.Lexeme) {
		p.advance()
		return &ast.OnErrorStatement{NodeBase: ast.NodeBase{Span: source.Span{Start: start.Span.Start, End: target.Span.End}}, Mode: ast.OnErrorDisable}
	}
	if target.Kind != token.Identifier && target.Kind != token.IntegerLiteral {
		p.errorAt(target, diagPAR145, "expected label or 0 after On Error GoTo")
		return nil
	}
	p.advance()
	return &ast.OnErrorStatement{NodeBase: ast.NodeBase{Span: source.Span{Start: start.Span.Start, End: target.Span.End}}, Mode: ast.OnErrorGoToLabel, Label: target.Lexeme}
}

func (p *Parser) parseResumeStatement() ast.Statement {
	start := p.advance()
	mode := ast.ResumeCurrent
	label := ""
	end := start.Span.End
	if p.matchKeyword("next") {
		mode = ast.ResumeNextStatement
		end = p.tokens[p.current-1].Span.End
	} else if p.peek().Kind == token.Identifier || p.peek().Kind == token.IntegerLiteral {
		target := p.advance()
		if target.Kind == token.IntegerLiteral && isZeroLineNumber(target.Lexeme) {
			// MS-VBAL §5.4.4.2: Resume 0 re-executes the faulting statement.
			mode = ast.ResumeCurrent
		} else {
			mode = ast.ResumeLabel
			label = target.Lexeme
		}
		end = target.Span.End
	}
	return &ast.ResumeStatement{
		NodeBase: ast.NodeBase{Span: source.Span{Start: start.Span.Start, End: end}},
		Mode:     mode,
		Label:    label,
	}
}

func (p *Parser) parseGoSubStatement() ast.Statement {
	start := p.advance()
	label := p.peek()
	if label.Kind != token.Identifier && label.Kind != token.IntegerLiteral {
		p.errorAt(label, diagPAR108, "expected label after GoSub")
		return nil
	}
	p.advance()
	return &ast.GoSubStatement{
		NodeBase: ast.NodeBase{Span: source.Span{Start: start.Span.Start, End: label.Span.End}},
		Label:    label.Lexeme,
	}
}

func (p *Parser) parseReturnStatement() ast.Statement {
	start := p.advance()
	return &ast.ReturnStatement{NodeBase: ast.NodeBase{Span: start.Span}}
}

func (p *Parser) parseGoToStatement() ast.Statement {
	start := p.advance()
	label := p.peek()
	if label.Kind != token.Identifier && label.Kind != token.IntegerLiteral {
		p.errorAt(label, diagPAR108, "expected label after GoTo")
		return nil
	}
	p.advance()
	return &ast.GoToStatement{
		NodeBase: ast.NodeBase{Span: source.Span{Start: start.Span.Start, End: label.Span.End}},
		Label:    label.Lexeme,
	}
}

func (p *Parser) parseExitStatement() ast.Statement {
	start := p.advance()
	target := p.peek()
	var kind ast.ExitTarget
	switch strings.ToLower(target.Lexeme) {
	case "sub":
		kind = ast.ExitSub
	case "function":
		kind = ast.ExitFunction
	case "property":
		kind = ast.ExitProperty
	case "for":
		kind = ast.ExitFor
	case "do":
		kind = ast.ExitDo
	default:
		p.errorAt(target, diagPAR109, "expected Sub, Function, Property, For, or Do after Exit")
		return nil
	}
	p.advance()
	return &ast.ExitStatement{
		NodeBase: ast.NodeBase{Span: source.Span{Start: start.Span.Start, End: target.Span.End}},
		Target:   kind,
	}
}

// parseReDimTargetExpression parses the storage location named by a ReDim or
// Erase target. Erase names one array entirely, so every index group belongs to
// the target. A ReDim target is followed by its own bounds group, so a
// parenthesized group is only part of the target when it is an index into a
// member or is itself followed by another group.
func (p *Parser) parseReDimTargetExpression(name token.Token, erase bool) ast.Expression {
	var target ast.Expression = &ast.IdentifierExpression{NodeBase: ast.NodeBase{Span: name.Span}, Name: name.Lexeme}
	for {
		switch p.peek().Kind {
		case token.Dot:
			p.advance()
			member := p.peek()
			if member.Kind != token.Identifier && member.Kind != token.Keyword {
				p.errorAt(member, diagPAR006, "expected member name after dot in ReDim target")
				return nil
			}
			p.advance()
			target = &ast.MemberExpression{NodeBase: ast.NodeBase{Span: source.Span{Start: target.GetSpan().Start, End: member.Span.End}}, Receiver: target, Name: member.Lexeme}
		case token.LeftParen:
			// records(0).Items keeps the group with the target because a member
			// follows it, and obj.Item(0)(0 To 2) keeps it because a second
			// group follows. Any other trailing group is the ReDim bounds and
			// must stay with the statement.
			if !erase && !p.parenthesizedGroupLeadsToIndexOrMember() {
				return target
			}
			target = p.parseCallOrIndex(target)
		default:
			return target
		}
	}
}

// parenthesizedGroupLeadsToIndexOrMember reports whether the balanced
// parenthesis at the cursor is followed by a member access dot or another
// parenthesis group.
func (p *Parser) parenthesizedGroupLeadsToIndexOrMember() bool {
	depth := 0
	for i := p.current; i < len(p.tokens); i++ {
		switch p.tokens[i].Kind {
		case token.LeftParen:
			depth++
		case token.RightParen:
			depth--
			if depth == 0 {
				if i+1 >= len(p.tokens) {
					return false
				}
				next := p.tokens[i+1].Kind
				return next == token.Dot || next == token.LeftParen
			}
		case token.Newline, token.EOF:
			return false
		}
	}
	return false
}

func (p *Parser) parseReDimStatement() ast.Statement {
	start := p.advance()
	preserve := p.matchKeyword("preserve")
	var targets []*ast.RedimTarget
	for {
		name := p.peek()
		if name.Kind != token.Identifier {
			p.errorAt(name, diagPAR154, "expected array variable after ReDim")
			return nil
		}
		p.advance()
		target := p.parseReDimTargetExpression(name, false)
		if target == nil {
			return nil
		}
		if p.peek().Kind != token.LeftParen {
			p.errorAt(p.peek(), diagPAR155, "expected array bounds after ReDim variable")
			return nil
		}
		dimensions := p.parseArrayDimensions()
		if len(dimensions) == 0 {
			p.errorAt(name, diagPAR156, "ReDim requires at least one array dimension")
			return nil
		}
		end := dimensions[len(dimensions)-1].GetSpan().End
		targets = append(targets, &ast.RedimTarget{
			NodeBase: ast.NodeBase{Span: source.Span{Start: name.Span.Start, End: end}},
			Name:     name.Lexeme, Target: target, Dimensions: dimensions,
		})
		if p.peek().Kind != token.Comma {
			break
		}
		p.advance()
	}
	end := targets[len(targets)-1].GetSpan().End
	return &ast.ReDimStatement{
		NodeBase: ast.NodeBase{Span: source.Span{Start: start.Span.Start, End: end}},
		Preserve: preserve, Targets: targets,
	}
}

func (p *Parser) parseEraseStatement() ast.Statement {
	start := p.advance()
	var names []string
	var targets []ast.Expression
	for {
		name := p.peek()
		if name.Kind != token.Identifier {
			p.errorAt(name, diagPAR157, "expected array variable after Erase")
			return nil
		}
		p.advance()
		target := p.parseReDimTargetExpression(name, true)
		if target == nil {
			return nil
		}
		names = append(names, name.Lexeme)
		targets = append(targets, target)
		if p.peek().Kind != token.Comma {
			break
		}
		p.advance()
	}
	end := p.tokens[p.current-1].Span.End
	return &ast.EraseStatement{
		NodeBase: ast.NodeBase{Span: source.Span{Start: start.Span.Start, End: end}},
		Names:    names, Targets: targets,
	}
}

func (p *Parser) parseRandomizeStatement() ast.Statement {
	start := p.advance()
	var seed ast.Expression
	if !p.atStatementBoundary(nil) {
		seed = p.parse(0)
		if seed == nil {
			p.errorAt(p.peek(), diagPAR102, "expected Randomize seed expression")
			return nil
		}
	}
	end := start.Span.End
	if seed != nil {
		end = seed.GetSpan().End
	}
	return &ast.RandomizeStatement{
		NodeBase: ast.NodeBase{Span: source.Span{Start: start.Span.Start, End: end}},
		Seed:     seed,
	}
}

func (p *Parser) parseSimpleStatement() ast.Statement {
	target := p.parsePrefix()
	if target == nil {
		return nil
	}
	target = p.parseStatementMemberTarget(target)
	// In statement position, whitespace before the argument group means the
	// parentheses belong to the argument expression ("Foo (value)"), not to
	// the call syntax ("Foo(value)"). Preserve that distinction so ByRef
	// binding can force the parenthesized argument into a converted temporary.
	if p.hasSeparatedArgumentParenthesis(target) {
		return p.parseUnparenthesizedCall(target)
	}
	target = p.parsePostfix(target)
	if p.peek().Kind == token.Equal {
		p.advance()
		value := p.parse(0)
		if value == nil {
			p.errorAt(p.peek(), diagPAR107, "expected assignment value")
			return nil
		}
		return &ast.AssignmentStatement{
			NodeBase: ast.NodeBase{Span: source.Span{Start: target.GetSpan().Start, End: value.GetSpan().End}},
			Target:   target,
			Value:    value,
			Kind:     ast.LetAssignment,
		}
	}
	if p.startsArgumentExpression(p.peek()) {
		return p.parseUnparenthesizedCall(target)
	}
	return &ast.ExpressionStatement{
		NodeBase:   ast.NodeBase{Span: source.Span{Start: target.GetSpan().Start, End: target.GetSpan().End}},
		Expression: target,
	}
}

// matchEndBlock consumes an exact "End <block>" pair. On a mismatched
// terminator it leaves both tokens untouched so an enclosing parser can
// recover using its own block terminator.
func (p *Parser) matchEndBlock(block string) bool {
	if p.peek().Kind != token.Keyword || !strings.EqualFold(p.peek().Lexeme, "end") ||
		p.peekN(1).Kind != token.Keyword || !strings.EqualFold(p.peekN(1).Lexeme, block) {
		return false
	}
	p.advance()
	p.advance()
	return true
}

// isBlockTerminator identifies structural terminators that must not be
// consumed as ordinary expressions by a nested block of another kind.
func (p *Parser) isBlockTerminator() bool {
	t := p.peek()
	if t.Kind != token.Keyword {
		return false
	}
	switch strings.ToLower(t.Lexeme) {
	case "next", "loop", "wend":
		return true
	case "end":
		next := p.peekN(1)
		if next.Kind != token.Keyword {
			return false
		}
		switch strings.ToLower(next.Lexeme) {
		case "if", "select", "with":
			return true
		}
	}
	return false
}

// atStatementBoundary reports whether parsing is already at a separator,
// EOF, or a terminator owned by the enclosing block parser.
func (p *Parser) atStatementBoundary(stop map[string]bool) bool {
	t := p.peek()
	if t.Kind == token.EOF || t.Kind == token.Newline || t.Kind == token.Colon || t.Kind == token.Comment {
		return true
	}
	return p.isBlockTerminator() || (stop != nil && stop[strings.ToLower(t.Lexeme)])
}

// synchronizeStatement advances to the next statement boundary without
// consuming it, allowing the outer statement loop to resume normally.
func (p *Parser) synchronizeStatement() {
	for p.peek().Kind != token.EOF && p.peek().Kind != token.Newline && p.peek().Kind != token.Colon {
		p.advance()
	}
}

func (p *Parser) skipSeparators() {
	for p.peek().Kind == token.Newline || p.peek().Kind == token.Colon || p.peek().Kind == token.Comment {
		p.advance()
	}
}

func (p *Parser) matchWord(word string) bool {
	if !strings.EqualFold(p.peek().Lexeme, word) {
		return false
	}
	p.advance()
	return true
}

func (p *Parser) matchKeyword(word string) bool {
	if p.peek().Kind != token.Keyword || !strings.EqualFold(p.peek().Lexeme, word) {
		return false
	}
	p.advance()
	return true
}

// parseCallStatement handles the explicit Call keyword. Unlike an ordinary
// expression statement, Call may be followed by either parenthesized or
// unparenthesized arguments.
func (p *Parser) parseCallStatement() ast.Statement {
	start := p.advance()
	target := p.parsePrefix()
	if target == nil {
		p.errorAt(p.peek(), diagPAR150, "expected procedure name after Call")
		return nil
	}
	target = p.parseStatementMemberTarget(target)
	if p.hasSeparatedArgumentParenthesis(target) {
		statement := p.parseUnparenthesizedCall(target)
		if expression, ok := statement.(*ast.ExpressionStatement); ok {
			expression.Span.Start = start.Span.Start
		}
		return statement
	}
	target = p.parsePostfix(target)
	if call, ok := target.(*ast.CallExpression); ok {
		return &ast.ExpressionStatement{NodeBase: ast.NodeBase{Span: source.Span{Start: start.Span.Start, End: call.GetSpan().End}}, Expression: call}
	}
	if p.startsArgumentExpression(p.peek()) {
		statement := p.parseUnparenthesizedCall(target)
		if expression, ok := statement.(*ast.ExpressionStatement); ok {
			expression.Span.Start = start.Span.Start
		}
		return statement
	}
	call := &ast.CallExpression{NodeBase: ast.NodeBase{Span: target.GetSpan()}, Callee: target}
	return &ast.ExpressionStatement{NodeBase: ast.NodeBase{Span: source.Span{Start: start.Span.Start, End: target.GetSpan().End}}, Expression: call}
}


func (p *Parser) parseStatementMemberTarget(target ast.Expression) ast.Expression {
	for p.peek().Kind == token.Dot {
		p.advance()
		name := p.peek()
		if name.Kind != token.Identifier && name.Kind != token.Keyword {
			p.errorAt(name, diagPAR006, "expected member name after dot")
			return target
		}
		p.advance()
		target = &ast.MemberExpression{
			NodeBase: ast.NodeBase{Span: source.Span{Start: target.GetSpan().Start, End: name.Span.End}},
			Receiver: target,
			Name: name.Lexeme,
		}
	}
	return target
}

func (p *Parser) hasSeparatedArgumentParenthesis(target ast.Expression) bool {
	if target == nil || p.peek().Kind != token.LeftParen {
		return false
	}
	targetEnd, argumentStart := target.GetSpan().End, p.peek().Span.Start
	separated := argumentStart.Offset > targetEnd.Offset ||
		(argumentStart.Line == targetEnd.Line && argumentStart.Column > targetEnd.Column)
	if !separated {
		return false
	}
	// Keep an array/member expression on the assignment path when the group is
	// followed by "="; whitespace is not enough to turn an l-value into a call.
	depth := 0
	for i := p.current; i < len(p.tokens); i++ {
		switch p.tokens[i].Kind {
		case token.LeftParen:
			depth++
		case token.RightParen:
			depth--
			if depth == 0 {
				return i+1 < len(p.tokens) && p.tokens[i+1].Kind != token.Equal
			}
		case token.Newline, token.EOF:
			return false
		}
	}
	return false
}

func (p *Parser) parseUnparenthesizedCall(target ast.Expression) ast.Statement {
	arguments := make([]*ast.Argument, 0, 2)
	for p.peek().Kind != token.EOF && p.peek().Kind != token.Newline && p.peek().Kind != token.Colon && p.peek().Kind != token.Comment {
		if p.peek().Kind == token.Comma {
			// An omitted positional argument keeps the same MissingExpression
			// placeholder the parenthesized form uses, so binding sees an
			// explicit omission rather than a shifted argument list.
			missing := &ast.MissingExpression{NodeBase: ast.NodeBase{Span: p.peek().Span}}
			arguments = append(arguments, &ast.Argument{NodeBase: ast.NodeBase{Span: missing.Span}, Value: missing})
			p.advance()
			if p.peek().Kind == token.EOF || p.peek().Kind == token.Newline || p.peek().Kind == token.Colon || p.peek().Kind == token.Comment {
				break
			}
			continue
		}
		start := p.peek().Span.Start
		name := ""
		if p.peek().Kind == token.Identifier && p.peekN(1).Kind == token.Colon && p.peekN(2).Kind == token.Equal {
			name = p.advance().Lexeme
			p.advance()
			p.advance()
		}
		if name != "" && p.terminatesUnparenthesizedArgument() {
			// "Foo arg:=" omits a named argument; keep the explicit Missing
			// placeholder so binding sees the omission instead of a syntax
			// error.
			missing := &ast.MissingExpression{NodeBase: ast.NodeBase{Span: p.peek().Span}}
			arguments = append(arguments, &ast.Argument{NodeBase: ast.NodeBase{Span: source.Span{Start: start, End: missing.Span.End}}, Name: name, Value: missing})
			if p.peek().Kind != token.Comma {
				break
			}
			p.advance()
			continue
		}
		value := p.parse(0)
		if value == nil {
			p.errorAt(p.peek(), diagPAR152, "expected argument expression")
			return nil
		}
		arguments = append(arguments, &ast.Argument{NodeBase: ast.NodeBase{Span: source.Span{Start: start, End: value.GetSpan().End}}, Name: name, Value: value})
		if p.peek().Kind != token.Comma {
			break
		}
		p.advance()
		if p.peek().Kind == token.EOF || p.peek().Kind == token.Newline || p.peek().Kind == token.Colon {
			p.errorAt(p.peek(), diagPAR153, "expected argument after comma")
			return nil
		}
	}
	end := target.GetSpan().End
	if len(arguments) > 0 {
		end = arguments[len(arguments)-1].GetSpan().End
	}
	call := &ast.CallExpression{NodeBase: ast.NodeBase{Span: source.Span{Start: target.GetSpan().Start, End: end}}, Callee: target, Arguments: arguments}
	return &ast.ExpressionStatement{NodeBase: ast.NodeBase{Span: call.GetSpan()}, Expression: call}
}

// terminatesUnparenthesizedArgument reports whether the token stream ends the
// current unparenthesized argument list.
func (p *Parser) terminatesUnparenthesizedArgument() bool {
	switch p.peek().Kind {
	case token.EOF, token.Newline, token.Colon, token.Comment:
		return true
	}
	return false
}

func (p *Parser) startsArgumentExpression(t token.Token) bool {
	switch t.Kind {
	case token.Identifier, token.IntegerLiteral, token.FloatingLiteral, token.StringLiteral, token.DateLiteral, token.LeftParen, token.Dot:
		return true
	case token.Keyword:
		switch strings.ToLower(t.Lexeme) {
		case "true", "false", "nothing", "empty", "null", "new", "not":
			return true
		}
	}
	return false
}

// parseLockUnlockFileStatement parses Lock/Unlock [#] file-number
// [, [start] To end | record]. An omitted start before To means position 1.
func (p *Parser) parseLockUnlockFileStatement(lock bool) ast.Statement {
	start := p.advance()
	if p.peek().Kind == token.Hash {
		p.advance()
	}
	fileNumber := p.parse(0)
	if fileNumber == nil {
		p.errorAt(p.peek(), diagPAR102, "expected file number after Lock/Unlock")
		return nil
	}
	var recordRange *ast.FileRecordRange
	end := fileNumber.GetSpan().End
	if p.peek().Kind == token.Comma {
		p.advance()
		recordRange = &ast.FileRecordRange{}
		if p.matchWord("to") {
			recordRange.End = p.parse(0)
			if recordRange.End == nil {
				p.errorAt(p.peek(), diagPAR102, "expected end position after To")
				return nil
			}
		} else {
			recordRange.Start = p.parse(0)
			if recordRange.Start == nil {
				p.errorAt(p.peek(), diagPAR102, "expected record/byte position after comma")
				return nil
			}
			if p.matchWord("to") {
				recordRange.End = p.parse(0)
				if recordRange.End == nil {
					p.errorAt(p.peek(), diagPAR102, "expected end position after To")
					return nil
				}
			} else {
				recordRange.End = recordRange.Start
			}
		}
		if recordRange.End != nil {
			end = recordRange.End.GetSpan().End
		}
	}
	span := source.Span{Start: start.Span.Start, End: end}
	if lock {
		return &ast.LockFileStatement{NodeBase: ast.NodeBase{Span: span}, FileNumber: fileNumber, Range: recordRange}
	}
	return &ast.UnlockFileStatement{NodeBase: ast.NodeBase{Span: span}, FileNumber: fileNumber, Range: recordRange}
}

// parseRenameFileStatement parses VBA's Name old-path As new-path statement.
func (p *Parser) parseRenameFileStatement() ast.Statement {
	start := p.advance()
	oldPath := p.parse(0)
	if oldPath == nil {
		p.errorAt(p.peek(), diagPAR102, "expected old pathname after Name")
		return nil
	}
	if !p.matchWord("as") {
		p.errorAt(p.peek(), diagPAR102, "expected As between old and new pathnames")
		return nil
	}
	newPath := p.parse(0)
	if newPath == nil {
		p.errorAt(p.peek(), diagPAR102, "expected new pathname after As")
		return nil
	}
	return &ast.RenameFileStatement{
		NodeBase: ast.NodeBase{Span: source.Span{Start: start.Span.Start, End: newPath.GetSpan().End}},
		OldPath:  oldPath,
		NewPath:  newPath,
	}
}

func (p *Parser) parseErrorStatement() ast.Statement {
	start := p.advance()
	number := p.parse(0)
	if number == nil {
		p.errorAt(p.peek(), diagPAR102, "expected error number after Error")
		return nil
	}
	return &ast.ErrorStatement{
		NodeBase: ast.NodeBase{Span: source.Span{Start: start.Span.Start, End: number.GetSpan().End}},
		Number:   number,
	}
}


// isZeroLineNumber recognizes any decimal spelling whose numeric value is zero.
// MS-VBAL assigns special semantics to line-number label 0, not just its
// canonical source spelling "0".
func isZeroLineNumber(lexeme string) bool {
	value, err := strconv.ParseInt(lexeme, 10, 64)
	return err == nil && value == 0
}


// isOneLineNumber accepts decimal spellings whose numeric value is one;
// leading zeroes do not change the On Error GoTo -1 reset operand.
func isOneLineNumber(lexeme string) bool {
	value, err := strconv.ParseInt(lexeme, 10, 64)
	return err == nil && value == 1
}
