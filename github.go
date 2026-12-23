package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

// gh runs a gh command and returns its standard output.
// gh sets GH_PATH to its own executable when it runs an extension, and the extension uses the login of that gh.
func gh(args ...string) ([]byte, error) {
	bin := os.Getenv("GH_PATH")
	if bin == "" {
		bin = "gh"
	}
	cmd := exec.Command(bin, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("gh %s: %s", strings.Join(args[:2], " "), msg)
	}
	return out, nil
}

// graphql runs a GraphQL query with string variables and decodes the data of the response into v.
func graphql(query string, vars map[string]string, v any) error {
	args := []string{"api", "graphql", "-f", "query=" + query}
	for k, val := range vars {
		args = append(args, "-f", k+"="+val)
	}
	out, err := gh(args...)
	if err != nil {
		return err
	}
	var resp struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(out, &resp); err != nil {
		return fmt.Errorf("decode the GraphQL response: %w", err)
	}
	return json.Unmarshal(resp.Data, v)
}

// Project names a GitHub project by its owner and number, as in the URL github.com/orgs/<owner>/projects/<number>.
type Project struct {
	Owner  string
	Number int
	ID     string
	Title  string
	URL    string
}

func (p Project) String() string {
	return p.Owner + "/" + strconv.Itoa(p.Number)
}

// parseProject reads a project written as <owner>/<number>.
func parseProject(s string) (Project, error) {
	owner, num, ok := strings.Cut(s, "/")
	n, err := strconv.Atoi(num)
	if !ok || owner == "" || err != nil || n < 1 {
		return Project{}, fmt.Errorf("project %q: write it as <owner>/<number>, for example octo-org/5", s)
	}
	return Project{Owner: owner, Number: n}, nil
}

// findProject returns the project named by the flag, or else the one open project linked to the current repository.
func findProject(flag string) (Project, error) {
	if flag != "" {
		p, err := parseProject(flag)
		if err != nil {
			return p, err
		}
		out, err := gh("project", "view", strconv.Itoa(p.Number), "--owner", p.Owner, "--format", "json", "--jq", `.id + "\t" + .title + "\t" + .url`)
		if err != nil {
			return p, err
		}
		fields := strings.SplitN(strings.TrimSpace(string(out)), "\t", 3)
		if len(fields) != 3 {
			return p, fmt.Errorf("project %s: unexpected answer from gh project view: %q", p, out)
		}
		p.ID, p.Title, p.URL = fields[0], fields[1], fields[2]
		return p, nil
	}

	out, err := gh("repo", "view", "--json", "owner,name", "--jq", `.owner.login + " " + .name`)
	if err != nil {
		return Project{}, fmt.Errorf("no --project given, and the current folder is not a GitHub repository: %w", err)
	}
	owner, name, _ := strings.Cut(strings.TrimSpace(string(out)), " ")

	var data struct {
		Repository struct {
			ProjectsV2 struct {
				Nodes []struct {
					ID     string `json:"id"`
					Number int    `json:"number"`
					Title  string `json:"title"`
					URL    string `json:"url"`
					Closed bool   `json:"closed"`
					Owner  struct {
						Login string `json:"login"`
					} `json:"owner"`
				} `json:"nodes"`
			} `json:"projectsV2"`
		} `json:"repository"`
	}
	const query = `query($owner: String!, $name: String!) {
  repository(owner: $owner, name: $name) {
    projectsV2(first: 20) {
      nodes { id number title url closed owner { ... on Organization { login } ... on User { login } } }
    }
  }
}`
	if err := graphql(query, map[string]string{"owner": owner, "name": name}, &data); err != nil {
		return Project{}, err
	}
	var open []Project
	for _, n := range data.Repository.ProjectsV2.Nodes {
		if !n.Closed {
			open = append(open, Project{Owner: n.Owner.Login, Number: n.Number, ID: n.ID, Title: n.Title, URL: n.URL})
		}
	}
	switch len(open) {
	case 1:
		return open[0], nil
	case 0:
		return Project{}, fmt.Errorf("%s/%s is linked to no open project: pass --project <owner>/<number>", owner, name)
	default:
		names := make([]string, len(open))
		for i, p := range open {
			names[i] = p.String()
		}
		return Project{}, fmt.Errorf("%s/%s is linked to several open projects, %s: pass --project <owner>/<number>", owner, name, strings.Join(names, ", "))
	}
}

// itemsQuery reads one page of a project's items, with the issues that block each one.
const itemsQuery = `query($id: ID!, $after: String) {
  node(id: $id) {
    ... on ProjectV2 {
      items(first: 100, after: $after) {
        pageInfo { hasNextPage endCursor }
        nodes {
          status: fieldValueByName(name: "Status") { ... on ProjectV2ItemFieldSingleSelectValue { name color } }
          content {
            ... on Issue {
              number title state url repository { nameWithOwner }
              blockedBy(first: 100) { nodes { number title state url repository { nameWithOwner } } }
            }
          }
        }
      }
    }
  }
}`

type issueNode struct {
	Number     int    `json:"number"`
	Title      string `json:"title"`
	State      string `json:"state"`
	URL        string `json:"url"`
	Repository struct {
		NameWithOwner string `json:"nameWithOwner"`
	} `json:"repository"`
}

type itemsPage struct {
	Node struct {
		Items struct {
			PageInfo struct {
				HasNextPage bool   `json:"hasNextPage"`
				EndCursor   string `json:"endCursor"`
			} `json:"pageInfo"`
			Nodes []struct {
				Status *struct {
					Name  string `json:"name"`
					Color string `json:"color"`
				} `json:"status"`
				Content *struct {
					issueNode
					BlockedBy struct {
						Nodes []issueNode `json:"nodes"`
					} `json:"blockedBy"`
				} `json:"content"`
			} `json:"nodes"`
		} `json:"items"`
	} `json:"node"`
}

// load reads every issue of the project, and every issue that blocks one of them, into a plan.
// Pull requests and draft items of the project have no number, and the plan leaves them out.
func load(p Project) (Plan, error) {
	plan := Plan{}
	vars := map[string]string{"id": p.ID}
	for {
		var page itemsPage
		if err := graphql(itemsQuery, vars, &page); err != nil {
			return nil, err
		}
		plan.add(page)
		info := page.Node.Items.PageInfo
		if !info.HasNextPage {
			return plan, nil
		}
		vars["after"] = info.EndCursor
	}
}

// add puts the issues of one page into the plan.
func (plan Plan) add(page itemsPage) {
	for _, item := range page.Node.Items.Nodes {
		c := item.Content
		if c == nil || c.Number == 0 {
			continue
		}
		issue := plan.put(c.issueNode)
		issue.InProject = true
		if item.Status != nil {
			issue.Status = item.Status.Name
			issue.Color = item.Status.Color
		}
		for _, b := range c.BlockedBy.Nodes {
			blocker := plan.put(b)
			issue.BlockedBy = append(issue.BlockedBy, blocker.Ref)
		}
	}
}

// put returns the plan's issue for a node, and adds it first if the plan does not hold it.
func (plan Plan) put(n issueNode) *Issue {
	ref := Ref{Repo: n.Repository.NameWithOwner, Number: n.Number}
	issue, ok := plan[ref]
	if !ok {
		issue = &Issue{Ref: ref}
		plan[ref] = issue
	}
	issue.Title = n.Title
	issue.URL = n.URL
	issue.Open = n.State == "OPEN"
	return issue
}
