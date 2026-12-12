# Design: credit a dependency scanner only for what it scans

**Status:** proposed
**Scope:** SCA (dependency scanning). Which of a repository's dependency graphs
each scanner actually checks, and what the report says about the rest.

## Problem

zanadir decides SCA coverage per language. If any enforcing scanner checks
JavaScript, every JavaScript dependency in the repository counts as checked.
In a monorepo that is often false.

loomio/loomio has two npm projects, `haraka/` and `vue/`, and three Ruby ones,
the root, `hotcell/` and `push-relay/`. Its only `npm audit` runs in
`haraka/`, and `bundle-audit check` reads the root `Gemfile.lock`. zanadir
reports JavaScript and Ruby as covered, so the main web app (`vue/`) and two
Ruby services are never audited, and the report says nothing.

This is not rare among the repositories we contact. In the 217 remote scans
from outreach batch 5, 25 repositories have an enforcing SCA tool that checks
one language (`npm audit`, `cargo audit`, `govulncheck` and the like). In 9 of
them (11 languages) that language has more than one dependency graph:

| Repository | Language | Dependency graphs |
|---|---|---|
| loomio/loomio | JavaScript, Ruby | `haraka/`, `vue/`; root, `hotcell/`, `push-relay/` |
| metadist/synaplan | JavaScript | 6, including `frontend/` and `cloudflare/` |
| licpp/BiliMusic-Desktop | JavaScript, Rust | root, `cloud-sync/`, `website/`; `src-tauri/`, `platforms/ohos/` |
| LanternOps/breeze | Rust | `apps/helper/src-tauri/`, `apps/viewer/src-tauri/` |
| MattJColes/lgtmaybe | Python | root, `services/github_app_identity/` |
| selkies-project/selkies | Rust | 9 |
| jessolmstead/greycard, leeguooooo/iphone-use, paimonsoror/telltaledns | Rust | root plus `fuzz/`, `tools/` or `experiments/` |

Not every extra graph is unscanned; some scanners do reach them. The point is
that zanadir doesn't know, and today it claims all of them.

A maintainer who tries zanadir after one of our issues judges it by whether
the first report is right. This is the largest remaining way it is wrong.

## What it would look like

```console
SCA is partial: npm audit checks only haraka/; vue/ (JavaScript) has no enforcing SCA check.
bundler-audit checks only the root Gemfile.lock; hotcell/ and push-relay/ (Ruby) have none.
```

JSON gains, per tool, the folders it was credited with (`"scopes": ["haraka"]`)
and, per weakness, the graphs left out. Both are new fields, so nothing that
reads today's JSON breaks.

## The unit: a dependency graph, not a folder

The first idea, one project per folder with a manifest, is wrong. Most
multi-folder repositories are workspaces: a root `Cargo.toml` with
`crates/*` members and one `Cargo.lock`, or `packages/*` under one root
`package-lock.json`. One `cargo audit` or `npm audit` at the root covers all of
them. Counting folders would invent gaps in exactly the repositories zanadir
gets right today. In the sample above it would have flagged 20 of 25.

So the unit is a **dependency graph**, which is what a scanner reads:

| Ecosystem | One graph per |
|---|---|
| JavaScript | `package-lock.json`, `yarn.lock`, `pnpm-lock.yaml`, `bun.lock` |
| Rust | `Cargo.lock` |
| Ruby | `Gemfile.lock` |
| Python | `poetry.lock`, `uv.lock`, `Pipfile.lock`; else a `requirements*.txt` or `pyproject.toml` with dependencies |
| PHP | `composer.lock` |
| Go | `go.mod` (`./...` stops at a nested module), unless a `go.work` lists it |

A manifest with no lockfile of its own inside a workspace belongs to the
nearest lockfile above it. Graphs are found by file name, so remote scans work
unchanged: they already keep every file's name. Folders that don't ship code
are skipped: `utils.IsDependencyDir`, hidden folders, and `fuzz`, `examples`,
`testdata`, `docs` and `benches` (see open question 2). A manifest that
declares no dependencies doesn't count, as today (`language.WithDependencies`).

## Where a scanner looks

For each enforcing finding of a language-scoped SCA rule, zanadir works out
the folder the command starts in and what the tool reads from there:

1. **Start folder:** the step's `working-directory` (GitHub Actions, already
   parsed into `Job.WorkingDirectory`), then any `cd` before the command. The
   script expander in `wrapper/` already follows `cd` within the repository;
   it would record the folder with each command instead of discarding it.
