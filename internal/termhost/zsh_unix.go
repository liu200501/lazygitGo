//go:build !windows

package termhost

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// markPrompts has zsh mark its prompts and report its folder, as the terminal
// plugin has the shells it starts itself do. It returns the environment to
// start the shell with and what removes the file made for it. fish does both by
// itself; one told to leave its prompt alone as the size changes
// (fish_handle_reflow) must keep it, and counts as without marks.
func markPrompts(shell string, environment []string) ([]string, func(), bool) {
	switch filepath.Base(shell) {
	case "zsh":
	case "fish":
		return environment, nil, !slices.ContainsFunc(environment, func(entry string) bool {
			value, ok := strings.CutPrefix(entry, "fish_handle_reflow=")
			return ok && value != "1"
		})
	default:
		return environment, nil, false
	}
	dir, err := os.MkdirTemp("", "lazygitgo-zsh-")
	if err != nil {
		return environment, nil, false
	}
	tidy := func() { _ = os.RemoveAll(dir) }
	if err := os.WriteFile(filepath.Join(dir, ".zshenv"), []byte(zshIntegration), 0o600); err != nil {
		tidy()
		return environment, nil, false
	}
	marked := make([]string, 0, len(environment)+2)
	for _, entry := range environment {
		if value, ok := strings.CutPrefix(entry, "ZDOTDIR="); ok {
			entry = "MYGO_TERMINAL_ZDOTDIR=" + value
		} else if strings.HasPrefix(entry, "MYGO_TERMINAL_ZDOTDIR=") {
			continue
		}
		marked = append(marked, entry)
	}
	return append(marked, "ZDOTDIR="+dir), tidy, true
}

// zshIntegration is the terminal plugin's own (plugins/terminal,
// shell_integration.go), which it does not export: keep the two alike.
const zshIntegration = `if (( ${+MYGO_TERMINAL_ZDOTDIR} )); then
  export ZDOTDIR=$MYGO_TERMINAL_ZDOTDIR
  unset MYGO_TERMINAL_ZDOTDIR
else
  unset ZDOTDIR
fi
[[ ! -r ${ZDOTDIR-$HOME}/.zshenv ]] || source -- "${ZDOTDIR-$HOME}/.zshenv"
[[ -o interactive ]] || return

typeset -gi __p9k_force_term_shell_integration=1

_mygo_report_dir() {
  emulate -L zsh
  (( ZSH_SUBSHELL == 0 )) && [[ -t 1 ]] || return 0
  local url= ch hex LC_ALL= LC_CTYPE=C
  local -i i
  for (( i = 1; i <= ${#PWD}; i++ )); do
    ch=$PWD[i]
    if [[ $ch == [-/._~A-Za-z0-9] ]]; then
      url+=$ch
    else
      printf -v hex '%%%02X' "'$ch"
      url+=$hex
    fi
  done
  printf '\e]7;file://%s%s\a' "$HOST" "$url"
}
_mygo_mark_prompt() {
  local code=$?
  emulate -L zsh
  if ! zle; then
    # Without a code when no command ran: at the first prompt, and after
    # an empty or interrupted line.
    if (( _mygo_command_ran )); then
      printf '\e]133;D;%d\a' $code
    else
      printf '\e]133;D\a'
    fi
    _mygo_command_ran=0
  fi
  _mygo_report_dir
  [[ -o promptpercent ]] || return
  local start=$'%{\e]133;A;cl=line;redraw=1\a%}' input=$'%{\e]133;B\a%}'
  local continuation=$'%{\e]133;P;k=s\a%}'
  if [[ $PS1 != *$'\e]133;'* ]]; then
    PS1=$start${PS1//$'\n'/$'\n'$continuation}$input
  fi
  [[ $PS2 == *$'\e]133;'* ]] || PS2=$continuation$PS2$input
}
typeset -gi _mygo_command_ran=0
_mygo_command_start() {
  _mygo_command_ran=1
  printf '\e]133;C\a'
}
_mygo_install_marks() {
  emulate -L zsh
  autoload -Uz add-zsh-hook
  add-zsh-hook -d precmd _mygo_install_marks
  add-zsh-hook precmd _mygo_mark_prompt
  add-zsh-hook preexec _mygo_command_start
  add-zsh-hook chpwd _mygo_report_dir
  _mygo_mark_prompt
}
typeset -ga precmd_functions
precmd_functions+=(_mygo_install_marks)
`
