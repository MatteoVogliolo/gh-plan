# AGENTS.md

These are the instructions for AI coding agents that work on this repository. Claude Code reads this file because the repository has no `CLAUDE.md`.

- Read [README.md](README.md) first, then the issue of the current task, with `gh issue view <number>`.
- The owner makes every design decision. Propose the options with a recommendation, and wait for the owner's choice.
- The code is Go with its standard library only, and the Go version is pinned in `go.mod`. gh-plan makes every GitHub request through `gh`, so it adds no GitHub library and handles no token.
- gh-plan only reads. A command that would change issues, links, or project fields belongs in `gh` itself, not here.
- Before committing, run the checks that [Contribute](README.md#contribute) lists. They must pass.
- Text follows docs-style, which is `MatteoVogliolo/docs-style` on GitHub: full, plain sentences that describe the current state.
- Never use emoji in code, commit messages, or documentation.
