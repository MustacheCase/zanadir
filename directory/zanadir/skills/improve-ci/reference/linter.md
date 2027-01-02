# Linter

Generated from zanadir's rule catalogue by `go run ./tools/directoryref`. Do not edit by hand.

Tools for static code analysis to ensure code quality, maintainability, and best practices compliance.

## Recognised tools

### ESLint

- Rule `eslint-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `eslint`
- Matches:

  ```regex
  (?i)\beslint\b
  ```

### HTMLHint

- Rule `htmlhint-rule`, matched against a run command.
- Grep for: `htmlhint`
- Matches:

  ```regex
  (?im)^(?:(?:npx|bunx|pnpx|pnpm(?:\s+(?:exec|dlx))?|yarn(?:\s+(?:exec|dlx))?|npm\s+exec|bun\s+x)(?:\s+(?:--(?:\S*)|-\S+))*\s+)?(?:\S*/)?htmlhint(?:@\S+)?(?:\s|$)
  ```
- Advisory when the command matches (the fix is to remove what matched):

  ```regex
  (?:^|\s)--warn(?:\s|$)
  ```

### Pylint

- Rule `pylint-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `pylint`
- Matches:

  ```regex
  (?i)\bpylint\b
  ```

### Ruff

- Rule `ruff-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `ruff`
- Matches:

  ```regex
  (?i)\bruff\b
  ```

### python-type-checker-rule

- Rule `python-type-checker-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `mypy`, `pyright`, `check`, `basedpyright`, `pyrefly`, `pyrefly`
- Matches:

  ```regex
  (?i)\b(?:mypy|pyright)\b|(?:^|[\s/])(ty)(?:@[\w.-]+)?\s+check\b|(?:^|[\s/])(basedpyright)(?:@[\w.-]+)?(?:\s|$)|(?:^|[\s/])(pyrefly)(?:@[\w.-]+)?\s+check\b|^(?:facebook|meta)/(pyrefly)$
  ```
- Advisory when the command matches (the fix is to remove what matched):

  ```regex
  --exit-zero(?:\s|$)
  ```

### golangci-lint

- Rule `golangci-lint-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `golangci-lint`
- Matches:

  ```regex
  (?i)\bgolangci-lint\b
  ```

### revive

- Rule `revive-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `revive`
- Matches:

  ```regex
  (?:^|[\s/])revive(?:[\s:@/]|$)
  ```
- Exits 0 on findings unless the command matches; otherwise advisory:

  ```regex
  (?:^|\s)--?set_exit_status\b
  ```
- To make it fail the build, add `-set_exit_status`.
- Unknown, rather than advisory, when the command matches:

  ```regex
  (?:^|\s)--?config(?:[= ]|$)
  ```

### buildifier

- Rule `buildifier-rule`, matched against an action or image a step uses, or a run command.
- Grep for: `buildifier`
- Matches:

  ```regex
  (?:^|[\s/])buildifier(?:[\s@]|$)
  ```
- Not counted when the matched text also matches:

  ```regex
  (?i)^\s*(?:pre-commit|prek|bazel(?:isk)?)\b
  ```
- Advisory when the command matches (the fix is to remove what matched):

  ```regex
  (?:^|\s)--?format(?:[= ]|$)
  ```
- Exits 0 on findings unless the command matches; otherwise advisory:

  ```regex
  (?:^|\s)(?:--?mode[= ]+(?:check|diff)|--?lint[= ]+warn|-d)(?:\s|$)
  ```
- To make it fail the build, add `--mode=check`.
- Unknown, rather than advisory, when the command matches:

  ```regex
  (?:^|\s)--?config(?:[= ]|$)|\bBUILDIFIER_CONFIG=
  ```
- Unknown, rather than advisory, when the repository has `.buildifier.json`: it can set failing there.

### RuboCop

- Rule `rubocop-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `rubocop`
- Matches:

  ```regex
  (?i)\brubocop\b
  ```

### Flake8

- Rule `flake8-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `flake8`
- Matches:

  ```regex
  (?i)\bflake8\b
  ```

### Vulture

- Rule `vulture-rule`, matched against an action or image a step uses, or a run command.
- Grep for: `vulture`, `gtkacz/vulture-action`
- Matches:

  ```regex
  (?i)(?:^|[\s/])vulture(?:[\s@]|$)|(?i)(?:^|\s)gtkacz/vulture-action(?:[\s@]|$)
  ```

### interrogate

- Rule `interrogate-rule`, matched against an action or image a step uses, or a run command.
- Grep for: `interrogate`, `/python-interrogate-check`
- Matches:

  ```regex
  (?i)(?:^|[\s/])interrogate(?:\s|@|==|$)|(?i)(?:^|\s)[\w.-]+/python-interrogate-check(?:[\s@]|$)
  ```
- Advisory when the command matches (the fix is to remove what matched):

  ```regex
  (?:^|\s)(?:--fail-under[= ]+|-f[= ]?)0+(?:\.0+)?(?:\s|$)
  ```
- Advisory when its `fail-under` input is `0`.

### scalafix

- Rule `scalafix-rule`, matched against a run command.
- Grep for: `scalafix`, `scalafix`, `scalafix`, `mill`
- Matches:

  ```regex
  (?m)(?:^|\s)(?:\S*/)?sbtn?\s(?:[^\n]*[\s\x22\x27;+/:])?scalafix(?:All|Check|CheckAll)?(?:[\s\x22\x27;]|$)|^(?:\S*/)?scalafix(?:\s|$)|^(?:\S*/)?(?:cs|coursier)\s+launch\s+(?:-\S+\s+)*scalafix(?:[\s:]|$)|^(?:\S*/)?mill(?:w|\.bat)?(?:\s+-\S+(?:\s+\d+)?)*\s+(?:all\s(?:[^\n]*\s)?|[^\n]*\s\+\s+)?[\x22\x27]?(?:[^\s\x22\x27]*[.\]])?fix[\x22\x27]?(?:[\s+]|$)
  ```
- Exits 0 on findings unless the command matches; otherwise advisory:

  ```regex
  (?:^|[\s\x22\x27;+/:.\]])(?:scalafix(?:All)?(?::\S+)?|fix[\x22\x27]?)\s(?:[^;\x22\x27+\n]*\s)?--(?:check|test)(?:[\s\x22\x27;+]|$)|scalafixCheck
  ```
- Unknown, rather than advisory, when the command matches:

  ```regex
  scalafix|fix
  ```

### cargo-machete

