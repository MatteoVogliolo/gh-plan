package main

import (
	"fmt"
	"io"
	"strings"
)

// ansi maps the colors of a project's single-select options to terminal colors.
var ansi = map[string]string{
	"GRAY":   "90",
	"BLUE":   "34",
	"GREEN":  "32",
	"YELLOW": "33",
	"ORANGE": "38;5;208",
	"RED":    "31",
	"PINK":   "38;5;205",
	"PURPLE": "35",
}

// WriteOutline writes the view as text, one section per level.
// Each issue takes two lines: its ref and state, then its title, so a narrow terminal wraps only the end of the title.
// With color, the headings are bold and each status has the color that the project gives it.
func (v View) WriteOutline(w io.Writer, color bool) error {
	paint := func(code, s string) string {
		if !color || code == "" || s == "" {
			return s
		}
		return "\x1b[" + code + "m" + s + "\x1b[0m"
	}
	var b strings.Builder
	for l, issues := range v.Levels {
		if l > 0 {
			b.WriteString("\n")
		}
		b.WriteString(paint("1", levelName(l)) + "\n")
		for _, i := range issues {
			var facts []string
			if i.Status != "" {
				facts = append(facts, paint(ansi[i.Color], i.Status))
			}
			if !i.InProject {
				facts = append(facts, "outside the project")
			}
			if blockers := v.plan.directBlockers(i); len(blockers) > 0 {
				refs := make([]string, len(blockers))
				for k, r := range blockers {
					refs[k] = r.Short(v.owner)
				}
				facts = append(facts, "after "+strings.Join(refs, " and "))
			}
			if n := v.waiting[i.Ref]; n > 0 {
				facts = append(facts, fmt.Sprintf("%d waiting", n))
			}
			fmt.Fprintf(&b, "  %s  %s\n    %s\n", i.Ref.Short(v.owner), strings.Join(facts, ", "), i.Title)
		}
	}
	if v.Hidden > 0 {
		fmt.Fprintf(&b, "\nLater: %s. Run gh plan --all to see them.\n", moreIssues(v.Hidden))
	}
	_, err := io.WriteString(w, b.String())
	return err
}
