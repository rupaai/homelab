---
feature: on-the-device
status: ready
---
## Line
- **On the device** (milestone 6): `homelabd setup` installs it; it updates itself from the
  companion (Settings → Resources: Update, or try a test version then Keep) and goes back on
  its own if a new version doesn't stay up. Admins can also restart it from Resources. Done.
  Versions: `build-N` or `vX.Y.Z` (any `v` is newer than any `build`); test versions
  `pr-N-<commit>` or `vX.Y.Z-pr.N[.<commit>]` (`internal/adapters/selfupdate/version.go`).
  Releases are still named `build-N`. Homelab checks GitHub every N minutes (default 10, 1 to
  1440; `internal/hub/selfupdate.go`). With "Update by itself" on (off by default) it installs a
  newer version on its own, the same way as the Update button. It skips while a test version
  runs, while an update is proving itself, and for a version that already failed. Refresh on
  that screen checks right away. `test-build.yml` deletes a PR's test version when the PR
  closes, and sweeps all closed PRs' test versions daily.

## What changed
- New `settings` table in Homelab's state. Settings `selfupdate.auto` and `selfupdate.minutes`.
- `GET` and `PUT /api/device/update-settings` (admins only). The device view also carries them.
- The hub's background loop checks every chosen minute and applies when allowed.
- Resources, Homelab card: "Update by itself" switch and "Check every N minutes" box.