- Rule `cargo-machete-rule`, matched against an action or image a step uses, or a run command.
- Grep for: `machete`, `cargo-machete`
- Matches:

  ```regex
  (?:^|[\s/])cargo\s+(?:\+\S+\s+)?machete(?:\s|$)|(?:^|[\s/])cargo-machete(?:[\s:@]|$)
  ```

### deptry

- Rule `deptry-rule`, matched against an action or image a step uses, or a run command.
- Grep for: `deptry`
- Matches:

  ```regex
  (?:^|[\s/])deptry(?:\s|$)
  ```

### cargo-udeps

- Rule `cargo-udeps-rule`, matched against a run command.
- Grep for: `cargo`, `cargo-udeps`, `udeps`
- Matches:

  ```regex
  (?m)(?:^|[\s/])cargo\s+(?:\+\S+\s+)?udeps(?:\s|$)|^cargo-udeps\s+udeps(?:\s|$)|^udeps(?:\s|$)
  ```

### cargo-shear

- Rule `cargo-shear-rule`, matched against a run command.
- Grep for: `cargo`, `cargo-shear`
- Matches:

  ```regex
  (?:^|[\s/])cargo\s+(?:\+\S+\s+)?shear(?:\s|$)|(?:^|[\s/])cargo-shear(?:\s|$)
  ```

### oxsecurity-super-linter-rule

- Rule `oxsecurity-super-linter-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `/super-linter`, `oxsecurity/`, `super-linter`, `megalinter/`, `mega-linter`
- Matches:

  ```regex
  (?i)((super-linter)/super-linter|oxsecurity/(megalinter)|(?:^|[\s/])github/(super-linter)(?:[\s:@/]|$)|megalinter/(megalinter)|nvuillam/(mega-linter))
  ```

### GitLab Code Quality

- Rule `gitlab-code-quality-template-rule`, matched against an action or image a step uses.
- Grep for: `code-quality.gitlab-ci.yml`
- Matches:

  ```regex
  (?i)^(?:jobs/)?code-quality\.gitlab-ci\.yml$
  ```

### Warnings Next Generation

- Rule `jenkins-record-issues-rule`, matched against an action or image a step uses.
- Grep for: `recordissues`
- Matches:

  ```regex
  (?i)^recordissues$
  ```

### php-static-analysis-rule

- Rule `php-static-analysis-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `hpstan`, `salm`
- Matches:

  ```regex
  (?i)\b(?:phpstan|psalm)\b
  ```

### clang-tidy

- Rule `clang-tidy-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `clang-tidy`
- Matches:

  ```regex
  (?i)\bclang-tidy\b
  ```

### cppcheck

- Rule `cppcheck-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `cppcheck`
- Matches:

  ```regex
  (?i)(?:^|[\s/])cppcheck(?:\.exe)?(?:\s|$)
  ```
- Not counted when the matched text also matches:

  ```regex
  (?i)(?:^|\s)--(?:doc|errorlist|filesdir)(?:\s|$)
  ```
- Exits 0 on findings unless the command matches; otherwise advisory:

  ```regex
  --error-exitcode=[\x22\x27]?-?0*[1-9]
  ```
- To make it fail the build, add `--error-exitcode=1`.
- Unknown, rather than advisory, when the command matches:

  ```regex
  --error-exitcode=[\x22\x27]?\$
  ```

### cpplint

- Rule `cpplint-rule`, matched against a workflow's name, or a run command.
- Grep for: `cpplint`
- Matches:

  ```regex
  (?i)(?:^|[\s/])cpplint(?:\.py)?(?:\s|$)
  ```

### cpplint

- Rule `cpplint-action-rule`, matched against an action or image a step uses.
- Grep for: `reviewdog/action-cpplint`
- Matches:

  ```regex
  (?i)^reviewdog/action-cpplint$
  ```
- Fails the build only when its `reviewdog_flags` input matches; otherwise advisory:

  ```regex
  (?i)^--?fail-on-error(?:=(?:true|t|1))?$|^--?fail-level=(?:any|info|warning|error)$
  ```
- To make it fail the build, add `-fail-level=error`.

### ShellCheck

- Rule `shellcheck-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `shellcheck`
- Matches:

  ```regex
  (?i)\bshellcheck\b
  ```

### yamllint

- Rule `yamllint-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `yamllint`
- Matches:

  ```regex
  (?i)\byamllint\b
  ```

### Spectral

- Rule `spectral-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `spectral`, `@stoplight/spectral-cli`, `stoplightio/spectral-action`
- Matches:

  ```regex
  (?i)(?:^|[\s/])(?:spectral|@stoplight/spectral-cli)(?:@[\w.-]+)?[ \t]+lint(?:\s|$)|^stoplightio/spectral-action(?:@\S+)?$
  ```

### Clippy

- Rule `clippy-rule`, matched against an action or image a step uses, or a run command.
- Grep for: `clippy`, `clippy-check`
- Matches:

  ```regex
  (?i)\bcargo\s+clippy\b|clippy-check
  ```

### Biome

- Rule `biome-rule`, matched against an action or image a step uses, or a run command.
- Grep for: `biome`, `biomejs/setup-biome`
- Matches:

  ```regex
  (?i)\bbiome\s+(?:check|lint|ci)\b|biomejs/setup-biome
  ```

### oxlint

- Rule `oxlint-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `oxlint`
- Matches:

  ```regex
  (?i)\boxlint\b
  ```

### next lint

- Rule `next-lint-rule`, matched against a run command.
- Grep for: `next`
- Matches:

  ```regex
  (?i)\bnext\s+lint\b
  ```

### deno lint

- Rule `deno-lint-rule`, matched against a run command.
- Grep for: `deno`
- Matches:

  ```regex
  (?i)\bdeno\s+lint\b
  ```

### Taplo

- Rule `taplo-rule`, matched against a run command.
- Grep for: `@taplo/cli`, `taplo`
- Matches:

  ```regex
  (?i)(?:^|[\s/\x22\x27])(?:@taplo/cli|taplo)(?:@[0-9][\w.-]*|==[0-9][\w.-]*)?\s+(?:(?:check|lint|validate)|(?:fmt|format)(?:\s[^\n]*)?\s--check)(?:[\s\x22\x27]|$)
  ```

### Stylelint

- Rule `stylelint-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `stylelint`
- Matches:

  ```regex
  (?i)\bstylelint\b
  ```

### go vet

- Rule `go-vet-rule`, matched against a run command.
- Grep for: `vet`
- Matches:

  ```regex
  (?i)\bgo\s+vet\b
  ```

### Staticcheck

- Rule `staticcheck-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `staticcheck`
- Matches:

  ```regex
  (?i)\bstaticcheck\b
  ```

