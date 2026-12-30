package repository

import (
	"context"
	"testing"
)

func TestFunctionLinesFindsADeclaration(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dir, git, write := lineHistoryRepo(t)
	write("f.c", "int first(void)", "{", "\treturn 1;", "}", "", "int second(void)", "{", "\treturn 2;", "}")
	git("add", ".")
	git("commit", "-m", "two functions")
	session := absorbSession(t, dir).(FunctionLinesSession)
	first, last, err := session.FunctionLines(ctx, "f.c", "second")
	if err != nil || first != 6 || last != 9 {
		t.Errorf("second: %d-%d, %v", first, last, err)
	}
	if _, _, err := session.FunctionLines(ctx, "f.c", "third"); err != ErrNoSuchFunction {
		t.Errorf("third: %v", err)
	}
}
