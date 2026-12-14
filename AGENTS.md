# AGENTS.md

[한국어](AGENTS.ko.md)

- Read [PRINCIPLES.md](PRINCIPLES.md) first, then the specification of the part that changes in `docs/spec/`.
- A change starts from a row of [the checklist](docs/plans/first-version/checklist.md), and its commit names the row.
- A commit message is `type(scope): Subject (#T1.2)`. The type is feat, fix, docs, style, refactor, test or chore. The subject has at most 50
  characters and starts with a capital letter. The body is wrapped at 72 characters and tells the reason.
- `make hooks` installs the checks of commits, and `make check` runs all checks of documents, sources and messages.
- Sources, messages and documents are English. Each document of this project has a Korean twin, `<name>.ko.md`.
- `contracts/a2ui` and `contracts/layout` come from other projects and stay unchanged.
