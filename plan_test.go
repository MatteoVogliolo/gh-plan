package main

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// page is a response of itemsQuery for a project of the owner octo.
// In the project, a closed issue blocks #2, #2 blocks #3 and #4, #3 blocks #4, and an open issue of another owner blocks #5.
// The project also holds a pull request, which has no number, and a draft item, which has no content.
const page = `{
  "node": {
    "items": {
      "pageInfo": { "hasNextPage": false, "endCursor": "x" },
      "nodes": [
        { "status": { "name": "Done", "color": "GREEN" }, "content": { "number": 1, "title": "One", "state": "CLOSED", "url": "u1", "repository": { "nameWithOwner": "octo/app" }, "blockedBy": { "nodes": [] } } },
        { "status": { "name": "In progress", "color": "YELLOW" }, "content": { "number": 2, "title": "Two", "state": "OPEN", "url": "u2", "repository": { "nameWithOwner": "octo/app" }, "blockedBy": { "nodes": [
          { "number": 1, "title": "One", "state": "CLOSED", "url": "u1", "repository": { "nameWithOwner": "octo/app" } } ] } } },
        { "status": null, "content": { "number": 3, "title": "Say \"three\" <now>", "state": "OPEN", "url": "u3", "repository": { "nameWithOwner": "octo/app" }, "blockedBy": { "nodes": [
          { "number": 2, "title": "Two", "state": "OPEN", "url": "u2", "repository": { "nameWithOwner": "octo/app" } } ] } } },
        { "status": { "name": "To do", "color": "GRAY" }, "content": { "number": 4, "title": "Four", "state": "OPEN", "url": "u4", "repository": { "nameWithOwner": "octo/lib" }, "blockedBy": { "nodes": [
          { "number": 2, "title": "Two", "state": "OPEN", "url": "u2", "repository": { "nameWithOwner": "octo/app" } },
          { "number": 3, "title": "Say \"three\" <now>", "state": "OPEN", "url": "u3", "repository": { "nameWithOwner": "octo/app" } } ] } } },
        { "status": { "name": "Blocked", "color": "RED" }, "content": { "number": 5, "title": "Five", "state": "OPEN", "url": "u5", "repository": { "nameWithOwner": "octo/app" }, "blockedBy": { "nodes": [
          { "number": 9, "title": "Nine", "state": "OPEN", "url": "u9", "repository": { "nameWithOwner": "other/tool" } } ] } } },
        { "status": { "name": "To do", "color": "GRAY" }, "content": { } },
        { "status": { "name": "To do", "color": "GRAY" }, "content": null }
      ]
    }
  }
}`

func testPlan(t *testing.T) Plan {
	t.Helper()
	var p itemsPage
	if err := json.Unmarshal([]byte(page), &p); err != nil {
		t.Fatal(err)
	}
	plan := Plan{}
	plan.add(p)
	return plan
}

func ref(repo string, n int) Ref { return Ref{Repo: repo, Number: n} }

func TestAddReadsIssuesAndTheirBlockers(t *testing.T) {
	plan := testPlan(t)
	if len(plan) != 6 {
		t.Fatalf("the plan holds %d issues, want 6", len(plan))
	}
	four := plan[ref("octo/lib", 4)]
	if four.Status != "To do" || four.Color != "GRAY" || !four.Open || !four.InProject || len(four.BlockedBy) != 2 {
		t.Errorf("octo/lib#4 = %+v", four)
	}
	nine := plan[ref("other/tool", 9)]
	if nine.InProject || !nine.Open {
		t.Errorf("other/tool#9 = %+v, want an open issue outside the project", nine)
	}
	if three := plan[ref("octo/app", 3)]; three.Status != "" || three.Color != "" {
		t.Errorf("octo/app#3 = %+v, want no status", three)
	}
}

func TestWaitingCountsIndirectIssuesOnce(t *testing.T) {
	waiting := testPlan(t).Waiting()
	want := map[Ref]int{
		ref("octo/app", 2):   2,
		ref("octo/app", 3):   1,
		ref("octo/lib", 4):   0,
		ref("other/tool", 9): 1,
	}
	for r, n := range want {
		if waiting[r] != n {
			t.Errorf("Waiting()[%v] = %d, want %d", r, waiting[r], n)
		}
	}
}

func TestLevelsFollowTheLongestChain(t *testing.T) {
	levels := testPlan(t).Levels()
	want := map[Ref]int{
		ref("octo/app", 2):   0,
		ref("other/tool", 9): 0,
		ref("octo/app", 3):   1,
		ref("octo/app", 5):   1,
		ref("octo/lib", 4):   2,
	}
	if len(levels) != len(want) {
		t.Errorf("Levels() = %v, want only the open issues", levels)
	}
	for r, l := range want {
		if levels[r] != l {
			t.Errorf("Levels()[%v] = %d, want %d", r, levels[r], l)
		}
	}
}

