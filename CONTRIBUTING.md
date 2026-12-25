# Contributing to Nucleus

Thank you for helping. This page covers what a person needs to change Nucleus.
Coding agents also follow [`AGENTS.md`](AGENTS.md).

## Before you start

Nucleus tracks its own work in a Nucleus site, not in GitHub Issues. You don't
need an account there to contribute.

| | Without an account | With an account |
| --- | --- | --- |
| Read the code and the planning documents | Yes | Yes |
| Open pull requests and discuss them | Yes | Yes |
| Read and comment on issues | No | Yes |
| File issues and pick up open ones | A maintainer files them for you | Yes |
| Read the knowledge base (engineering standards, decisions, process) | No | Yes |

**To propose a change or report a bug without an account**, open a draft pull
request that describes it, with a failing test or a first version of the change
if you have one. GitHub needs at least one commit, so with nothing to change
yet, push an empty one: `git commit --allow-empty -m "Describe the problem"`.
A maintainer files the issue and gives you its key. For
anything larger than a small fix, wait for an answer before you build it.

**To get an account**, ask in one of your pull requests. Accounts are created
by hand, and give access to the Nucleus Dev workspace only. The maintainer
arranges the address and sign-in with you privately: never post an email
address, a password or a token in a pull request.

Report a vulnerability privately, as [`SECURITY.md`](SECURITY.md) says.

## Set up

You need Git, Go and Node in the versions the
[README](README.md#quick-start) names. Fork the repository, clone your fork,
then:

```sh
make build              # the web app, then one binary with it built in
./bin/nucleus serve     # http://127.0.0.1:7070
```

On Windows, use `scripts\dev.ps1` instead of `make`, as the README shows. For
hot reload, see [Front-end development](README.md#front-end-development).

## Make the change

- Keep one change per pull request, with its tests and its documentation. A bug
  fix needs a test that fails without it.
- The modules and what each may import are in the
  [architecture document](_bmad-output/planning-artifacts/architecture/architecture-nucleus-2026-11-26/ARCHITECTURE-SPINE.md).
  A test enforces them.
- New and changed Go code must pass the [lint rules](README.md#go-lint). When a
  rule looks wrong for your code, ask in the pull request.
- The code standards are four short pages:
  [Go](.agents/skills/nucleus-go/SKILL.md),
  [database](.agents/skills/nucleus-db/SKILL.md),
  [web](.agents/skills/nucleus-web/SKILL.md) and
  [tests](.agents/skills/nucleus-test/SKILL.md). A rule that isn't checked
  automatically yet says so.
- UI work follows [`DESIGN.md`](DESIGN.md) and
  [`UX-CONTRACT.md`](UX-CONTRACT.md).
- Before you build a UI component, look for one in
  [Storybook](README.md#storybook). A commit that changes a component's look or
  props updates its story. A new component in `web/src/ui` needs one:
  `make lint` fails without it.
- Never add a server name, domain, key, personal path or other private detail.
  `make lint` fails on personal home paths; in examples, use
  `nucleus.example.com` and `/home/me`.
- If you copy code from another project, check that its licence allows it and
  add its notice to [`THIRD_PARTY_NOTICES.md`](THIRD_PARTY_NOTICES.md).
- If you add or update a Go module or an npm package, run
  `scripts/dev.sh licences` and commit the file it writes. It fails when the
  licence isn't allowed ([Dependency licences](README.md#dependency-licences)).

## Run the checks

```sh
scripts/dev.sh check --all                                          # macOS, Linux
powershell -ExecutionPolicy Bypass -File scripts\dev.ps1 check --all   # Windows
```

On a new Linux machine, first install the browsers with their system libraries:
`cd web && npm ci && npx playwright install --with-deps chromium firefox webkit`.

The check runs lint, the unit tests, the build and the browser tests, as CI does.
The browser tests take several minutes. While you work, run one part with
`--only lint` or `--only unit`, or one browser test with
`scripts/dev.sh e2e web/e2e/<spec>.spec.ts`. The README describes the
[checks](README.md#checks) and the [dev tool](README.md#dev-tool).

## Commit and open a pull request

- Start the commit message with the issue key, then say what changed:
  `FEN-40: keep panels hidden across items`. Without a key yet, leave it out;
  it is added before the merge.
- Make one commit per change, and rebase on `main` instead of merging it in.
- Push the branch to your fork and open a pull request against `main`. Say what
  changed, why, and which checks you ran. If one failed or you skipped it, say
  so.
- CI must pass. A maintainer reviews the pull request and merges it.

(`dev ship`, `dev merge` and `dev deploy` need write access to the repository
or to production. They are for maintainers.)

## Licence of contributions

Nucleus is under the [Apache License 2.0](LICENSE). As its section 5 says, what
you submit is under the same licence unless you state otherwise. You keep the
copyright in your work. There is no separate agreement to sign.
