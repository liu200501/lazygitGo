package app

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// The words of a command for the terminals, read as herdr reads its own.

// cliCommand is a command and what it takes.
type cliCommand struct {
	name string
	// operands are what it needs, by name. The last may stand for more words.
	operands []string
	more     bool
	// optional says the last operand may be left out.
	optional bool
	// values are the options that take a value, and flags those that do not.
	values, flags []string
	// rest says that what follows "--" is for the program it starts.
	rest bool
	help          string
}

// cliArgs are the words given to a command.
type cliArgs struct {
	operands []string
	values   map[string][]string
	flags    map[string]bool
	rest     []string
}

func (c cliCommand) usage() string {
	line := "lazygitgo " + c.name
	for i, operand := range c.operands {
		if c.optional && i == len(c.operands)-1 {
			line += " [<" + operand + ">]"
			continue
		}
		line += " <" + operand + ">"
		if c.more && i == len(c.operands)-1 {
			line += "..."
		}
	}
	for _, option := range c.values {
		line += " [--" + option + " " + strings.ToUpper(option) + "]"
	}
	for _, flag := range c.flags {
		line += " [--" + flag + "]"
	}
	if c.rest {
		line += " [-- <argument>...]"
	}
	return line
}

// read takes the words apart. What looks like an option and is none of the
// command's is one of its texts, when it has one left to give after the first,
// which is what the command is for.
func (c cliCommand) read(words []string) (cliArgs, error) {
	args := cliArgs{values: map[string][]string{}, flags: map[string]bool{}}
	plain := false
	for at := 0; at < len(words); at++ {
		word := words[at]
		if plain || !strings.HasPrefix(word, "--") {
			args.operands = append(args.operands, word)
			// The words of a command to run are its own.
			plain = plain || c.more && len(args.operands) >= len(c.operands)-1
			continue
		}
		name, value, joined := strings.Cut(word[2:], "=")
		switch {
		case word == "--" && c.rest:
			args.rest, at = words[at+1:], len(words)
		case word == "--":
			plain = true
		case slices.Contains(c.values, name):
			if !joined {
				if at++; at >= len(words) {
					return args, fmt.Errorf("missing value for --%s", name)
				}
				value = words[at]
			}
			args.values[name] = append(args.values[name], value)
		case slices.Contains(c.flags, name) && !joined:
			args.flags[name] = true
		case len(args.operands) > 0 && len(args.operands) < len(c.operands):
			args.operands = append(args.operands, word)
		default:
			return args, fmt.Errorf("unexpected argument %s", word)
		}
	}
	needed := len(c.operands)
	if c.optional {
		needed--
	}
	switch given := len(args.operands); {
	case given < needed:
		return args, fmt.Errorf("missing <%s>", c.operands[given])
	case given > len(c.operands) && !c.more:
		return args, fmt.Errorf("unexpected argument %s", args.operands[len(c.operands)])
	}
	return args, nil
}

// last is the value given last for an option.
func (a cliArgs) last(option string) (string, bool) {
	given := a.values[option]
	if len(given) == 0 {
		return "", false
	}
	return given[len(given)-1], true
}

// choice is an option that takes one of some words, the first of which it is by
// itself.
func (a cliArgs) choice(option string, of ...string) (string, error) {
	value, given := a.last(option)
	if !given {
		return of[0], nil
	}
	if !slices.Contains(of, value) {
		return "", fmt.Errorf("invalid %s: %s (expected %s)", option, value, strings.Join(of, ", "))
	}
	return value, nil
}

// number is an option that takes one, -1 when it is not there.
func (a cliArgs) number(option string) (int, error) {
	value, given := a.last(option)
	if !given {
		return -1, nil
	}
	number, err := strconv.ParseInt(value, 10, 32)
	if err != nil || number < 0 {
		return 0, fmt.Errorf("invalid value for --%s: %s", option, value)
	}
	return int(number), nil
}

// timeout is when to give up, the zero time for never.
func (a cliArgs) timeout() (time.Time, error) {
	after, err := a.number("timeout")
	if err != nil || after < 0 {
		return time.Time{}, err
	}
	return time.Now().Add(time.Duration(after) * time.Millisecond), nil
}
