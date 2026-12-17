// Package cli parses the command line into a command the dispatcher can
// execute. It performs no I/O beyond reading os.Args.
package cli

import (
	"flag"
	"fmt"
	"io"
	"strings"
)

// Command is a parsed invocation.
type Command struct {
	// Name is the resolved subcommand: cd, clone, worktree, pr, init, rename,
	// delete, or help.
	Name string

	// Args are the positional arguments left after flag parsing.
	Args []string

	// Path overrides the tries bucket.
	Path string

	// NoColors forces monochrome output.
	NoColors bool

	// PrintFrame renders a single frame and exits instead of running the
	// interactive selector. It is a debugging affordance.
	PrintFrame bool
}

// Query returns the free-text filter for the selector commands.
func (c Command) Query() string {
	if len(c.Args) == 0 {
		return ""
	}
	return c.Args[0]
}

// Parse reads arguments, which should exclude the program name.
func Parse(args []string, stderr io.Writer) (Command, error) {
	var c Command

	fs := flag.NewFlagSet("try-go", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&c.Path, "path", "", "tries bucket")
	fs.BoolVar(&c.NoColors, "no-colors", false, "disable colour output")
	fs.BoolVar(&c.PrintFrame, "print-frame", false, "render one frame and exit")

	// A leading subcommand may appear anywhere, but the flag parser needs to
	// see only flags, so they are split out first.
	positional, flags, err := splitFlags(args)
	if err != nil {
		fmt.Fprintln(stderr, err)
		fs.Usage()
		return c, err
	}
	if err := fs.Parse(flags); err != nil {
		return c, err
	}

	c.Args = positional
	var consumed int
	c.Name, consumed = resolveName(positional)
	if consumed > 0 {
		c.Args = positional[consumed:]
	}

	return c, nil
}

// splitFlags separates flag arguments from positional ones. The flag
// package stops at the first non-flag argument, so "clone --path /x repo"
// would otherwise lose the --path.
func splitFlags(args []string) (positional, flags []string, err error) {
	// Flags that take a value need the value to follow them.
	valueFlags := map[string]bool{"path": true}

	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--":
			positional = append(positional, args[i+1:]...)
			return positional, flags, nil

		case a == "-":
			// A lone dash is not a flag. It is the conventional way to
			// name standard input, and here it is an ordinary name:
			// treating it as a flag would swallow every flag after it.
			positional = append(positional, a)

		case strings.HasPrefix(a, "-"):
			flags = append(flags, a)
			name := strings.TrimLeft(a, "-")
			// A value flag takes the next argument as its value, but
			// only when that argument is not itself a flag. "--path
			// --no-colors" is a missing value, not a bucket called
			// "--no-colors". The flag package would take the next
			// argument either way, so the refusal has to happen here.
			if valueFlags[name] {
				if i+1 >= len(args) || looksLikeFlag(args[i+1]) {
					return nil, nil, fmt.Errorf("flag needs an argument: -%s", name)
				}
				flags = append(flags, args[i+1])
				i++
			}

		default:
			positional = append(positional, a)
		}
	}
	return positional, flags, nil
}

// looksLikeFlag reports whether an argument is a flag rather than a value.
// A lone dash is not one: it names a thing, not an option.
func looksLikeFlag(a string) bool {
	return len(a) > 1 && strings.HasPrefix(a, "-")
}

// resolveName maps the first positional argument onto a subcommand and
// reports how many arguments it consumed.
//
// A first argument that is not a known subcommand is a search query, which
// becomes an implicit "cd". Consumed stays 0 in that case so the query is
// not mistaken for a subcommand name and dropped.
func resolveName(positional []string) (name string, consumed int) {
	if len(positional) == 0 {
		return "cd", 0
	}
	switch positional[0] {
	case "cd", "clone", "worktree", "pr", "init", "rename", "delete":
		return positional[0], 1
	}
	return "cd", 0
}
