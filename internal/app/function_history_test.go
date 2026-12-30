package app

import "testing"

func TestEnclosingFunctionTakesTheInnermost(t *testing.T) {
	symbol := func(kind, start, end, column int) languageServerDocumentSymbol {
		return languageServerDocumentSymbol{Kind: kind, Range: languageServerRange{
			Start: languageServerPosition{Line: start}, End: languageServerPosition{Line: end, Character: column}}}
	}
	symbols := []languageServerDocumentSymbol{
		symbol(5, 0, 30, 1), symbol(symbolKindMethod, 2, 20, 1), symbol(symbolKindFunction, 5, 9, 1), symbol(symbolKindFunction, 22, 25, 0),
	}
	for line, want := range map[int][2]int{3: {3, 21}, 6: {6, 10}, 10: {3, 21}, 24: {23, 25}, 25: {}, 29: {}} {
		first, last, ok := enclosingFunction(symbols, line)
		if ok != (want != [2]int{}) || ok && (first != want[0] || last != want[1]) {
			t.Errorf("line %d: %d-%d %v", line, first, last, ok)
		}
	}
}
