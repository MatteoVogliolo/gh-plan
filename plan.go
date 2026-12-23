package main

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

// Ref names an issue by its repository, written <owner>/<name>, and its number.
type Ref struct {
	Repo   string
	Number int
}

// Short writes the ref as <name>#<number> when the repository belongs to owner, and as <owner>/<name>#<number> otherwise.
func (r Ref) Short(owner string) string {
	repo := r.Repo
	if o, name, _ := strings.Cut(repo, "/"); o == owner {
		repo = name
	}
	return fmt.Sprintf("%s#%d", repo, r.Number)
}

func compareRefs(a, b Ref) int {
	return cmp.Or(cmp.Compare(a.Repo, b.Repo), cmp.Compare(a.Number, b.Number))
}

// Issue is one issue of the plan.
// An issue outside the project is in the plan only because it blocks an issue of the project.
type Issue struct {
	Ref   Ref
	Title string
	URL   string
	// Status is the value of the project's Status field, and Color is the color that the project gives that value, such as GREEN.
	Status    string
	Color     string
	Open      bool
	InProject bool
	BlockedBy []Ref
}

// Plan holds the issues of a project and the issues that block them, by ref.
type Plan map[Ref]*Issue

// openBlockers returns the open issues that block the issue.
func (plan Plan) openBlockers(i *Issue) []Ref {
	var refs []Ref
	for _, r := range i.BlockedBy {
		if plan[r].Open {
			refs = append(refs, r)
		}
	}
	return refs
}

// Waiting counts, for each open issue, the open issues that wait on it, directly or through other issues.
func (plan Plan) Waiting() map[Ref]int {
	blocks := map[Ref][]Ref{}
	for _, i := range plan {
		if i.Open {
			for _, b := range plan.openBlockers(i) {
				blocks[b] = append(blocks[b], i.Ref)
			}
		}
	}
	counts := map[Ref]int{}
	for ref, i := range plan {
		if !i.Open {
			continue
		}
		seen := map[Ref]bool{}
		stack := slices.Clone(blocks[ref])
		for len(stack) > 0 {
			r := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if seen[r] {
				continue
			}
			seen[r] = true
			stack = append(stack, blocks[r]...)
		}
		counts[ref] = len(seen)
	}
	return counts
}

// Levels gives each open issue the length of its longest chain of open blockers.
// Level 0 holds the issues that no open issue blocks, and level 1 the issues that wait only on level 0.
func (plan Plan) Levels() map[Ref]int {
	levels := map[Ref]int{}
	onPath := map[Ref]bool{}
	var level func(r Ref) int
	level = func(r Ref) int {
		if l, ok := levels[r]; ok {
			return l
		}
		// A cycle of links has no first issue, so an issue met again on its own path counts as level 0.
		if onPath[r] {
			return 0
		}
		onPath[r] = true
		l := 0
		for _, b := range plan.openBlockers(plan[r]) {
			l = max(l, level(b)+1)
		}
		onPath[r] = false
		levels[r] = l
		return l
	}
	for r, i := range plan {
		if i.Open {
			level(r)
		}
	}
	return levels
}

// reachesIndirectly reports whether the open issue from blocks the open issue to through at least one other open issue.
func (plan Plan) reachesIndirectly(from, to Ref) bool {
	seen := map[Ref]bool{}
	var stack []Ref
	for _, r := range plan.openBlockers(plan[to]) {
		if r != from {
			stack = append(stack, r)
		}
	}
	for len(stack) > 0 {
		r := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if r == from {
			return true
		}
		if seen[r] {
			continue
		}
		seen[r] = true
		stack = append(stack, plan.openBlockers(plan[r])...)
	}
	return false
}

// directBlockers returns the open issues that block the issue with no other open issue between them.
// A blocker that also blocks the issue through a longer path adds nothing to the order, so the outputs leave it out.
func (plan Plan) directBlockers(i *Issue) []Ref {
	var refs []Ref
	for _, r := range plan.openBlockers(i) {
		if !plan.reachesIndirectly(r, i.Ref) {
			refs = append(refs, r)
		}
	}
	slices.SortFunc(refs, compareRefs)
	return refs
}

// horizon is the last level that the default view shows: now and next.
const horizon = 1

// View is the part of the plan that one output shows.
type View struct {
	plan    Plan
	owner   string
	waiting map[Ref]int
	// Levels holds the shown issues by level, with the issues that the most open issues wait on first.
	Levels [][]*Issue
	shown  map[Ref]bool
	// Hidden counts the open issues beyond the horizon, which the view leaves out.
	Hidden int
}

// View selects the open issues up to the horizon, or every open issue when all is true.
func (plan Plan) View(owner string, all bool) View {
	v := View{plan: plan, owner: owner, waiting: plan.Waiting(), shown: map[Ref]bool{}}
	levels := plan.Levels()
	refs := make([]Ref, 0, len(levels))
	for r := range levels {
		refs = append(refs, r)
	}
	slices.SortFunc(refs, func(a, b Ref) int {
		return cmp.Or(cmp.Compare(v.waiting[b], v.waiting[a]), compareRefs(a, b))
	})
	for _, r := range refs {
		l := levels[r]
		if !all && l > horizon {
			v.Hidden++
			continue
		}
		for len(v.Levels) <= l {
			v.Levels = append(v.Levels, nil)
		}
		v.Levels[l] = append(v.Levels[l], plan[r])
		v.shown[r] = true
	}
	return v
}

// levelName names a level of the view.
func levelName(l int) string {
	switch l {
	case 0:
		return "Now"
	case 1:
		return "Next"
	}
	return fmt.Sprintf("Step %d", l+1)
}

// moreIssues counts the issues beyond the horizon in words.
func moreIssues(n int) string {
	if n == 1 {
		return "1 more issue"
	}
	return fmt.Sprintf("%d more issues", n)
}
