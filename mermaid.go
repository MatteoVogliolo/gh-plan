package main

import (
	"fmt"
	"io"
	"slices"
	"strings"
)

// hexColors maps the colors of a project's single-select options to colors that read on a light and on a dark page.
var hexColors = map[string]string{
	"GRAY":   "#9198a1",
	"BLUE":   "#4493f8",
	"GREEN":  "#3fb950",
	"YELLOW": "#d29922",
	"ORANGE": "#db6d28",
	"RED":    "#f85149",
	"PINK":   "#db61a2",
	"PURPLE": "#ab7df8",
}

// mermaidHeader sets the layout of the flowchart and leaves the theme to the page.
// GitHub, and the page of gh plan --web, draw the flowchart with a light or a dark theme, which gives the text and the lines their colors.
const mermaidHeader = `---
config:
  layout: elk
  flowchart:
    curve: basis
    nodeSpacing: 18
    rankSpacing: 56
    wrappingWidth: 240
---
flowchart LR
`

// WriteMermaid writes the view as a Mermaid flowchart, inside a Markdown code block whose language is mermaid.
func (v View) WriteMermaid(w io.Writer) error {
	_, err := io.WriteString(w, "```mermaid\n"+v.flowchart(false)+"```\n")
	return err
}

// flowchart writes the view as a Mermaid flowchart.
// An arrow goes from an issue to an issue that it blocks, and only from a direct blocker, so the work flows from left to right with few lines.
// Each issue is tinted with the color that the project gives its status.
// An issue that no open issue blocks has a solid border, and an issue that waits on another issue has a dashed one.
// The issues beyond the horizon are one node, which the shown issues that block them point to.
// With links, each issue links to its page on GitHub, and the node of the issues beyond the horizon links to the view of every issue.
func (v View) flowchart(links bool) string {
	var b strings.Builder
	b.WriteString(mermaidHeader)

	classes := map[string][]string{}
	for _, issues := range v.Levels {
		for _, i := range issues {
			label := i.Ref.Short(v.owner)
			if i.Status != "" {
				label += ", " + i.Status
			}
			if !i.InProject {
				label += ", outside the project"
			}
			label = "<small>" + escapeLabel(label) + "</small><br/>" + escapeLabel(i.Title)
			fmt.Fprintf(&b, "  %s(\"%s\")\n", nodeID(i.Ref), label)
			color := i.Color
			if hexColors[color] == "" {
				color = "GRAY"
			}
			class := "ready_" + color
			if len(v.plan.openBlockers(i)) > 0 {
				class = "waiting_" + color
			}
			classes[class] = append(classes[class], nodeID(i.Ref))
			if links {
				fmt.Fprintf(&b, "  click %s href \"%s\" _blank\n", nodeID(i.Ref), escapeLabel(i.URL))
			}
		}
	}
	if v.Hidden > 0 {
		if links {
			fmt.Fprintf(&b, "  later[\"%s<br/><small>Show every issue</small>\"]\n", moreIssues(v.Hidden))
			b.WriteString("  click later href \"?all\" _self\n")
		} else {
			fmt.Fprintf(&b, "  later[\"%s<br/><small>gh plan --mermaid --all</small>\"]\n", moreIssues(v.Hidden))
		}
		classes["later"] = []string{"later"}
	}

	toLater := map[Ref]bool{}
	for _, i := range v.plan.sortedOpen() {
		for _, r := range v.plan.directBlockers(i) {
			switch {
			case !v.shown[r]:
			case v.shown[i.Ref]:
				fmt.Fprintf(&b, "  %s --> %s\n", nodeID(r), nodeID(i.Ref))
			case !toLater[r]:
				toLater[r] = true
				fmt.Fprintf(&b, "  %s -.-> later\n", nodeID(r))
			}
		}
	}

	names := make([]string, 0, len(classes))
	for name := range classes {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		kind, color, _ := strings.Cut(name, "_")
		hex := hexColors[color]
		switch kind {
		case "ready":
			fmt.Fprintf(&b, "  classDef %s fill:%s33,stroke:%s,stroke-width:2px\n", name, hex, hex)
		case "waiting":
			fmt.Fprintf(&b, "  classDef %s fill:%s14,stroke:%s,stroke-width:1px,stroke-dasharray:5 4\n", name, hex, hex)
		case "later":
			fmt.Fprintf(&b, "  classDef later fill:transparent,stroke:%s,stroke-dasharray:4 3\n", hexColors["GRAY"])
		}
		fmt.Fprintf(&b, "  class %s %s\n", strings.Join(classes[name], ","), name)
	}
	return b.String()
}

// sortedOpen returns the open issues of the plan, ordered by ref.
func (plan Plan) sortedOpen() []*Issue {
	var issues []*Issue
	for _, i := range plan {
		if i.Open {
			issues = append(issues, i)
		}
	}
	slices.SortFunc(issues, func(a, b *Issue) int { return compareRefs(a.Ref, b.Ref) })
	return issues
}

// nodeID turns a ref into a Mermaid node ID, which holds only letters, digits, and underscores.
func nodeID(r Ref) string {
	id := []rune(fmt.Sprintf("%s_%d", r.Repo, r.Number))
	for k, c := range id {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9') {
			id[k] = '_'
		}
	}
	return string(id)
}

// escapeLabel writes the characters that Mermaid or HTML would read as markup as Mermaid entities.
func escapeLabel(s string) string {
	return strings.NewReplacer(`"`, "#quot;", "<", "#lt;", ">", "#gt;").Replace(s)
}
