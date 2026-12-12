---
feature: apps-no-setup
status: ready
---
## Line
- **Apps with no setup** (milestone 2): promotion modes `manual`, `auto-dev`, `auto` with automatic rollback, and `straight-to-prod` (new builds skip dev and go live in prod after a number of minutes set per app, default 5, 0 to 1440; a Homelab setting, not in `homelab.yaml`; held commits and missing prod secrets wait), a mirror of each app's code, signed identity headers, extra containers (`services:` in `homelab.yaml`, see [docs/services.md](docs/services.md)). One trusted app can use real hardware in prod: `network: host`, `devices` and `bluetooth` in `homelab.yaml`, allowed by `devices` and `hardware_apps` in `config.yaml` (dev ignores them, see [docs/topics/hardware.md](docs/topics/hardware.md)). `bluetooth` also turns AppArmor off for that app so D-Bus works on Ubuntu. Done.

## What changed
New promotion mode `straight-to-prod`. `PUT /api/apps/{id}/promotion` takes `mode` and an optional `minutes`. The wait is stored in `apps.prod_wait_minutes` (new store migration). It counts from the build's finish time (`core.Build.Finished`, GitHub run `updated_at`). Code: `straightToProd` in `internal/hub/auto.go`, called from `CheckBuilds`. The companion's promotion sheet has the option and a minutes box.
