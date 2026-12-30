package app

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/FleetingEcho/lazygitGo/internal/repository"
)

const functionHistoryLabel = "Function history"

// The protocol's kinds of symbol that are functions.
const (
	symbolKindMethod      = 6
	symbolKindConstructor = 9
	symbolKindFunction    = 12
)

// enclosingFunction is the innermost function of symbols around line, counted
// from 0, as the first and last line counted from 1.
func enclosingFunction(symbols []languageServerDocumentSymbol, line int) (first, last int, ok bool) {
	for _, symbol := range symbols {
		switch symbol.Kind {
		case symbolKindMethod, symbolKindConstructor, symbolKindFunction:
		default:
			continue
		}
		start, end := symbol.Range.Start.Line, symbol.Range.End.Line
		// A range ending at the start of a line does not hold that line.
		if symbol.Range.End.Character == 0 && end > start {
			end--
		}
		if line >= start && line <= end && (!ok || start+1 >= first) {
			first, last, ok = start+1, end+1, true
		}
	}
	return first, last, ok
}

// openFunctionHistory shows the commits that changed the function around the
// cursor. The language server says where it starts and ends; without one, Git
// looks for the function named by the word at the cursor.
func (a *app) openFunctionHistory(document *codeDocument) {
	if !a.lineHistoryAvailable(document) {
		return
	}
	if document.state.Buffer.Modified() {
		a.notify("warning", "Save the file first", tr("Line history reads the saved file."))
		return
	}
	offset, ok := codeLanguageOffset(document)
	if !ok {
		return
	}
	line := document.state.CursorPos().Line
	text := document.state.Buffer.String()
	start, end := languageServerWordRange(text, offset)
	word := text[start:end]
	open := func(symbols []languageServerDocumentSymbol) {
		if first, last, ok := enclosingFunction(symbols, line); ok {
			a.openLineHistoryAt(document.path, first, last, "")
			return
		}
		a.openNamedFunctionHistory(document.path, word)
	}
	if document.symbolsRequested && !document.symbolsLoading && document.symbolVersion == document.state.Buffer.Version() {
		open(document.symbols)
		return
	}
	a.languageServerActionRequest(document, &document.functionHistorySeq, "textDocument/documentSymbol",
		map[string]any{"textDocument": languageServerTextDocument{URI: languageServerFileURI(a.workingFilePath(document.path))}},
		func(raw json.RawMessage, err error) bool {
			if err != nil {
				open(nil)
			} else {
				open(parseLanguageServerDocumentSymbols(raw))
			}
			return true
		})
}

func (a *app) openNamedFunctionHistory(path, name string) {
	session, ok := a.session.(repository.FunctionLinesSession)
	if !ok {
		return
	}
	ctx, generation := a.repositoryWork.Context(), a.generation
	go func() {
		defer a.recoverBackground()
		first, last, err := session.FunctionLines(ctx, path, name)
		a.update(func() {
			switch {
			case generation != a.generation || errors.Is(err, context.Canceled):
			case errors.Is(err, repository.ErrNoSuchFunction):
				a.notify("warning", functionHistoryLabel, tr("No function found here. Put the cursor inside a function, or on its name."))
			case err != nil:
				a.notify("error", functionHistoryLabel, safeError(err))
			default:
				a.openLineHistoryAt(path, first, last, "")
			}
		})
	}()
}
