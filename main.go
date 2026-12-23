// Command gh-plan is a gh extension that reads the issues of a GitHub project and the "blocked by" links between them.
// It shows the open issues in the order that the links allow, as text or as a Mermaid flowchart.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
)

const usage = `Usage: gh plan [--all] [--mermaid] [--project <owner>/<number>]

Shows the open issues of a GitHub project in the order that their "blocked by" links allow.
Now lists the issues that no open issue blocks, and Next the issues that wait only on those.

Flags:
  --all       Show every open issue, beyond now and next.
  --mermaid   Print a Mermaid flowchart, inside a Markdown code block, instead of text.
  --project   The project, written <owner>/<number>.
              Without it, gh plan uses the one open project linked to the repository of the current folder.
`

func main() {
	if err := run(os.Args[1:], os.Stdout, colorOutput()); err != nil {
		fmt.Fprintln(os.Stderr, "gh plan:", err)
		os.Exit(1)
	}
}

// colorOutput reports whether the output goes to a terminal and NO_COLOR is unset, as https://no-color.org asks.
func colorOutput() bool {
	if os.Getenv("NO_COLOR") != "" {
		return false
	}
	info, err := os.Stdout.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

func run(args []string, w io.Writer, color bool) error {
	if len(args) > 0 && args[0] == "help" {
		fmt.Fprint(w, usage)
		return nil
	}
	flags := flag.NewFlagSet("gh plan", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	all := flags.Bool("all", false, "")
	mermaid := flags.Bool("mermaid", false, "")
	project := flags.String("project", "", "")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Fprint(w, usage)
			return nil
		}
		return fmt.Errorf("%w\n\n%s", err, usage)
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("unexpected argument %q\n\n%s", flags.Arg(0), usage)
	}

	p, err := findProject(*project)
	if err != nil {
		return err
	}
	plan, err := load(p)
	if err != nil {
		return err
	}
	view := plan.View(p.Owner, *all)
	if *mermaid {
		return view.WriteMermaid(w)
	}
	return view.WriteOutline(w, color)
}