func TestLevelsEndOnACycle(t *testing.T) {
	a, b := ref("o/r", 1), ref("o/r", 2)
	plan := Plan{
		a: {Ref: a, Open: true, InProject: true, BlockedBy: []Ref{b}},
		b: {Ref: b, Open: true, InProject: true, BlockedBy: []Ref{a}},
	}
	if levels := plan.Levels(); len(levels) != 2 {
		t.Errorf("Levels() = %v, want a level for each issue", levels)
	}
}

func TestDirectBlockersLeaveOutIndirectOnes(t *testing.T) {
	plan := testPlan(t)
	got := plan.directBlockers(plan[ref("octo/lib", 4)])
	if !slices.Equal(got, []Ref{ref("octo/app", 3)}) {
		t.Errorf("directBlockers(octo/lib#4) = %v, want only octo/app#3", got)
	}
}

func TestViewStopsAtTheHorizon(t *testing.T) {
	plan := testPlan(t)
	near := plan.View("octo", false)
	if len(near.Levels) != 2 || near.Hidden != 1 {
		t.Errorf("the default view has %d levels and hides %d issues, want 2 and 1", len(near.Levels), near.Hidden)
	}
	all := plan.View("octo", true)
	if len(all.Levels) != 3 || all.Hidden != 0 {
		t.Errorf("the view of all has %d levels and hides %d issues, want 3 and 0", len(all.Levels), all.Hidden)
	}
}

func TestWriteOutline(t *testing.T) {
	var b strings.Builder
	if err := testPlan(t).View("octo", false).WriteOutline(&b, false); err != nil {
		t.Fatal(err)
	}
	want := `Now
  app#2  In progress, 2 waiting
    Two
  other/tool#9  outside the project, 1 waiting
    Nine

Next
  app#3  after app#2, 1 waiting
    Say "three" <now>
  app#5  Blocked, after other/tool#9
    Five

Later: 1 more issue. Run gh plan --all to see them.
`
	if b.String() != want {
		t.Errorf("WriteOutline wrote:\n%s\nwant:\n%s", b.String(), want)
	}
}

func TestWriteOutlinePaintsStatusesWithTheProjectColors(t *testing.T) {
	var b strings.Builder
	if err := testPlan(t).View("octo", false).WriteOutline(&b, true); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"\x1b[1mNow\x1b[0m", "\x1b[33mIn progress\x1b[0m", "\x1b[31mBlocked\x1b[0m"} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("the outline lacks %q:\n%s", want, b.String())
		}
	}
}

func TestWriteMermaid(t *testing.T) {
	var b strings.Builder
	if err := testPlan(t).View("octo", false).WriteMermaid(&b); err != nil {
		t.Fatal(err)
	}
	g := b.String()
	for _, want := range []string{
		"  layout: elk\n",
		"flowchart LR\n",
		`  octo_app_3("<small>app#3</small><br/>Say #quot;three#quot; #lt;now#gt;")`,
		`  other_tool_9("<small>other/tool#9, outside the project</small><br/>Nine")`,
		`  later["1 more issue<br/><small>gh plan --mermaid --all</small>"]`,
		"  octo_app_2 --> octo_app_3\n",
		"  other_tool_9 --> octo_app_5\n",
		"  octo_app_3 -.-> later\n",
		"  classDef ready_YELLOW fill:#d2992233,stroke:#d29922,stroke-width:2px\n",
		"  class octo_app_2 ready_YELLOW\n",
		"  class other_tool_9 ready_GRAY\n",
		"  class octo_app_3 waiting_GRAY\n",
		"  class octo_app_5 waiting_RED\n",
		"  class later later\n",
	} {
		if !strings.Contains(g, want) {
			t.Errorf("the flowchart lacks %q:\n%s", want, g)
		}
	}
	if !strings.HasPrefix(g, "```mermaid\n") || !strings.HasSuffix(g, "\n```\n") {
		t.Errorf("the flowchart is not one mermaid code block:\n%s", g)
	}
	for _, unwanted := range []string{"octo_app_1", "octo_lib_4", "octo_app_2 -.-> later"} {
		if strings.Contains(g, unwanted) {
			t.Errorf("the flowchart holds %q:\n%s", unwanted, g)
		}
	}
}

func TestParseProject(t *testing.T) {
	p, err := parseProject("octo-org/5")
	if err != nil || p.Owner != "octo-org" || p.Number != 5 {
		t.Errorf("parseProject(octo-org/5) = %+v, %v", p, err)
	}
	for _, bad := range []string{"", "octo-org", "/5", "octo-org/x", "octo-org/0"} {
		if _, err := parseProject(bad); err == nil {
			t.Errorf("parseProject(%q) gives no error", bad)
		}
	}
}
