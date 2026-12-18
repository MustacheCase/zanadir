# How zanadir grades a control

A tool being present is not protection. A check that can never fail the build
leaves a repository worse off than no check, because everybody believes it is
there. Give each tool you recognise one of these verdicts:

| Verdict | Meaning |
|---|---|
| `enforcing` | it can fail the build on the path that gates a change |
| `partial` | it can fail a build, but not on that path, or cannot check everything it should |
| `advisory` | it runs, and cannot block anything |
| `unknown` | the configuration cannot be read well enough to say |

A category's verdict is its strongest tool's. Apply the tool's own rules in its
reference file first (flags that stop it failing, inputs that make it fail),
then the ones below.

## When it runs

In GitHub Actions, read the workflow's `on:`.

- `pull_request`, `pull_request_target` or `merge_group`: the change is checked
  before it merges, so the control can be `enforcing`. A `branches:` or
  `branches-ignore:` filter that leaves out the default branch makes it
  `unknown`. `types: [closed]` runs after the merge, so it counts as a push.
- `push` only: `partial`. It fails a build, but after the change is in.
- Anything else, such as `schedule` or `workflow_dispatch` alone: `advisory`.
  Nothing is blocked at merge time.

On other platforms, check that the job runs for merge or pull requests, such
as a GitLab job in merge request pipelines.

## What swallows a failure

- `continue-on-error: true` on the step or job: `advisory`. A `${{ }}`
  expression there may or may not let it fail: `unknown`.
- `|| true`, `|| :` or `|| echo …` after the command, or `if command; then …`
  with no `exit 1`, `false` or `return 1` that re-raises the failure later in
  the script: `advisory`. `|| exit 1`, or recording the failure
  (`|| failed=1`) and exiting non-zero at the end, still fails the build.
- A script that runs `set +e`: a failing command that something else runs
  after, without reading its status, is lost: `advisory`.
- A tool run inside a Makefile target, a `package.json` script or a shell
  script the CI calls counts as run by the CI. Read the target or script, and
  grade the `|| true` and the flags you find there too.

## Categories graded differently

- **Supply Chain** (SBOMs, signatures, provenance) describes what ships rather
  than blocking anything. Running on a release, a push, a tag, a pull request
  or a workflow chained after one is `enforcing`; a manual run is `unknown`;
  a schedule alone is `advisory`. `continue-on-error` is still `advisory`.
- **SCA** must cover each language the repository uses. A Go-only scanner in
  a repository that also has Python dependencies is `partial`.
- **SAST**: a CodeQL run whose `languages` name none of the repository's
  languages is `partial`.

## Not applicable

Three categories can be left out of the score:

- IaC Security, without infrastructure code: Terraform, Bicep, Pulumi,
  CloudFormation or ARM templates, Kubernetes manifests, Helm charts or
  Dockerfiles.
- Workflow Security, without GitHub Actions workflows or GitLab CI, which
  its tools read.
- Agent Skill Security, without `SKILL.md` files.

## What reading cannot tell

Whether a pull request check is required before merging is set in the
repository's settings, not its files. A check that runs on pull requests but
is not required can be ignored. Say so when it matters, and let the user
confirm.
