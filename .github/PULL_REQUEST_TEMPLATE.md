## What and why

<!-- One or two sentences. Link the issue: "Fixes #123". -->

## How I checked it

- [ ] `go build -tags goolm ./... && go vet -tags goolm ./... && CGO_ENABLED=0 go test -tags goolm ./...` pass
- [ ] A test fails without this change and passes with it
- [ ] UI change: I looked at the rendered result (screenshots below, light and dark, wide and phone where it matters)
- [ ] User-visible change: a line under **Unreleased** in `CHANGELOG.md`
- [ ] No new dependency, or `go run ./internal/licenses/gen` was run and committed

## Not checked

<!-- What you could not verify: a device, another client, a platform. "Nothing" is fine if true. -->

## Notes for the reviewer

<!-- Anything surprising, a trade-off, a neighbouring problem you left alone (open an issue for it). -->
