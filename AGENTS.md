# Working on smolagent

This repository is shell glue for running Crush inside a QEMU NetBSD microVM. Crush and the VM build and launch machinery are upstream; `smolBSD/` is a generated, ignored checkout, not a submodule. Put persistent build changes in `setup.sh`, not in the generated checkout.

## Build, launch, and verify

- `./setup.sh` fetches a shallow smolBSD checkout if absent and builds the Crush image. It reuses an existing checkout without updating it. Darwin uses Homebrew and builds with `NOSUDO=1`; Linux with `apt-get` installs packages via `sudo`; other Linux hosts and NetBSD need prerequisites already available.
- `./run.sh [project-dir] [startnb-options…]` launches with 1024 MB and QEMU `-snapshot -no-reboot`. Only an existing directory is consumed as `project-dir`; otherwise the caller's current directory is mounted and all arguments are passed to `startnb.sh`. The launcher resolves its own files relative to the script and runs `startnb.sh` from `smolBSD/`.
- No checked-in automated test, lint, or CI target. For a local syntax check, run `for script in setup.sh run.sh serial-resize.sh; do sh -n "$script" || exit; done`. For integration changes, rebuild as needed and launch from a real TTY against a disposable writable project: verify `/mnt`, proxy access, grow/shrink behavior, and clean exit. `Ctrl-A` then `x` force-quits QEMU; use normal Crush exit to test guest shutdown.
- In `smolBSD/`, `./smoler.sh images` lists built images. The README's service-manager examples invoke upstream `startnb.sh` directly; they do not exercise this wrapper's config injection or resize handling.

## Host/guest boundaries

- `setup.sh` patches the upstream shutdown script if it still contains `halt -lq`. It also generates a temporary recipe from `smolerfiles/SMOLerfile.crush`, injecting steps at exact upstream `INCLUDE` lines. Those steps wire the guest resize helper into `/etc/rc.local` and rewrite the Crush login command to use `--cwd /mnt --data-dir /home/crush/.local/share/crush/mnt`. If upstream changes the include lines or login command, inspect the generated recipe: the substitutions can silently stop matching.
- `run.sh` gets the image architecture from upstream `scripts/uname.sh -m`, then generates a temporary service config for `images/crush-<arch>:latest.img` with `root=NAME=crushroot`. `-E` passes files through QEMU firmware config; `-e` passes environment values. Preserve the comma-separated argument format and launcher cleanup of the temporary config, resize poller/file, and service PID file.
- `/mnt` is a writable host project share over 9P; QEMU disk snapshots do not protect it. `crush.json` is injected at launch and currently defaults to `yolo` mode. Use `WAARN_API_KEY` in the host environment rather than writing a key into the config. The default proxy URL uses `10.0.2.2` to reach the host; guest `127.0.0.1` is not the host. Provider settings can change without a rebuild, but recipe changes require one.
- Resize runs only with TTY stdin and `SMOLAGENT_RESIZE` unset or `1`; use `SMOLAGENT_RESIZE=0` to disable it. The host polls `/dev/tty` and writes changed dimensions to `.smolagent-size.*` in the project. The guest receives only the basename, validates the name and dimensions, and applies changes to `/dev/console` via fd 3. Serial input/output is unchanged. Both ends poll every 0.25 seconds.
- Shutdown spans the upstream script patched at build time and the `SessionStart` hook in `crush.json`. The hook conditionally installs a guest `.bash_logout` that unmounts `/mnt` and `/var/qemufwcfg` before shutdown. Preserve the architecture split (`evbarm*` powers off; other guests reboot) when touching either path.

## Shell conventions

Use `/bin/sh` rather than Bash-specific syntax: the launch/build scripts run on host shells, while `serial-resize.sh` runs under NetBSD in the guest. The host scripts use `set -e`, tab indentation, and quoted path expansions. Keep build-time recipe changes, runtime firmware injection, and guest helper changes separate when debugging.
# AGENTS.md

Follow these tenets for all work in this repository:

1. **No code comments.** Write clear, self-explanatory code instead of adding comments.
2. **No hand-written documentation.** Do not create markdown or manual documentation files. Instead, use established documentation generation tooling (such as Swagger/OpenAPI).  The ONE exception to this is for files suffixed with _PLAN.md - those are temporary and ignored by git.  You can update the README.md targeted for HUMAN readers, no em-dashes, don't tell us what the project isn't. 
3. **Idiomatic code.** Always follow idiomatic patterns, conventions, and standard practices for the programming language in use.
4. **Prefer established packages.** Use well-established, reputable libraries and SDKs rather than hand-rolling integrations (such as AWS or GCP clients).
5. **Minimal shell scripting.** Use shell scripting sparingly.
6. **Type-safe compiled SQL.** When incorporating SQL or a database, write SQL that compiles to the target programming language (for example, `sqlc` for Go).
7. **Meaningful tests only.** Do not write trivial or meaningless tests. Tests should verify real behavior and important edge cases.
8. **Provide a `Makefile`.** Always include a `Makefile` with targets for building, running tests, and general project maintenance.
9. **Minimalist static marketing sites.** Any marketing websites must be minimalist and built with static HTML generation tools such as Hugo.
10. **Containerized local development.** Always provide `Dockerfile`s and a `docker-compose`/`podman-compose` setup so the project can be run locally in containers.