### kotlin-linter-rule

- Rule `kotlin-linter-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `ktlint`, `detekt`
- Matches:

  ```regex
  (?i)\b(?:ktlint(?:check)?|detekt)\b
  ```

### Checkstyle

- Rule `checkstyle-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `checkstyle`
- Matches:

  ```regex
  (?i)\bcheckstyle(?:main|test)?\b
  ```

### SpotBugs

- Rule `spotbugs-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `spotbugs:`, `spotbugs`
- Matches:

  ```regex
  (?i)\bspotbugs:(?:check|verify)\b|\bspotbugs(?:main|test)\b
  ```

### PMD

- Rule `pmd-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `check`, `pmd:`, `main`, `test`
- Matches:

  ```regex
  (?i)\bpmd\s+check\b|\bpmd:(?:check|cpd-check)\b|\bpmd(?:main|test)\b
  ```
- Advisory when the command matches (the fix is to remove what matched):

  ```regex
  (?:^|\s)(?:--no-fail-on-violation|-D(?:pmd|cpd)\.failOnViolation=(?i:false))(?:\s|$)
  ```

### SwiftLint

- Rule `swiftlint-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `swiftlint`
- Matches:

  ```regex
  (?i)\bswiftlint\b
  ```
- Advisory when the command matches (the fix is to remove what matched):

  ```regex
  (?:^|\s)--(?:fix|autocorrect|lenient)(?:\s|$)
  ```

### Periphery

- Rule `periphery-rule`, matched against a run command.
- Grep for: `periphery`
- Matches:

  ```regex
  (?:^|[\s/])periphery\s+scan(?:\s|$)
  ```
- Exits 0 on findings unless the command matches; otherwise advisory:

  ```regex
  (?:^|\s)--strict(?:\s|$)
  ```
- To make it fail the build, add `--strict`.
- Unknown, rather than advisory, when the command matches:

  ```regex
  (?:^|\s)--config(?:[= ]|$)
  ```
- Unknown, rather than advisory, when the repository has `.periphery.yml`, `.periphery.yaml`: it can set failing there.

### statix

- Rule `statix-rule`, matched against a run command.
- Grep for: `statix`
- Matches:

  ```regex
  (?i)(?:^|[\s/#])statix\s+(?:--\s+)?check(?:\s|$)
  ```

### deadnix

- Rule `deadnix-rule`, matched against an action or image a step uses, or a run command.
- Grep for: `deadnix`, `astro/deadnix-action`
- Matches:

  ```regex
  (?i)(?:^|[\s/#])deadnix(?:\s|$)|^astro/deadnix-action$
  ```
- Fails the build only when its `flags` input matches; otherwise advisory:

  ```regex
  (?:^|\s)(?:--fail|-[A-Za-z_]*f[A-Za-z_]*)(?:\s|$)
  ```
- To make it fail the build, add `--fail`.

### swift-format

- Rule `swift-format-rule`, matched against a run command.
- Grep for: `format`
- Matches:

  ```regex
  (?i)\bswift(?:-|\s+)format\s+lint(?:\s|$)
  ```
- Exits 0 on findings unless the command matches; otherwise advisory:

  ```regex
  (?:^|\s)(?:--strict|-s)(?:\s|$)
  ```
- To make it fail the build, add `--strict`.

### SwiftFormat

- Rule `swiftformat-rule`, matched against a run command.
- Grep for: `swiftformat`
- Matches:

  ```regex
  (?i)(?:^|[\s/])swiftformat(?:_linux)?(?::\S+)?\s(?:[^\n]*\s)?--(?:lint|strict)(?:\s|$)
  ```
- Advisory when the command matches (the fix is to remove what matched):

  ```regex
  (?:^|\s)--lenient(?:\s|$)
  ```

### dart analyze

- Rule `dart-analyze-rule`, matched against a run command.
- Grep for: `analyze`
- Matches:

  ```regex
  (?i)\b(?:dart|flutter)\s+analyze\b
  ```
- Partial when the command matches (the fix is to remove what matched):

  ```regex
  (?:^|\s)--no-fatal-(?:warnings|infos)(?:\s|$)
  ```

### Hadolint

- Rule `hadolint-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `hadolint`
- Matches:

  ```regex
  (?i)\bhadolint\b
  ```

### SQLFluff

- Rule `sqlfluff-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `sqlfluff`
- Matches:

  ```regex
  (?i)\bsqlfluff\s+lint\b
  ```
- Advisory when the command matches (the fix is to remove what matched):

  ```regex
  --nofail(?:\s|$)
  ```

### ansible-lint

- Rule `ansible-lint-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `ansible-lint`
- Matches:

  ```regex
  (?i)\bansible-lint\b
  ```

### chart-testing

- Rule `chart-testing-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `lint`
- Matches:

  ```regex
  (?i)\bct\s+lint(?:-and-install)?\b
  ```

### markdownlint

- Rule `markdownlint-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `markdownlint`
- Matches:

  ```regex
  (?i)\bmarkdownlint(?:-cli2?)?\b
  ```

### TFLint

- Rule `tflint-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `tflint`
- Matches:

  ```regex
  (?i)\btflint\b
  ```
- Not counted when the matched text also matches:

  ```regex
  (?i)^\S*tflint\s+(?:--init|-v)$
  ```

### Credo

- Rule `credo-rule`, matched against a run command.
- Grep for: `credo`
- Matches:

  ```regex
  (?i)\bmix\s+credo\b
  ```

### Dialyzer

- Rule `dialyzer-rule`, matched against a run command.
- Grep for: `dialyzer`
- Matches:

  ```regex
  (?i)(?:^|[\s/])(?:mix\s+(?:do\s+(?:[^\n]*[\s,+])?)?|rebar3\s+(?:as\s+\S+\s+)?(?:do\s+(?:[^\n]*[\s,])?)?)dialyzer(?:[\s,+]|$)
  ```
- Not counted when the matched text also matches:

  ```regex
  (?:^|\s)--plt(?:[\s,+]|$)
  ```
- Advisory when the command matches (the fix is to remove what matched):

  ```regex
  (?:^|\s)--ignore-exit-status(?:[\s,+]|$)
  ```

### Standard Ruby

- Rule `standardrb-rule`, matched against an action or image a step uses, or a run command.
- Grep for: `standardrb`
- Matches:

  ```regex
  (?i)\bstandardrb\b
  ```

### haskell-lua-linter-rule

- Rule `haskell-lua-linter-rule`, matched against an action or image a step uses, or a run command.
- Grep for: `hlint`, `luacheck`
- Matches:

  ```regex
  (?i)\b(?:hlint|luacheck)\b
  ```

### lintr

- Rule `lintr-rule`, matched against a run command.
- Grep for: `lintr::lint`, `lint_`
- Matches:

  ```regex
  \blintr::lint(?:_package|_dir)?\(|(?:^|[\s;{(])lint_(?:package|dir)\(
  ```
- Exits 0 on findings unless the command matches; otherwise advisory:

  ```regex
  \bLINTR_ERROR_ON_LINT=[\\x22\x27]?(?i:true|t)(?:[\s\\x22\x27]|$)
  ```
- Unknown, rather than advisory, when the command matches:

  ```regex
  \b(?:stop|quit|q)\(
  ```

### Vite+ lint

- Rule `vite-plus-lint-rule`, matched against a run command.
- Grep for: `lint`
- Matches:

  ```regex
  (?i)\bvp\s+lint\b
  ```

### helm lint

- Rule `helm-lint-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `helm`
- Matches:

  ```regex
  (?i)\bhelm\s+lint\b
  ```

### buf lint

- Rule `buf-lint-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `lint`, `bufbuild/buf`
- Matches:

  ```regex
  (?i)(?:\bbuf\s+lint\b|bufbuild/buf(?:-lint)?-action)
  ```
- Advisory when its `lint` input is `false`.
- Advisory when its `setup_only` input is `true`.

### buf breaking

- Rule `buf-breaking-rule`, matched against an action or image a step uses, or a run command.
- Grep for: `breaking`, `bufbuild/buf`
- Matches:

  ```regex
  (?im)(?:(?:^|[\s/\x22\x27(])buf(?:[:@][^\s/\x22\x27]+)?[ \t]+breaking(?:$|[\s\x22\x27|;&)])|^bufbuild/buf(?:-breaking)?-action(?:@\S+)?$)
  ```
- Advisory when its `breaking` input is `false`.
- Advisory when its `setup_only` input is `true`.

### cargo-semver-checks

- Rule `cargo-semver-checks-rule`, matched against an action or image a step uses, or a run command.
- Grep for: `/cargo-semver-checks-action`, `semver-checks`
- Matches:

  ```regex
  ^[\w.-]+/cargo-semver-checks-action$|(?:^|[\s/])cargo(?:-semver-checks)?\s+semver-checks(?:\s|$)
  ```
- Advisory when the command matches (the fix is to remove what matched):

  ```regex
  (?:^|\s)--release-type[= ]major(?:\s|$)
  ```
- Advisory when its `release-type` input is `major`.

### lychee

- Rule `lychee-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `lychee`, `lycheeverse/lychee-action`
- Matches:

  ```regex
  (?i)(?:^|[\s/])lychee(?:[\s:@]|$)|\blycheeverse/lychee-action\b
  ```
- Not counted when the matched text also matches:

  ```regex
  (?i)(?:^|\s)--dump(?:-inputs)?(?:\s|$)
  ```
- Advisory when its `fail` input is `false`.

### markdown-link-check

- Rule `markdown-link-check-rule`, matched against an action or image a step uses, or a run command.
- Grep for: `markdown-link-check`, `/github-action-markdown-link-check`
- Matches:

  ```regex
  (?i)(?:^|[\s/])markdown-link-check(?:[\s:@]|$)|(?:^|\s)(?:tcort|gaurav-nelson)/github-action-markdown-link-check(?:[\s@]|$)
  ```

### linkinator

- Rule `linkinator-rule`, matched against an action or image a step uses, or a run command.
- Grep for: `linkinator`, `justinbeckwith/linkinator-action`
- Matches:

  ```regex
  (?i)(?:^|[\s/])linkinator(?:[\s:@]|$)|^justinbeckwith/linkinator-action$
  ```

### awesome_bot

- Rule `awesome-bot-rule`, matched against an action or image a step uses, or a run command.
- Grep for: `awesome_bot`
- Matches:

  ```regex
  (?i)(?:^|[\s/])awesome_bot(?:[\s:@]|$)
  ```

### publint

- Rule `publint-rule`, matched against a run command.
- Grep for: `publint`
- Matches:

  ```regex
  (?:^|\s)(?:[^\s:]*/)?publint(?:@\S+)?(?:\s|$)
  ```
- Not counted when the matched text also matches:

  ```regex
  (?:^|\s)run(?:\s+-\S+)*\s+publint(?:\s|$)
  ```

### Are the Types Wrong

- Rule `attw-rule`, matched against a run command.
- Grep for: `attw`, `@arethetypeswrong/cli`
- Matches:

  ```regex
  (?:^|\s)(?:(?:[^\s:]*/)?attw|@arethetypeswrong/cli)(?:@\S+)?(?:\s|$)
  ```
- Not counted when the matched text also matches:

  ```regex
  (?:^|\s)run\s+attw(?:\s|$)
  ```

### codespell

- Rule `codespell-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `codespell`
- Matches:

  ```regex
  (?i)\bcodespell\b
  ```
- Advisory when its `only_warn` input is `1`.
- Advisory when its `only_warn` input is `true`.

### CSpell

- Rule `cspell-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `cspell`, `streetsidesoftware/cspell-action`
- Matches:

  ```regex
  (?im)^(?:(?:npx|bunx|pnpx|pnpm(?:\s+(?:exec|dlx))?|yarn(?:\s+(?:exec|dlx))?|npm\s+exec|bun\s+x)(?:\s+(?:--(?:\S*)|-\S+))*\s+)?(?:\S*/)?cspell(?:-cli)?(?:@\S+)?(?:\s|$)|\bstreetsidesoftware/cspell-action\b
  ```
- Advisory when the command matches (the fix is to remove what matched):

  ```regex
  --no-exit-code\b
  ```
- Advisory when its `strict` input is `false`.

### check-spelling

- Rule `check-spelling-rule`, matched against an action or image a step uses.
- Grep for: `check-spelling/check-spelling`
- Matches:

  ```regex
  (?i)^check-spelling/check-spelling$
  ```
- Advisory when its `quit_without_error` input is `1`.
- Advisory when its `quit_without_error` input is `true`.
- Advisory when its `use_sarif` input is `1`.
- Advisory when its `use_sarif` input is `true`.
- Advisory when its `task` input is `comment`.
- Advisory when its `task` input is `collapse_previous_comment`.

### Knip

- Rule `knip-rule`, matched against a run command.
- Grep for: `knip`
- Matches:

  ```regex
  (?im)^(?:(?:npx|bunx|pnpx|pnpm(?:\s+(?:exec|dlx|run))?|yarn(?:\s+(?:exec|dlx|run))?|npm\s+(?:exec|run)|bun\s+(?:run|x))(?:\s+(?:--(?:\S*)|-\S+))*\s+)?(?:\S*/)?knip(?:-bun)?(?:@\S+)?(?:\s|$)
  ```
- Advisory when the command matches (the fix is to remove what matched):

  ```regex
  --no-exit-code\b
  ```
- Partial when the command matches (the fix is to remove what matched):

  ```regex
  --max-issues[= ]+[1-9][0-9]*\b
  ```
- Partial when the command matches (the fix is to remove what matched):

  ```regex
  (?:^|\s)(?:--fix(?:-type)?|--allow-remove-files|-f)(?:[\s=]|$)
  ```

### Vale

- Rule `vale-rule`, matched against an action or image a step uses, or a run command.
- Grep for: `vale`, `jdkato/vale`
- Matches:

  ```regex
  (?im)^(?:\S*/)?vale(?:[\s:]|$)|\bjdkato/vale\b
  ```
- Not counted when the matched text also matches:

  ```regex
  (?im)(?:^(?:\S*/)?vale|\bjdkato/vale(?::\S+)?)(?:\s+\S+)*\s+(?:sync|ls-config|ls-dirs|ls-metrics|ls-vars|-v)(?:\s|$)
  ```
- Advisory when the command matches (the fix is to remove what matched):

  ```regex
  (?:^|\s)--no-exit(?:=true)?(?:\s|$)
  ```

### Vale

- Rule `vale-action-rule`, matched against an action or image a step uses.
- Grep for: `vale-cli/vale-action`, `errata-ai/vale-action`, `grafana/writers-toolkit/vale-action`
- Matches:

  ```regex
  (?i)^(?:vale-cli/vale-action|errata-ai/vale-action|grafana/writers-toolkit/vale-action)$
  ```
- Advisory when its `fail_level` input is `none`.
- Fails the build only when its `fail_on_error` input matches; otherwise advisory:

  ```regex
  (?i)^true$
  ```

### PHP_CodeSniffer

- Rule `phpcs-rule`, matched against a workflow's name, or an action or image a step uses, or a run command.
- Grep for: `phpcs`
- Matches:

  ```regex
  (?i)(?:^|[\s/])phpcs(?:[\s:@/]|$)
  ```

### formatter-check-rule

- Rule `formatter-check-rule`, matched against an action or image a step uses, or a run command.
- Grep for: `--check`, `rustfmt`, `prettier`, `--check`, `isort`, `--verify-no-changes`, `--set-exit-if-changed`, `check`, `shfmt`, `clang-format`, `clang-format`, `spotless`, `dprint`, `--check`, `--check-formatted`, `--check`, `--check`, `ormolu`, `fourmolu`, `elm-format`, `--check`, `ocamlformat`, `dune`, `haskell-actions/run-`, `ocaml/setup-ocaml/lint-fmt`, `dprint`, `clang-format`, `nixfmt`, `nixfmt`, `alejandra`, `alejandra`, `treefmt`, `treefmt`, `nixfmt-tree`
- Matches:

  ```regex
  (?i)\b(cargo\s+fmt)\b[^\n]*\s--check\b|\b(rustfmt)\b[^\n]*\s--check\b|\b(prettier)(?:@\S+)?\s(?:[^\n]*\s)?(?:--check|-c|--list-different|-l)(?:\s|$)|\b(black)\s(?:[^\n]*\s)?--check(?:\s|$)|\b(isort)\s(?:[^\n]*\s)?(?:--check-only|--check|-c)(?:\s|$)|\b(dotnet\s+format)\b[^\n]*\s--verify-no-changes\b|\b(dart\s+format)\b[^\n]*\s--set-exit-if-changed\b|\b((?:terraform|tofu|packer)\s+fmt)\b[^\n]*\s--?check\b|\b(shfmt)\s(?:[^\n]*\s)?(?:-d|--diff)(?:\s|$)|\b(clang-format)(?:-\d+)?\s[^\n]*(?:--dry-run|-n)\s[^\n]*--Werror\b|\b(clang-format)(?:-\d+)?\s[^\n]*--Werror\s[^\n]*(?:--dry-run|-n)(?:\s|$)|\b(spotless)(?::check|Check)\b|\b(dprint)\s+check\b|\b(oxfmt)\b[^\n]*\s--check\b|\b(mix\s+format)\b[^\n]*\s--check-formatted\b|\b(deno\s+fmt)\b[^\n]*\s--check\b|\b(zig\s+fmt)\b[^\n]*\s--check\b|\b(ormolu|fourmolu)\s(?:[^\n]*\s)?(?:--mode[=\s]\s*|-m\s*)check(?:\s|$)|\b(elm-format)\s(?:[^\n]*\s)?--validate(?:\s|$)|\b(gleam\s+format)\s(?:[^\n]*\s)?--check(?:\s|$)|\b(ocamlformat)\s(?:[^\n]*\s)?--check(?:\s|$)|\b(dune)\s+(?:build\s(?:[^\n]*\s)?@@?(?:\S*/)?fmt|fmt)(?:\s|$)|^haskell-actions/run-(fourmolu)$|^ocaml/setup-ocaml/lint-fmt$|^(dprint)/check$|^DoozyX/(clang-format)-lint-action$|(?:(?:^|[\s/])(nixfmt)|#(nixfmt)(?:-rfc-style)?\s+--)\s(?:[^\n]*\s)?(?:--check|-c)(?:\s|$)|(?:(?:^|[\s/])(alejandra)|#(alejandra)\s+--)\s(?:[^\n]*\s)?(?:--check|-c)(?:\s|$)|(?:(?:^|[\s/])(treefmt)|#(treefmt|nixfmt-tree)\s+--)\s(?:[^\n]*\s)?(?:--ci|--fail-on-change)(?:=true)?(?:\s|$)
  ```

### PHP-CS-Fixer

- Rule `php-cs-fixer-check-rule`, matched against a run command.
- Grep for: `php-cs-fixer`
- Matches:

  ```regex
  (?i)\bphp-cs-fixer(?:\.phar)?(?::\S+)?\s+(?:-\S+\s+)*(?:check|fix\s(?:[^\n]*\s)?--dry-run)(?:\s|$)
  ```

### PHP-CS-Fixer

- Rule `php-cs-fixer-action-rule`, matched against an action or image a step uses.
- Grep for: `oskarstark/php-cs-fixer-ga`, `docker://ghcr.io/php-cs-fixer/php-cs-fixer`
- Matches:

  ```regex
  (?i)^(?:docker://)?oskarstark/php-cs-fixer-ga(?::\S+)?$|^docker://ghcr\.io/php-cs-fixer/php-cs-fixer(?::\S+)?$
  ```
- Fails the build only when its `args` input matches; otherwise advisory:

  ```regex
  ^check(?:\s|$)|(?:^|\s)--dry-run(?:\s|$)
  ```

### StyLua

- Rule `stylua-rule`, matched against an action or image a step uses, or a run command.
- Grep for: `stylua`, `@johnnymorganz/stylua-bin`, `johnnymorganz/stylua-action`
- Matches:

  ```regex
  (?im)^(?:(?:npx|bunx|pnpx|pnpm\s+(?:exec|dlx)|yarn(?:\s+dlx)?|npm\s+exec|xargs)(?:\s+-\S*)*\s+)?(?:(?:\S*/)?stylua|@johnnymorganz/stylua-bin)(?:@\S+)?(?:\s|$)|(?i)^JohnnyMorganz/stylua-action(?:@\S*)?$
  ```
- Fails the build only when its `args` input matches; otherwise advisory:

  ```regex
  (?:^|\s)(?:--check|-c)(?:\s|$)
  ```
- To make it fail the build, add `--check`.
- Run by a pre-commit hook, it fails the hook when it rewrites a file, so it counts as a check there.

### pre-commit-rule

- Rule `pre-commit-rule`, matched against an action or image a step uses, or a run command.
- Grep for: `pre-commit`, `prek`, `pre-commit`, `-action`
- Matches:

  ```regex
  (?i)\b(pre-commit)\s+run\b|(?:^|\n)(?:\S*/)?(prek)(?:\s+(?:run\b|-|[\\x22\x27$])|[ \t]*(?:\n|$))|^(pre-commit)/action$|^j178/(prek)-action$
  ```
- Exits 0 on findings unless the command matches; otherwise advisory:

  ```regex
  (?:^|\s)(?:--a(?:l(?:l(?:-(?:f(?:i(?:l(?:es?)?)?)?)?)?)?)?|--fi(?:l(?:es?)?)?|--fr(?:o(?:m(?:-(?:r(?:ef?)?)?)?)?)?|--so(?:u(?:r(?:ce?)?)?)?|--t(?:o(?:-(?:r(?:ef?)?)?)?)?|--o(?:r(?:i(?:g(?:in?)?)?)?)?|--glob|--directory|--last-commit|-[vq]*[asod]\S*)(?:[=\s\\x22\x27;&|)]|$)
  ```
- To make it fail the build, add `--all-files`.
- Unknown, rather than advisory, when the command matches:

  ```regex
  \$
  ```

### TypeScript

- Rule `typescript-noemit-rule`, matched against a run command.
- Grep for: `--noemit`
- Matches:

  ```regex
  (?i)(?:^|[\s/])(?:tsc|vue-tsc|tsgo)[^\S\n](?:[^\n]*[^\S\n])?--noemit\b
  ```

### svelte-check

- Rule `svelte-check-rule`, matched against a run command.
- Grep for: `svelte-check`
- Matches:

  ```regex
  (?:^|[\s/])svelte-check(?:\s|$)
  ```

### astro check

- Rule `astro-check-rule`, matched against a run command.
- Grep for: `astro`
- Matches:

  ```regex
  (?:^|[\s/])astro\s+check(?:\s|$)
  ```

### typos

- Rule `typos-rule`, matched against an action or image a step uses, or a run command.
- Grep for: `typos`
- Matches:

  ```regex
  (?i)(?:^|[\s/\x22\x27])(typos)(?:@[\w.-]+)?(?:\s|$)
  ```
- Not counted when the matched text also matches:

  ```regex
  (?i)(?:^|\s)--report(?:\s|=)typos(?:\s|$)
  ```
- Advisory when the command matches (the fix is to remove what matched):

  ```regex
  (?i)(?:^|\s)(?:-w|--write-changes)(?:\s|$)
  ```
- Advisory when its `write_changes` input is `true`.

### terraform-docs

- Rule `terraform-docs-rule`, matched against an action or image a step uses, or a run command.
- Grep for: `terraform-docs`, `terraform-docs/terraform-docs`
- Matches:

  ```regex
  (?im)^(?:(?:if|elif|while|until|then|do|else)\s+|!\s+)*terraform-docs(?:\s|$)|\bterraform-docs/terraform-docs(?:[:@\s]|$)
  ```
- Exits 0 on findings unless the command matches; otherwise advisory:

  ```regex
  (?i)(?:^|\s)--output-check(?:=true)?(?:\s|$)
  ```
- To make it fail the build, add `--output-check`.

### terraform-docs

- Rule `terraform-docs-action-rule`, matched against an action or image a step uses.
- Grep for: `terraform-docs/gh-actions`
- Matches:

  ```regex
  (?i)^terraform-docs/gh-actions$
  ```
- Advisory when its `git-push` input is `true`.
- Fails the build only when its `fail-on-diff` input matches; otherwise advisory:

  ```regex
  (?i)^true$
  ```
- To make it fail the build, add `true`.

### check-jsonschema

- Rule `check-jsonschema-rule`, matched against an action or image a step uses, or a run command.
- Grep for: `check-jsonschema`, `check_jsonschema`, `check-`
- Matches:

  ```regex
  (?im)^(?:(?:(?:uvx|pipx\s+run|uv\s+run|xargs)(?:\s+-\S*)*\s+)?(?:\S*/)?check-jsonschema(?:(?:==|@)\S+)?|(?:python3?|py)(?:\s+-\S+)*\s+-m\s+check_jsonschema|check-(?:metaschema|azure-pipelines|bamboo-spec|bitbucket-pipelines|buildkite|changie|circle-ci|citation-file-format|cloudbuild|codecov|compose-spec|dependabot|drone-ci|github-(?:actions|discussion|issue-config|issue-forms|workflows(?:-require-timeout)?)|gitlab-ci|meltano|mergify|readthedocs|renovate|snapcraft|taskfile|travis|woodpecker-ci))(?:\s|$)
  ```

### renovate-config-validator

- Rule `renovate-config-validator-rule`, matched against an action or image a step uses, or a run command.
- Grep for: `suzuki-shunsuke/github-action-renovate-config-validator`, `renovate-config-validator`
- Matches:

  ```regex
  ^suzuki-shunsuke/github-action-renovate-config-validator$|(?:^|[\s/])renovate-config-validator(?:\s|$)
  ```

### AppStream

- Rule `appstream-validate-rule`, matched against a run command.
- Grep for: `appstreamcli`
- Matches:

  ```regex
  (?i)(?:^|[\s/])appstreamcli(?:\s+-\S+)*\s+validate(?:-tree)?(?:\s|$)
  ```

### desktop-file-validate

- Rule `desktop-file-validate-rule`, matched against a run command.
- Grep for: `desktop-file-validate`
- Matches:

  ```regex
  (?i)(?:^|[\s/])desktop-file-validate(?:\s|$)
  ```

### composer validate

- Rule `composer-validate-rule`, matched against a run command.
- Grep for: `composer`
- Matches:

  ```regex
  (?i)(?:^|[\s/])composer(?:\.phar)?(?:\s+-\S+)*\s+validate(?:\s|$)
  ```

### terraform-validate-rule

- Rule `terraform-validate-rule`, matched against an action or image a step uses, or a run command.
- Grep for: `validate`, `validate`, `-validate`
- Matches:

  ```regex
  (?i)(?:^|[\s/])((?:terraform|tofu)\s+validate)(?:\s|$)|(?:^|[\s/])(terraform|tofu)(?:\s+-\S+)+\s+validate(?:\s|$)|^dflook/((?:terraform|tofu)-validate)$
  ```

### packer validate

- Rule `packer-validate-rule`, matched against a run command.
- Grep for: `validate`
- Matches:

  ```regex
  (?i)(?:^|[\s/])packer(?:\s+-\S+)*\s+validate(?:\s|$)
  ```

### oasdiff

- Rule `oasdiff-rule`, matched against a run command.
- Grep for: `breaking`
- Matches:

  ```regex
  (?i)(?:^|[\s/-])oasdiff(?:[:@][\w.-]+)?(?:\s+(?:-[\w-]+(?:[= ]\S+)?))*\s+breaking(?:-files)?(?:\s|$)
  ```
- Exits 0 on findings unless the command matches; otherwise advisory:

  ```regex
  (?i)(?:^|\s)(?:--fail-on|-o)[= ]+\w+(?:\s|$)
  ```
- To make it fail the build, add `--fail-on ERR`.
- Unknown, rather than advisory, when the command matches:

  ```regex
  (?:^|\s)--config(?:[= ]|$)|\bOASDIFF_CONFIG=
  ```
- Unknown, rather than advisory, when the repository has `.oasdiff.yaml`, `.oasdiff.yml`, `.oasdiff.json`, `.oasdiff.toml`, `.oasdiff.hcl`, `oasdiff.yaml`, `oasdiff.yml`, `oasdiff.json`, `oasdiff.toml`, `oasdiff.hcl`: it can set failing there.

### oasdiff

- Rule `oasdiff-action-rule`, matched against an action or image a step uses.
- Grep for: `oasdiff/oasdiff-action/breaking`
- Matches:

  ```regex
  (?i)^oasdiff/oasdiff-action/breaking(?:@|$)
  ```
- Fails the build only when its `fail-on` input matches; otherwise advisory:

  ```regex
  (?i)^(?:ERR|WARN)$
  ```
- To make it fail the build, add `ERR`.
- Unknown, rather than advisory, when the repository has `.oasdiff.yaml`, `.oasdiff.yml`, `.oasdiff.json`, `.oasdiff.toml`, `.oasdiff.hcl`, `oasdiff.yaml`, `oasdiff.yml`, `oasdiff.json`, `oasdiff.toml`, `oasdiff.hcl`: it can set failing there.

### ast-grep

- Rule `ast-grep-rule`, matched against an action or image a step uses, or a run command.
- Grep for: `ast-grep/action`, `scan`
- Matches:

  ```regex
  ^(?i:ast-grep/action)(?:@[\w.-]+)?$|(?:^|[\s/\x22\x27])(?:ast-grep|sg)(?:\s+(?:-c|--config)(?:=|\s+)\S+)?\s+scan(?:\s|$)
  ```
- Advisory when the command matches (the fix is to remove what matched):

  ```regex
  (?:^|\s)(?:--update-all|-U|--warning|--info|--hint|--off)(?:\s|$)
  ```

### json-yaml-validate

- Rule `json-yaml-validate-rule`, matched against an action or image a step uses.
- Grep for: `grantbirki/json-yaml-validate`
- Matches:

  ```regex
  (?i)^grantbirki/json-yaml-validate$
  ```
- Advisory when its `mode` input is `warn`.

### syncpack

- Rule `syncpack-rule`, matched against a run command.
- Grep for: `syncpack`
- Matches:

  ```regex
  (?im)(?:^|[\s/\x22\x27])(?:syncpack(?:@[\w.-]+)?[ \t]+(?:(?:lint|list|list-mismatches|lint-semver-ranges|json|fix|fix-mismatches)|format(?:[ \t][^\n]*)?[ \t]--check)|syncpack-(?:lint|list|list-mismatches|lint-semver-ranges|fix-mismatches))(?:[\s\x22\x27]|$)
  ```
- Partial when the command matches (the fix is to remove what matched):

  ```regex
  (?i)(?:^|[\s/\x22\x27])(?:syncpack(?:@[\w.-]+)?[ \t]+fix(?:-mismatches)?|syncpack-fix-mismatches)(?:[\s\x22\x27]|$)
  ```

### dedupe-check-rule

- Rule `dedupe-check-rule`, matched against a run command.
- Grep for: `dedupe`, `--check`
- Matches:

  ```regex
  \b(yarn\s+dedupe)\b[^\n]*\s(?:--check|-c)(?:\s|$)|\b(pnpm\s+dedupe)\b[^\n]*\s--check(?:\s|$)
  ```

### Import Linter

- Rule `import-linter-rule`, matched against a run command.
- Grep for: `lint-imports`, `import-linter`
- Matches:

  ```regex
  (?im)^(?:(?:if|elif|while|until|!)\s+)*(?:(?:uvx|uv\s+(?:run|tool\s+run)|poetry\s+run|pdm\s+run|hatch\s+run|pipx\s+run|pipenv\s+run|rye\s+run)(?:\s+(?:--(?:directory|from|spec|group|python|project|with|index-url|default-index)(?:=|\s+)\S+|--\S+))*\s+)?(?:\S*/)?(?:lint-imports|import-linter\s+lint)(?:\s|$)
  ```

### scalafmt

- Rule `scalafmt-rule`, matched against a run command.
- Grep for: `scalafmt`, `--check`, `scalafmt`, `checkformat`
- Matches:

  ```regex
  (?:^|[\s/:])scalafmt(?:-native|-cli_[^\s:]*)?(?::[^\s;\x22\x27+]+)?\s+(?:[^\n;\x22\x27+]*\s)?--(?:test|check|list|reportError)(?:[\s\x22\x27;+]|$)|(?:^|[\s/])scala(?:-cli)?(?:\s+--power)?\s+(?:fmt|format)\s+(?:[^\n;\x22\x27+]*\s)?--check(?:[\s\x22\x27;+]|$)|(?:^|[\s\x22\x27;+/:])scalafmt(?:Check(?:All|Repo)?|SbtCheck)(?:[\s\x22\x27;+]|$)|(?:^|[\s/])millw?(?:\.bat)?(?:\s+[^\n;]*)?(?:[\s.\x22\x27\]]|scalafmt(?:\.ScalafmtModule)?/)checkFormat(?:All)?(?:[\s\x22\x27+\[]|$)
  ```

### scalafmt

- Rule `scalafmt-action-rule`, matched against an action or image a step uses.
- Grep for: `jrouly/scalafmt-native-action`
- Matches:

  ```regex
  (?i)^jrouly/scalafmt-native-action$
  ```
- Fails the build only when its `arguments` input matches; otherwise advisory:

  ```regex
  ^$|(?:^|\s)--(?:test|check|list|reportError)(?:\s|$)
  ```
- To make it fail the build, add `--test`.

### editorconfig-checker

- Rule `editorconfig-checker-rule`, matched against an action or image a step uses, or a run command.
- Grep for: `editorconfig-checker`, `linux`, `darwin`, `windows`, `freebsd`, `netbsd`, `openbsd`, `dragonfly`, `solaris`, `plan9`
- Matches:

  ```regex
  (?im)(?:^|[\s/#])editorconfig-checker(?:[\s:@]|$)|^(?:xargs(?:\s+-\S+)*\s+)?(?:\S*/)?ec-(?:linux|darwin|windows|freebsd|netbsd|openbsd|dragonfly|solaris|plan9)-[a-z0-9]+(?:\.exe)?(?:\s|$)
  ```
- Advisory when the command matches (the fix is to remove what matched):

  ```regex
  (?:^|\s)--?fix(?:=true)?(?:\s|$)
  ```

### PSScriptAnalyzer

- Rule `psscriptanalyzer-rule`, matched against a run command.
- Grep for: `invoke-scriptanalyzer`
- Matches:

  ```regex
  (?i)\binvoke-scriptanalyzer\b
  ```
- Exits 0 on findings unless the command matches; otherwise advisory:

  ```regex
  (?i)(?:^|\s)-EnableExit(?::\$true)?(?:[\s\x22\x27]|$)
  ```
- To make it fail the build, add `-EnableExit`.
- Unknown, rather than advisory, when the command matches:

  ```regex
  (?i)\$\w+\s*\+?=|\(\s*invoke-scriptanalyzer\b
  ```

### PSScriptAnalyzer

- Rule `psscriptanalyzer-action-rule`, matched against an action or image a step uses.
- Grep for: `microsoft/psscriptanalyzer-action`
- Matches:

  ```regex
  (?i)^microsoft/psscriptanalyzer-action$
  ```
- Fails the build only when its `enableExit` input matches; otherwise advisory:

  ```regex
  .+
  ```
- To make it fail the build, add `true`.

### Android Lint

- Rule `android-lint-rule`, matched against a run command.
- Grep for: `gradle`, `./gradlew`, `gradlew.bat`
- Matches:

  ```regex
  (?:gradle|\./gradlew|gradlew\.bat).*?(?:^|\s)(?::[\w.-]+)*:?lint(?:[A-Z]\w*)?(?:\s|$)
  ```
- Not counted when the matched text also matches:

  ```regex
  (?:^|[\s:])(?:lintFix|updateLintBaseline|lintAnalyze|lintReport)\w*(?:\s|$)
  ```

### JuliaFormatter

- Rule `juliaformatter-rule`, matched against an action or image a step uses, or a run command.
- Grep for: `jlfmt`, `juliaformatter`, `juliaformatter`, `juliaformatter.format`, `julia-actions/julia-format`
- Matches:

  ```regex
  (?:^|[\s/])jlfmt(?:\.exe)?[^\S\n]+\S|(?:^|[\s/])julia(?:\.exe)?(?:[^\S\n]+-\S+)*[^\S\n]+-m[^\S\n]+JuliaFormatter(?:\s|$)|\b(?:using|import)[^\S\n]+(?:[\w.]+[^\S\n]*,[^\S\n]*)*JuliaFormatter\b|\bJuliaFormatter\.format(?:_file)?\(|^julia-actions/julia-format$
  ```
- Not counted when the matched text also matches:

  ```regex
  (?:^|\s)--jlfmt-path=
  ```
- Exits 0 on findings unless the command matches; otherwise advisory:

  ```regex
  (?:^|\s)(?:--check|-c)(?:\s|$)|\bexit\(\s*(?:[1-9]|!|(?:JuliaFormatter\.)?format\b)|(?:^|[^@\w.])(?:error|throw)\(|@assert\b
  ```
- Unknown, rather than advisory, when the command matches:

  ```regex
  (?:^|\s)(?:--inplace|-i)(?:\s|$)|\bformat(?:_file)?\(
  ```

### misspell

- Rule `misspell-rule`, matched against a run command.
- Grep for: `misspell`
- Matches:

  ```regex
  (?:^|[\s/])misspell(?:\s|$)
  ```
- Exits 0 on findings unless the command matches; otherwise advisory:

  ```regex
  (?:^|\s)-error(?:\s|$)
  ```
- To make it fail the build, add `-error`.

## Suggested when the category has no tooling

- [ESLint](https://github.com/eslint/eslint) (JavaScript): A pluggable linting utility for JavaScript and TypeScript.
- [Pylint](https://github.com/pylint-dev/pylint) (Python): A linting tool for Python to enforce coding standards and detect errors.
- [GolangCI-Lint](https://github.com/golangci/golangci-lint) (Go): A fast Go linters runner that integrates multiple linters into one tool.
- [RuboCop](https://github.com/rubocop/rubocop) (Ruby): A Ruby static code analyzer and formatter based on the Ruby Style Guide.
- [Ruff](https://github.com/astral-sh/ruff) (Python): A fast Python linter and formatter that replaces Flake8, isort and many of their plugins.
- [Flake8](https://github.com/PyCQA/flake8) (Python): A Python tool for checking the style and quality of code.
- [OxSecurity MegaLinter](https://github.com/oxsecurity/megalinter): A linter for multiple languages, formats, and configurations to ensure code quality across projects.
