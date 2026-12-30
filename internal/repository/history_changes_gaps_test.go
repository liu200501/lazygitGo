package repository

import (
	"encoding/binary"
	"runtime"
	"testing"
	"unicode/utf16"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/korean"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
)

// A search of a file or folder follows it back through renames, on every
// branch.
func TestHistoryChangeSearchFollowsRenames(t *testing.T) {
	t.Parallel()
	_, git, commit, search := edgeRepo(t)
	body := "one\ntwo\nthree\nfour\nfive\nsix\nseven\neight\n"
	commit("old/a.c", body+"needle(1);\n", "written")
	git("mv", "old/a.c", "old/b.c")
	git("commit", "-qm", "renamed")
	commit("old/b.c", body+"needle(2);\n", "edited as b")
	git("checkout", "-qb", "side")
	git("mv", "old/b.c", "old/c.c")
	git("commit", "-qm", "renamed on a branch")
	commit("old/c.c", body+"needle(3);\n", "edited as c")
	git("checkout", "-q", "main")
	commit("other", "x\n", "other")
	git("merge", "-q", "--no-ff", "side", "-m", "merge side")
	git("mv", "old", "new")
	git("commit", "-qm", "folder moved")
	commit("new/c.c", body+"needle(3);\nneedle(4);\n", "edited after the move")
	commit("new/unrelated.c", "needle(9);\n", "another file")
	all := []string{"written", "edited as b", "edited as c", "edited after the move"}
	for _, path := range []string{"new/c.c", "new"} {
		for _, ignore := range []bool{false, true} {
			want := all
			if path == "new" {
				want = append([]string{"another file"}, all...)
			}
			expectHits(t, path, search(HistoryChangeQuery{Text: "needle(", Path: path, IgnoreSpace: ignore}), want...)
		}
	}
}

func utf16Bytes(text string, order binary.ByteOrder) string {
	out := []byte{0xff, 0xfe}
	if order == binary.BigEndian {
		out = []byte{0xfe, 0xff}
	}
	for _, unit := range utf16.Encode([]rune(text)) {
		pair := make([]byte, 2)
		order.PutUint16(pair, unit)
		out = append(out, pair...)
	}
	return string(out)
}

// Code in the encodings older projects keep is found like code in UTF-8.
func TestHistoryChangeSearchReadsOtherEncodings(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, text string
		encode     func(string) string
	}{
		{name: "utf8", text: "中文提示"},
		{name: "gbk", text: "中文提示", encode: legacy(simplifiedchinese.GBK)},
		{name: "big5", text: "繁體中文", encode: legacy(traditionalchinese.Big5)},
		// 表 ends in the byte of a backslash and ソ too.
		{name: "sjis", text: "表示ソート", encode: legacy(japanese.ShiftJIS)},
		{name: "eucjp", text: "日本語の表示", encode: legacy(japanese.EUCJP)},
		{name: "euckr", text: "한국어 표시", encode: legacy(korean.EUCKR)},
		{name: "latin1", text: "café crème", encode: legacy(charmap.Windows1252)},
		{name: "utf16le", text: "hello, 世界", encode: func(s string) string { return utf16Bytes(s, binary.LittleEndian) }},
		{name: "utf16be", text: "hello, 世界", encode: func(s string) string { return utf16Bytes(s, binary.BigEndian) }},
		{name: "utf16ascii", text: "a.b(c[0])", encode: func(s string) string { return utf16Bytes(s, binary.LittleEndian) }},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			// Git on Windows cannot be handed bytes that are not UTF-8, so
			// these encodings are not searched there.
			switch test.name {
			case "gbk", "big5", "sjis", "eucjp", "euckr", "latin1":
				if runtime.GOOS == "windows" {
					t.Skip("legacy encodings are not searched on Windows")
				}
			}
			_, _, commit, search := edgeRepo(t)
			encode := test.encode
			if encode == nil {
				encode = func(s string) string { return s }
			}
			file := func(line, subject string) { commit("f", encode("top\r\n"+line+"\r\nend\r\n"), subject) }
			file("say = \""+test.text+"\";", "added")
			file("say = \""+test.text+"\"; // note", "line edited")
			file("say = none;", "removed")
			for _, ignore := range []bool{false, true} {
				expectHits(t, "lines", search(HistoryChangeQuery{Text: test.text, IgnoreSpace: ignore}), "added", "line edited", "removed")
				expectHits(t, "count", search(HistoryChangeQuery{Text: test.text, Occurrences: true, IgnoreSpace: ignore}), "added", "removed")
				expectHits(t, "two lines", search(HistoryChangeQuery{Text: "top\nsay = \"" + test.text, Occurrences: true, IgnoreSpace: ignore}), "added", "removed")
				expectHits(t, "absent", search(HistoryChangeQuery{Text: test.text + "zz", IgnoreSpace: ignore}))
			}
			expectHits(t, "spaced anew", search(HistoryChangeQuery{Text: "say=\"" + test.text + "\"", IgnoreSpace: true, Occurrences: true}), "added", "removed")
		})
	}
}

func legacy(e encoding.Encoding) func(string) string {
	return func(text string) string {
		out, err := e.NewEncoder().String(text)
		if err != nil {
			panic(err)
		}
		return out
	}
}

// Text of ordinary files must not be taken for UTF-16.
func TestHistoryChangeSearchUTF16PatternsSpareOtherText(t *testing.T) {
	t.Parallel()
	_, _, commit, search := edgeRepo(t)
	commit("a", "axbxc\na b c\na\tb\tc\n中a中b中c中\n", "near misses")
	commit("b", "abc\n", "real")
	expectHits(t, "abc", search(HistoryChangeQuery{Text: "abc"}), "real")
	expectHits(t, "abc count", search(HistoryChangeQuery{Text: "abc", Occurrences: true}), "real")
}