2. **Tool flags** that point elsewhere, kept in the rule catalogue next to
   `ecosystems`, so contributors can add them like any other rule field:
   `npm audit --prefix`, `bundle-audit check --gemfile-lock`, `pip-audit -r`,
   `govulncheck -C`, `cargo audit --file`, `cargo deny --manifest-path`,
   `composer audit --working-dir`.
3. **What the tool reads from there:** the graph that folder belongs to. That
   is the folder's own lockfile, or the workspace lockfile above it.

The rules for when zanadir isn't sure are the core of the design. **When in
doubt, credit the whole repository, as today.** Then the change can only remove
a false claim; it never invents a gap. Doubt includes:

- a folder that is an expression (`working-directory: ${{ matrix.dir }}`,
  `cd "$DIR"`) or lies outside the repository;
- a loop or a matrix over folders;
- a wrapper zanadir didn't expand (`make audit` with no Makefile, a script it
  can't read);
- any tool not scoped to a language (Trivy, Grype, OSV-Scanner, Snyk). They
  scan recursively by default and stay credited with everything. Narrowing
  them is out of scope.

## When the check runs: `paths:` filters (phase 2)

A workflow with `on: pull_request: paths: [haraka/**]` runs only when a pull
request touches `haraka/`. Even a scanner that reads the whole repository then
gates only those pull requests: a pull request that adds a vulnerable package
to `vue/` never triggers it. The effective scope is where the tool looks **and**
where the filter lets it run.

zanadir doesn't parse `paths` or `paths-ignore` yet; `models.Trigger` has no
field for them. Phase 2 adds them for GitHub Actions and intersects them with
the tool's scope. GitLab's `rules: changes:` is the same idea and can follow.

## Dependabot (phase 2)

Since #860, Dependabot's coverage is limited to the ecosystems `dependabot.yml`
lists. Each entry also names its `directory` or `directories`, so the same
graph scoping applies to the "Dependabot covers them" clause. Security updates
turned on in settings stay unrestricted, for the reason #860 gives.

## Interaction with existing features

- **Score:** unchanged. A category with a gap is still covered, at `partial`.
- **`--compare`, the PR guard and the hook:** a pull request that adds a new
  lockfile no scanner reads turns SCA from enforcing to partial, so it shows as
  a regression. That is arguably the most useful thing this design finds ("this
  PR adds `vue/package-lock.json` and nothing audits it"), but it is new noise
  for people already using the guard. See open question 1.
- **`fix`:** phase 3 can suggest the missing step for each graph left out,
  reusing the existing SCA snippet with `working-directory` set to its folder.
- **`UncoveredEcosystems`:** becomes the special case of a graph with no
  scanner at all. Its reason text stays for repositories with one graph per
  language, which is most of them, so most reports don't change.

## Testing

The 736-repository corpus can't test this: its copies hold CI files only, with
no manifests (#860 hit the same wall). Instead:

1. Unit tests for graph discovery and scope, table-driven like
   `TestAnalyseSCACoversDetectedLanguages`, including every "when in doubt"
   case above.
2. Remote scans of the 25 repositories in the sample, before and after. Every
   changed report is checked by hand against the repository, as #860 was. The
   target is no new false gap; a missed real one is acceptable.
3. The rest of the outreach pool (217 scans) as a check that repositories with
   one graph per language don't change.

## Phasing

1. **Graphs and start folders:** graph discovery, `working-directory` and `cd`,
   the catalogue's tool flags, language-scoped SCA rules, GitHub Actions
   first (the `cd` part works on every platform already). Report and JSON.
2. **When it runs, and Dependabot:** `paths` and `paths-ignore` for pull
   requests, `dependabot.yml` directories, GitLab `rules: changes:`.
3. **Fix:** a suggested step for each graph left out.

## Non-goals

- Other categories. Tests or linters that run on one folder are a real gap too,
  but their unit isn't as clear as a lockfile. Revisit after phase 1.
- Narrowing recursive scanners (Trivy, Grype, OSV-Scanner, Snyk).
- Reading lockfile contents to decide which graphs matter. Names only.
- Severity. "Which findings does it fail on" stays separate.

## Open questions

1. **Should a new unscanned graph count as a regression** in `--compare`, the
   PR guard and the hook? I'd say yes, with its own wording ("adds `vue/`'s
   dependencies, which no scanner reads"), because it is what the guard exists
   to catch. The alternative is reporting it without failing until people have
   seen it for a release.
2. **Which folders don't ship code?** Skipping `fuzz`, `examples`, `testdata`,
   `docs` and `benches` by name handles the Rust fuzz targets in the sample.
   But it's a guess, and `tools/` or `experiments/` are less clear. Skip only
   the conventional names, and list the rest.
3. **How many folders to name.** The report would name three and count the
   rest ("and 4 more"), like the unaudited-packages reason does.
