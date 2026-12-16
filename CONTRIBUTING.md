# Contributing to slopement

Thanks for helping. This page is for everyone who contributes, people and AI
agents alike. [`AGENTS.md`](AGENTS.md) is the technical guide to the code
(layout, tooling, performance rules); read it before changing anything.
[`docs/design-language.md`](docs/design-language.md) is the design guide.

## What to work on

- **Bug fixes and improvements to existing features** don't need advance
  approval. Say what you're taking on in the issue so nobody duplicates the work.
- **New features:** describe the scope and record approval in an issue comment
  before building. Anyone with Write, Maintain, or Admin access to this repository
  can approve a proposal, including their own. No separate owner sign-off is needed.
- If an issue is unclear, or you cannot reproduce it, ask on the issue. Do not
  guess a fix and present it as the fix.
- Anything about Matrix itself (what the protocol can or cannot carry) is a
  limit, not a bug in the app. Say so on the issue instead of working round it.

## Workflow

1. Branch from `main`: `fix/<issue>-short-name` or `improve/<issue>-short-name`.
2. Keep the change to what the issue asks for. A neighbouring problem you find
   gets its own issue.
3. Add or update a test that fails without your change. UI work also gets a
   rendered check (see "Verify").
4. If a user would notice the change, add a line under **Unreleased** in
   [`CHANGELOG.md`](CHANGELOG.md), in plain words: what it does, not how.
5. One commit per issue, with the issue in the subject:
   `Short imperative summary - Fixes #12`. Say in the body why, when it is not
   obvious.
6. Open a pull request using the template. Mention what you could not check
   (a device, a second client, a platform).

## Verify

Every one of these must pass before you open a pull request. Always build with
`-tags goolm` (Matrix's crypto needs it; without it the build fails).

```sh
go build -tags goolm ./...
go vet -tags goolm ./...
CGO_ENABLED=0 go test -tags goolm ./...
```

Look at UI changes, don't just trust the tests. Without a window:

```sh
SNAP_DIR=/some/scratch/dir go test -tags goolm -run 'Layouts|SendAndNavigate' ./app/
SNAP_DIR=/some/scratch/dir go test -tags goolm -run TestPagesRender ./gallery/
```

They write PNGs (wide and phone, light and dark). Open the ones your change
touches.

## Design rules in short

- Quiet and flat: neutral grays, **one** light-purple accent. No gradients,
  glows or decorative shadows.
- Colors, sizes and motion come from the `kit/` tokens, never ad-hoc values.
- Motion is subtle and interruptible; none on keyboard-driven, high-frequency
  UI. Respect reduced motion and Increase Contrast.
- Touch targets are at least 44 DIP on phones; icon buttons have labels.

## Things that are easy to get wrong

- **Idle means no frames.** Long lists use `ui.List`; never build an element per
  item of a long collection. Do I/O off the UI thread and publish with
  `Window.Update`.
- **No secrets.** `.env` and keys are never committed or printed.
- **Dependencies.** After adding or updating one, run
  `go run ./internal/licenses/gen` and commit the result. Do not add one with a
  license stronger than MPL-2.0 without asking.
- **Generated files** (`*.mygo.*`, `mic_native.go`, `resources/icon.png`, the
  icon layers) are never edited by hand.
- **The identifier** in `mygo.config.ts` is the keychain service: never change it.

## For AI agents

- Follow the sandbox notes in `AGENTS.md` ("Working rules"): edit files with
  your file tools, use the shell only for read-only commands and the Go
  toolchain, and never work around a delete or move restriction.
- If you are unsure what to do, ask a maintainer with a short list of the options
  you are considering, instead of picking one silently.
- Work through issues one at a time, one commit each. Follow the same feature
  approval rule as everyone else.
- Report honestly: say what you verified, what you could not, and what you
  left alone. A fix you could not reproduce is "unconfirmed", not "fixed".
- Do not push, tag, publish a release or close issues unless asked to.
