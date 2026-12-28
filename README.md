# compose-systemd-generator

`compose-systemd-generator` discovers Podman Compose YAML files and generates
a systemd service unit for each project, so you can manage Compose projects
with `systemctl --user`.

The project is maintained by [kuyacarlo](https://github.com/kuyacarlo).

## How it works

systemd invokes the generator during user manager startup and reload:

```text
compose-systemd-generator <normal-dir> [early-dir] [late-dir]
```

The generator scans `~/.config/containers/compose/` (or the directory set by
`COMPOSE_SYSTEMD_DIR`) recursively for `*.yml` and `*.yaml` files. It writes a
`.service` unit for each Compose project and links each unit from
`default.target.wants` so it starts with the user's default target.

Each generated unit:

- Creates missing external Podman networks before startup
- Runs `podman compose up -d` on start
- Runs `podman compose down` on stop (or `stop` — see below)
- Supports reload through `podman compose up -d --force-recreate`

## What these units do NOT do

Generated units are `Type=oneshot` + `RemainAfterExit=yes` wrappers. systemd
records whether `podman compose up -d` returned 0 **once** — it does not track
container health afterwards. A unit can show `active (exited)` while its
containers crash-loop; `systemctl status` is not a health check. Container
restarts are governed entirely by the `restart:` policy in the compose file.

`systemctl stop <unit>` runs `podman compose down`, which **removes** the
project's containers (and can affect sibling containers sharing a pod). Use
`x-compose-systemd-stop: stop` if you want stop to leave containers in place.

## Compose file options

Top-level extension fields in the compose YAML:

```yaml
name: myapp                    # unit + project name (recommended always)
x-compose-systemd-disable: true  # generate unit, but do not autostart it
x-compose-systemd-stop: stop     # ExecStop uses 'compose stop' instead of 'down'
x-compose-systemd-secrets: openbao     # fetch secrets at start (see below)
x-compose-systemd-secrets: infisical:prod/app  # provider:ref form
```

### Secrets managers

`x-compose-systemd-secrets` makes the generated unit fetch a runtime env file
before `ExecStart`:

```ini
ExecStartPre=/usr/local/bin/compose-secrets openbao immich /run/user/1000/compose-secrets/immich.env
EnvironmentFile=-/run/user/1000/compose-secrets/immich.env
```

The leading `-` marks the runtime env file as optional: it does not exist on a
fresh boot (the runtime directory is tmpfs), and the `ExecStartPre` hook
creates it before `ExecStart` runs. `ExecStart` still receives the values
because systemd reads `EnvironmentFile=` immediately before spawning each
command.

The value is `provider` or `provider:ref`. `ref` defaults to the compose project
name. The generator itself is provider-agnostic: it invokes the executable
`compose-secrets` (or `$COMPOSE_SYSTEMD_SECRETS_HOOK`) with
`<provider> <ref> <output-env-file>`. Any secrets manager works by installing a
`compose-secrets-<provider>` adapter; the output file lives under
`$XDG_RUNTIME_DIR/compose-secrets` (override with `$COMPOSE_SYSTEMD_SECRETS_DIR`)
and must contain `KEY=VALUE` lines. Compose files consume that runtime file via
`env_file:` and/or variable interpolation from the unit's `EnvironmentFile=`.
A ready-to-install OpenBao adapter and the `compose-secrets` dispatcher live
under `contrib/`. Copy both to `~/.local/bin/` (or another directory on the
generator's PATH) and make them executable. A minimal consumer compose file:

```yaml
x-compose-systemd-secrets: openbao
services:
  app:
    image: example/app
    env_file:
      - /run/user/1000/compose-secrets/app.env
    environment:
      DATABASE_URL: ${DATABASE_URL}
```

The `env_file:` line passes the fetched values into the container; `${VAR}`
interpolation works because the generated unit exports the same file through
`EnvironmentFile=`.

Unit names are sanitized to `[a-zA-Z0-9_-]`; two files resolving to the same
unit name — the first one wins, the rest are skipped with a warning.

To disable autostart without editing the compose file, mask the unit:

```bash
mkdir -p ~/.config/systemd/user
ln -s /dev/null ~/.config/systemd/user/<name>.service
systemctl --user daemon-reload
```

The generator detects the mask and omits the `default.target.wants` symlink.

Always set a top-level `name:` in compose files. Without it, `podman compose`
derives the project name from the **directory**, so multiple compose files in
one directory silently share a project (and pod) namespace.

## Install

Build and install the generator into the systemd user generator directory:

```bash
make install
systemctl --user daemon-reload
```

`make install` places `compose-systemd-generator` in
`/usr/local/lib/systemd/user-generators/` (override with `GENERATOR_DIR=`).
systemd user managers do not search `~/.config/systemd/user-generators/`; the
system/user generator search path is `/run/systemd/user-generators`,
`/etc/systemd/user-generators`, `/usr/local/lib/systemd/user-generators`, then
`/usr/lib/systemd/user-generators`. Then run `systemctl --user daemon-reload`.

## Build and test

```bash
make build
make test
```

## Configuration

| Variable | Default | Description |
|----------|---------|-------------|
| `COMPOSE_SYSTEMD_DIR` | `$HOME/.config/containers/compose/` | Directory to scan for Compose YAML files |
| `QUADLET_COMPOSE_DIR` | — | Legacy alias, used only when `COMPOSE_SYSTEMD_DIR` is unset |
| `HITCH_COMPOSE_DIR` | — | Legacy alias, used only when the above are unset |
| `COMPOSE_SYSTEMD_SECRETS_HOOK` | `$HOME/.local/bin/compose-secrets`, then PATH | Secrets hook executable |
| `COMPOSE_SYSTEMD_SECRETS_DIR` | `$XDG_RUNTIME_DIR/compose-secrets` | Runtime directory for fetched env files |

## License

MIT
