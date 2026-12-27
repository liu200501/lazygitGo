// Package conptyassets carries Microsoft Terminal's ConPTY host inside the
// executable, so a single-file build has the newer OpenConsole even without
// the files unpacked beside it.
package conptyassets

import _ "embed"

// Version names the Microsoft.Windows.Console.ConPTY release the files come
// from, and the folder they are unpacked into.
const Version = "1.25.260930003"

//go:embed conpty.dll
var ConPTYDLL []byte

//go:embed OpenConsole.exe
var OpenConsoleEXE []byte

//go:embed ConPTY-LICENSE.txt
var License []byte
