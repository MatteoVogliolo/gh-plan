<!-- vale Project.Headings = NO -->
<!-- The product name is lowercase. -->
# gh-plan
<!-- vale Project.Headings = YES -->

gh-plan is an extension of [`gh`](https://cli.github.com), the GitHub command-line tool, that shows the order of the work in a GitHub project. It reads the issues of the project and GitHub's "blocked by" links between them. It then shows the open issues in the order that the links allow, as text in the terminal, as a flowchart in the browser, or as a Mermaid flowchart for GitHub.

gh-plan only reads. The issues, their links, and the project's `Status` field are the plan, and you change them in GitHub as usual.

## Install

gh-plan needs `gh`, logged in to GitHub. Install the extension with the following command:

```bash
gh extension install MatteoVogliolo/gh-plan
```

Reading a project needs the `read:project` scope, which `gh auth login` does not ask for. Add it to your login once with the following command:

```bash
gh auth refresh --scopes read:project
```

To take the latest version, run `gh extension upgrade plan`.

## Choose the project

gh-plan works on one project, which it chooses in the following order:

1. When you pass `--project <owner>/<number>`, gh-plan uses that project. The owner and the number are those of the project's URL, `github.com/orgs/<owner>/projects/<number>` or `github.com/users/<owner>/projects/<number>`.
2. Otherwise, gh-plan uses the open project linked to the repository of the current folder. A repository is linked to a project from the "Projects" tab of the repository.
3. When the folder is not in a repository, or its repository is linked to no open project or to several, gh-plan stops and asks for `--project`.

## How gh-plan orders the issues

gh-plan gives each open issue a level, which is the length of its longest chain of open blockers. The levels have the following names:

- **Now** holds the issues that no open issue blocks, whatever their status. They are the issues without GitHub's Blocked icon, which a project view lists with the filter `-is:blocked`.
- **Next** holds the issues that wait only on issues of Now.
- **Step 3**, **Step 4**, and the levels after them follow the same rule.

By default, gh-plan shows Now and Next, and counts the other open issues without showing them. `--all` shows every level. Closed issues never appear, because they block nothing.

A blocking issue counts even when it belongs to another project, and gh-plan shows it as outside the project. When an issue is blocked both by another issue and through a longer path, gh-plan shows only the shorter link, because the longer path already gives the order.

Within a level, the issues that the most open issues wait on come first, because finishing them opens the most work.

## Read the plan in the terminal

The following command prints the plan as text:

```bash
gh plan
```

The output looks like the example below. Each issue takes two lines, so a narrow terminal wraps only the end of a title:

```text
Now
  api#14  In progress, 3 waiting
    Accounts can sign in with a passkey
  api#20  To do
    Rate limits on the public endpoints

Next
  api#15  To do, after api#14, 1 waiting
    Passkeys are stored per account
  web#31  To do, after api#14
    The settings page lists the passkeys

Later: 1 more issue. Run gh plan --all to see them.
```

The first line of an issue gives its status, the issues it waits on, and the number of open issues that wait on it. In a terminal, each status has the color that the project gives it. The output has no colors when it goes to a file or a pipe, or when the `NO_COLOR` environment variable is set.

## See the plan in the browser

The following command shows the plan as a flowchart in the browser:

```bash
gh plan --web
```

gh-plan serves the page itself, from a small web server that only this machine can reach, and opens the page in the browser that `gh` uses. Nothing is written to disk. The page works as follows:

- The flowchart fits the window and is centered, and it is never drawn larger than its actual size. The wheel, or a pinch on a touchpad, zooms around the pointer, and a drag moves the flowchart. Two buttons bring back the fitted view or the actual size.
- Each issue links to its page on GitHub, and the node of the issues that the view leaves out links to the view of every issue.
- The Reload button, or a reload of the page, reads the project again, so the flowchart is always current.
- When you close the page, gh-plan stops ten seconds later. You can also stop it with Ctrl-C.
- The address holds a random token, so other users of the machine and other sites can't read the page.

The browser loads [Mermaid](https://mermaid.js.org), the library that draws the flowchart, from [jsDelivr](https://www.jsdelivr.com), a public CDN that serves the files of the packages on npm. The flowchart itself comes only from gh-plan, so jsDelivr receives a request for a public file and never your issues. The page names one version of Mermaid and the hash of its file, and the browser refuses a copy that does not match the hash.

gh-plan opens the first browser that it finds in the following order: the `GH_BROWSER` environment variable, the `browser` setting of `gh`, the `BROWSER` environment variable, and then the default browser of the system. When it finds none, open the address that it prints.

## Draw the plan as a flowchart

The following command prints the plan as a Mermaid flowchart, inside a Markdown code block whose language is `mermaid`:

```bash
gh plan --mermaid
```

GitHub draws the flowchart when you paste the output in an issue, a comment, or a Markdown file. The following command writes the flowchart of every open issue into the body of an issue, so that anyone can see the plan on GitHub. It replaces the whole body, so use an issue that holds only the plan, and pin it:

```bash
gh plan --mermaid --all | gh issue edit <number> --body-file -
```

The flowchart follows the rules below:

- An arrow goes from an issue to an issue that it blocks, so the work flows from left to right.
- Each issue is tinted with the color of its status in the project. You change the colors in the settings of the project's `Status` field, and the board and the flowchart follow.
- An issue that no open issue blocks has a solid border. An issue that waits on another issue has a dashed border.
- The issues that the view leaves out are one dashed node, which the issues that block them point to.
- The flowchart sets no theme, so it follows the light or dark mode of the page.

The flowchart below is the one for the example of the preceding section:

```mermaid
---
config:
  layout: elk
  flowchart:
    curve: basis
    nodeSpacing: 18
    rankSpacing: 56
    wrappingWidth: 240
---
flowchart LR
  octo_api_14["<small>api#14, In progress</small><br/>Accounts can sign in with a passkey"]
  octo_api_20["<small>api#20, To do</small><br/>Rate limits on the public endpoints"]
  octo_api_15["<small>api#15, To do</small><br/>Passkeys are stored per account"]
  octo_web_31["<small>web#31, To do</small><br/>The settings page lists the passkeys"]
  later["1 more issue<br/><small>gh plan --mermaid --all</small>"]
  octo_api_14 --> octo_api_15
  octo_api_14 --> octo_web_31
  octo_api_15 --> later
  classDef later fill:transparent,stroke:#9198a1,stroke-dasharray:4 3
  class later later
  classDef ready_GRAY fill:#9198a133,stroke:#9198a1,stroke-width:2px
  class octo_api_20 ready_GRAY
  classDef ready_YELLOW fill:#d2992233,stroke:#d29922,stroke-width:2px
  class octo_api_14 ready_YELLOW
  classDef waiting_GRAY fill:#9198a114,stroke:#9198a1,stroke-width:1px,stroke-dasharray:5 4
  class octo_api_15,octo_web_31 waiting_GRAY
```

[mermaid-cli](https://github.com/mermaid-js/mermaid-cli) draws the flowchart as an image with the following commands. For Markdown input it numbers each image, so it writes `plan-1.svg`:

```bash
gh plan --mermaid > plan.md
mmdc -i plan.md -o plan.svg
```

## Contribute

The code is Go with its standard library only. gh-plan makes every GitHub request through the `gh` that runs it, so it uses the login of `gh` and needs no token of its own. The following commands run the checks, which the `check` workflow also runs on every pull request:

```bash
go test ./...
test -z "$(gofmt -l .)" && go vet ./...
```

To try a change, build the binary in the clone and install the clone as the extension:

```bash
go build && gh extension install .
```

To use another version of Mermaid on the page, change `mermaidScript` in `web.go`, and set `mermaidIntegrity` to the hash of the new file, which the following command prints:

```bash
curl -sL <the address of mermaidScript> | openssl dgst -sha384 -binary | openssl base64 -A
```

To release a version, push a tag such as `v1.2.0` on `main`. The `release` workflow builds the binaries for every platform with [gh-extension-precompile](https://github.com/cli/gh-extension-precompile) and attaches them to the release.
