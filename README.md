# smolagent

Isolated environments for running terminal AI coding agents against a local project directory:

- **Crush** inside a lightweight [smolBSD](https://github.com/NetBSDfr/smolBSD) (NetBSD) microVM.
- **Crush** (`crush-linux`), **OpenCode**, or **Pi** inside an isolated container via `docker compose` or `podman-compose`.

![Sample smolagent session running Crush inside a smolBSD microVM](assets/smolagent-session.png)

## Quickstart

Build the Go orchestrator:

```sh
make build
```

List supported agents and isolation backends:

```sh
./bin/smolagent list
```

### Crush, OpenCode, or Pi (Linux container)

Requires Docker Compose (`docker compose` / `docker-compose`) or Podman Compose (`podman-compose` / `podman compose`).

Build the container image for your chosen agent:

```sh
./bin/smolagent setup crush-linux
# or
./bin/smolagent setup opencode
# or
./bin/smolagent setup pi
```

Run the agent against a project directory (defaults to the current working directory):

```sh
./bin/smolagent run --agent crush-linux /path/to/your/project
# or
./bin/smolagent run --agent opencode /path/to/your/project
# or
./bin/smolagent run --agent pi /path/to/your/project
```

Running `./bin/smolagent setup` or `./bin/smolagent run` without `--agent` in an interactive terminal prompts you to choose between `crush`, `opencode`, `pi`, and `crush-linux`.

Pass extra arguments to the agent after `--`:

```sh
./bin/smolagent run --agent crush-linux . -- --version
./bin/smolagent run --agent opencode . -- --version
./bin/smolagent run --agent pi . -- --help
```

Container settings in `compose.yml`:

- Non-root user (`agent` / `node`, UID 1000)
- Read-only root filesystem (`read_only: true`) with a bounded `nosuid,nodev` `/tmp` tmpfs
- All Linux capabilities dropped (`cap_drop: [ALL]`) and `no-new-privileges:true`
- PID, CPU, and memory limits (`pids_limit: 256`, `SMOLAGENT_CPUS`, `SMOLAGENT_MEM`)
- The target working directory is bind-mounted read-write at `/workspace`
- Per-project named volumes for agent state (`smolagent_<project-hash>_*`)
- Read-only `/home/node/.pi/agent/extensions` and `/home/node/.pi/agent/settings.json` for Pi
- Host proxy access via `host.docker.internal` by default (`WAARN_BASE_URL=http://host.docker.internal:4000/v1`), or any remote proxy URL via `--waarn-url` / `WAARN_BASE_URL`
- OpenCode system config mounted read-only at `/etc/opencode/opencode.json` so container `waarn` routing takes precedence over project-level `127.0.0.1` URLs
- Crush container system config mounted read-only at `/etc/crush/crush.json` with `waarn` wired to `$WAARN_BASE_URL` and `$WAARN_API_KEY` and `data_directory` stored in `/home/agent/.local/share/crush/workspace`
- `TERM`, `COLORTERM`, `WAARN_BASE_URL`, and `WAARN_API_KEY` are forwarded by default; opt in to additional host variables with `--pass-env KEY`

Container agents can modify the mounted project on the host and access the network, including the configured proxy.

Override the container runtime with `--runtime docker` or `--runtime podman` (or `SMOLAGENT_RUNTIME`). Override the OpenCode or Crush container config file with `--config /path/to/config.json` or the `waarn` URL with `--waarn-url https://your-waarn-host/v1`. Crush loads project settings after the container config. If your project sets `providers.waarn.base_url`, use `$WAARN_BASE_URL` there to honor `--waarn-url` and the container default.

### Crush (smolBSD microVM)

By default, run [`polera/waarn`](https://github.com/polera/waarn) (https://waarn.dev) on your host to serve the proxy at `http://10.0.2.2:4000/v1`. To use another address or OpenAI-compatible proxy, see [Configuration](#configuration).

```sh
./bin/smolagent setup crush
./bin/smolagent run --agent crush /path/to/your/project
```

You can also invoke `./setup.sh` and `./run.sh /path/to/your/project` directly.

The project directory is mounted writable at `/mnt`, so changes made inside the VM persist directly on the host. Exiting `crush` cleanly halts the microVM. To force-exit at any time, press **`Ctrl-A` `x`**.

## Files

- `cmd/smolagent/`, `internal/`: Go CLI orchestrator (`setup`, `run`, `list`) for both microVM and container agents.
- `compose.yml`: Isolated container definitions for `crush`, `opencode`, and `pi` using Docker Compose or Podman Compose.
- `containers/Dockerfile.crush`, `containers/Dockerfile.opencode`, `containers/Dockerfile.pi`: Container images for Crush, OpenCode, and Pi.
- `containers/config/crush.json`: Default Crush container system config mounted at `/etc/crush/crush.json`, pointing `waarn` at `$WAARN_BASE_URL` and `$WAARN_API_KEY` and storing session data inside the per-project named volume.
- `containers/config/opencode.json`: Default OpenCode system config mounted at `/etc/opencode/opencode.json`, pointing `waarn` at `{env:WAARN_BASE_URL}` (defaults to `http://host.docker.internal:4000/v1`).
- `containers/config/pi-extensions/waarn.js`, `containers/config/pi-settings.json`: Default Pi provider extension and settings configuring `waarn` via `WAARN_BASE_URL` and `WAARN_API_KEY` automatically on startup.
- `Makefile`: Targets for `build`, `test`, `vet`, `check`, `setup-crush`, `setup-crush-linux`, `setup-opencode`, `setup-pi`, and `clean`.
- `setup.sh`: Installs host prerequisites (`brew` on macOS, `apt-get` on Debian/Ubuntu), clones `smolBSD`, and builds `crush-<arch>:latest`.
- `run.sh`: Launches the `crush` microVM with a host directory mounted at `/mnt` and `crush.json` injected via `fw_cfg`.
- `serial-resize.sh`: Guest helper that syncs `/dev/console` dimensions from `.smolagent-size.*`.
- `rex-resize.lua`: Rex `rex do` listener that forwards `terminal.size_changed` events to `.smolagent-size.*`.
- `vm/crush.json`: Default microVM Crush config pointing `waarn` at `http://10.0.2.2:4000/v1` (QEMU user-mode networking's gateway to host `127.0.0.1:4000`).

## Runtime Options

| Option / Variable | Default | Purpose |
| :--- | :--- | :--- |
| `SMOLAGENT_AGENT` / `--agent`, `-a` | interactive prompt | Agent to setup or run (`crush`, `opencode`, `pi`, `crush-linux`) |
| `SMOLAGENT_RUNTIME` / `--runtime`, `-r` | `auto` | Container compose runtime (`auto`, `docker`, `podman`) |
| `SMOLAGENT_HOME` | auto-detected | Path to the `smolagent` repository when running from another directory |
| `SMOLAGENT_CPUS` / `-c <n>` | `2` | CPU limit for QEMU or container |
| `SMOLAGENT_MEM` / `-m <mb>` | `1024` | Memory limit in MB for QEMU or container |
| `--config <path>` | bundled `containers/config/opencode.json` or `containers/config/crush.json` | Custom read-only config mounted into `/etc/opencode/opencode.json` or `/etc/crush/crush.json` |
| `WAARN_BASE_URL` / `--waarn-url <url>` | `http://host.docker.internal:4000/v1` | `waarn` proxy base URL for containers (local host machine by default, or any remote host URL) |
| `SMOLAGENT_RESIZE` | `1` | Set to `0` to disable automatic serial console resizing for `crush` |
| `SMOLAGENT_REX` | `auto` | Set to `0` to disable Rex terminal integration, or `1` to require Rex env vars and the `rex` CLI |
| `WAARN_API_KEY` | unset | Forwarded into the VM (via `0600` `fw_cfg` file) or container for `waarn` authentication |
| `--pass-env <KEY>` | unset | Opt in to forwarding additional host environment variables (for example, `ANTHROPIC_API_KEY`) into containers |

Additional arguments after the project directory pass straight through to `startnb.sh`:

```sh
SMOLAGENT_CPUS=4 SMOLAGENT_MEM=2048 WAARN_API_KEY=your-key ./run.sh /path/to/your/project
./run.sh /path/to/your/project -c 1 -m 512
```

When targeting the current directory, omit the path (`SMOLAGENT_CPUS=4 SMOLAGENT_MEM=2048 ./run.sh`).

## Configuration

On launch, `run.sh` injects a `crush.json` into the microVM via QEMU `fw_cfg`, installing it at `/home/crush/.config/crush/crush.json`. It selects the config in this order:

1. Host `~/.config/crush/crush.json`, if it exists.
2. Bundled `vm/crush.json` from this repo.
3. Project-level settings inside `/mnt`, which override the guest's global config.

The bundled `crush.json` defaults to `yolo` mode. Keep API keys in `WAARN_API_KEY` on the host instead of writing them into `crush.json`; the bundled config references `$WAARN_API_KEY`, and `run.sh` forwards it to the VM.

### Proxy setup

Edit whichever `crush.json` `run.sh` injects (`~/.config/crush/crush.json` if present, otherwise `vm/crush.json` in this repo). Set `providers.waarn.base_url` to your proxy's OpenAI-compatible base URL, including any path prefix and `/v1`. For example, a host proxy on port `8080` serving `/custom/v1` uses:

```json
"base_url": "http://10.0.2.2:8080/custom/v1"
```

The URL must be reachable **from the microVM**: `10.0.2.2` reaches the host gateway, while `127.0.0.1` inside the VM refers to the VM itself. For a remote proxy, use its reachable HTTPS URL.

To use another OpenAI-compatible proxy, keep `providers.waarn.type` as `openai-compat`, update `base_url`, and replace `providers.waarn.models` with your proxy's model IDs and limits:

```json
"models": [
  {
    "id": "your-proxy-model-id",
    "name": "Your proxy model",
    "context_window": 128000,
    "default_max_tokens": 8192
  }
]
```

## Shell Alias

To run `smolagent` from any project directory, add an alias to your shell config:

- **bash / zsh** (`~/.bashrc` or `~/.zshrc`):
  ```sh
  alias smolagent='/path/to/smolagent/bin/smolagent'
  ```
- **fish** (`~/.config/fish/config.fish`):
  ```fish
  alias smolagent '/path/to/smolagent/bin/smolagent'
  ```

Reload your shell (for example, `source ~/.zshrc`), then run `smolagent run` inside any project directory or pass a path (`smolagent run --agent opencode /path/to/project`). Export `WAARN_API_KEY` in your shell config (`export WAARN_API_KEY="your-key"` or `set -gx WAARN_API_KEY "your-key"`) or pass it inline (`WAARN_API_KEY=your-key smolagent run --agent pi`).

## Serial Console Resizing

Automatic resizing is active whenever `./run.sh` starts from an interactive terminal. Grow or shrink your terminal window while Crush runs: the host writes changed dimensions to a temporary host-private directory mounted read-only into the guest via 9P (`/var/run/smolagent-resize`), the guest reads it and updates the console TTY, and `run.sh` removes the temporary directory on exit. Keyboard input and display stay on QEMU serial. Set `SMOLAGENT_RESIZE=0` to disable resizing.

## Rex Terminal Integration

When `run.sh` detects [Rex](https://www.superlogical.com/rex) (`REX_BLOCK` and `REX_SERVER` set, and `rex` available on `PATH` or in `REX_BIN_DIR`), it enables:

- Event-driven resizing through `rex-resize.lua` (`rex do` listening to `terminal.size_changed`), falling back to `stty size` polling if `rex do` exits with an error.
- OSC 7501 program status reporting (`working` during the session, `done` on clean exit, `error` on non-zero exit, and `idle` on interrupt).
- Refusing to forward `OSC7577_TOKEN` via `-e`.

Outside Rex, or with `SMOLAGENT_REX=0`, `run.sh` uses the standard `stty size` polling loop. Set `SMOLAGENT_REX=1` to fail fast if Rex is not detected.

## Listing microVMs

From `smolBSD/`:

- **Built images**:
  ```sh
  ./smoler.sh images
  ./smoler.sh images ok   # only images with verified smolsig
  ```
- **Running VMs**:
  ```sh
  pgrep -fl qemu-system
  ls -l qemu-*.pid 2>/dev/null
  ```

## Running as a Service

These examples call upstream `startnb.sh` directly, outside `run.sh`'s config injection and resize helper. Run `startnb.sh` in the foreground so your service manager (`launchd` on macOS, `systemd` on Linux) handles supervision and `SIGTERM`, and attach the serial console with `-t <port>` (for example, `-t 4444`, accessible via `nc 127.0.0.1 4444`) or run `sshd` in the guest.

`startnb.sh` traps `SIGTERM` and stops QEMU cleanly for read-only roots (`MOUNTRO=y`). For read-write images, send `halt -p` over SSH or trigger an ACPI powerdown via QMP before stopping QEMU.

### macOS (`launchd`)

1. Create a wrapper script (for example, `service-run.sh`, `chmod +x`):

   ```sh
   #!/bin/sh
   cd /path/to/smolagent/smolBSD || exit 1
   exec ./startnb.sh \
     -k kernels/evbarm-aarch64/smolbsd \
     -i images/crush-evbarm-aarch64:latest.img \
     -m 1024 \
     -t 4444 \
     -w /path/to/project
   ```

2. Create a plist at `~/Library/LaunchAgents/org.smolbsd.crush.plist` (user login) or `/Library/LaunchDaemons/org.smolbsd.crush.plist` (system boot):

   ```xml
   <?xml version="1.0" encoding="UTF-8"?>
   <!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN"
     "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
   <plist version="1.0">
   <dict>
     <key>Label</key>
     <string>org.smolbsd.crush</string>

     <key>ProgramArguments</key>
     <array>
       <string>/path/to/smolagent/service-run.sh</string>
     </array>

     <key>EnvironmentVariables</key>
     <dict>
       <key>PATH</key>
       <string>/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin</string>
     </dict>

     <key>RunAtLoad</key>
     <true/>

     <key>KeepAlive</key>
     <true/>

     <key>StandardOutPath</key>
     <string>/tmp/smolbsd-crush.log</string>
     <key>StandardErrorPath</key>
     <string>/tmp/smolbsd-crush.err</string>
   </dict>
   </plist>
   ```

3. Load and start the service:

   ```sh
   # User login (LaunchAgent):
   launchctl bootstrap gui/$(id -u) ~/Library/LaunchAgents/org.smolbsd.crush.plist

   # System boot (LaunchDaemon):
   sudo chown root:wheel /Library/LaunchDaemons/org.smolbsd.crush.plist
   sudo launchctl bootstrap system /Library/LaunchDaemons/org.smolbsd.crush.plist
   ```

### Linux (`systemd`)

Create `/etc/systemd/system/smolbsd-crush.service` (adjusting paths and architecture as needed):

```ini
[Unit]
Description=smolBSD crush microVM
After=network.target

[Service]
Type=simple
WorkingDirectory=/path/to/smolagent/smolBSD
ExecStart=/path/to/smolagent/smolBSD/startnb.sh \
  -k kernels/amd64/smolbsd \
  -i images/crush-amd64:latest.img \
  -m 1024 \
  -t 4444 \
  -w /path/to/project \
  -x "-qmp unix:/tmp/qmp-crush.sock,server,nowait"
ExecStop=/bin/sh -c 'echo "{\"execute\":\"qmp_capabilities\"}{\"execute\":\"system_powerdown\"}" | socat - UNIX-CONNECT:/tmp/qmp-crush.sock || true'
Restart=on-failure
TimeoutStopSec=15

[Install]
WantedBy=multi-user.target
```

Enable and start it:

```sh
sudo systemctl enable --now smolbsd-crush.service
```
