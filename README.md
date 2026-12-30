# smolagent

Lightweight [smolBSD](https://github.com/NetBSDfr/smolBSD) (NetBSD) microVM setup for running a terminal AI coding agent ([`crush`](https://github.com/charmbracelet/crush)) configured against the local `waarn` proxy.

![Sample smolagent session running Crush inside a smolBSD microVM](assets/smolagent-session.png)

## Files

- `setup.sh`: Installs host prerequisites (`brew` on macOS, `apt-get` on Debian/Ubuntu), clones `smolBSD`, and builds `crush-<arch>:latest`.
- `run.sh`: Launches the `crush` microVM with a host directory mounted at `/mnt` and `crush.json` injected via `fw_cfg`.
- `serial-resize.sh`: Guest helper that syncs `/dev/console` dimensions from `.smolagent-size.*`.
- `crush.json`: Default `crush` config pointing `waarn` at `http://10.0.2.2:4000/v1` (QEMU user-mode networking's gateway to host `127.0.0.1:4000`).

## Quickstart

By default, run [`polera/waarn`](https://github.com/polera/waarn) (https://waarn.dev) on your host to serve the proxy at `http://10.0.2.2:4000/v1`. To use another address or OpenAI-compatible proxy, see [Configuration](#configuration).

```sh
git clone <your-repo-url> smolagent
cd smolagent
./setup.sh
```

Launch `crush` against a project directory (defaults to the current directory):

```sh
./run.sh /path/to/your/project
```

The project directory is mounted writable at `/mnt`, so changes made inside the VM persist directly on the host. Exiting `crush` cleanly halts the microVM. To force-exit at any time, press **`Ctrl-A` `x`**.

## Runtime Options

| Option / Variable | Default | Purpose |
| :--- | :--- | :--- |
| `SMOLAGENT_CPUS` | `2` | Number of vCPUs passed to QEMU (positive integer) |
| `-c <n>` | `SMOLAGENT_CPUS` | Per-launch vCPU override; takes precedence over `SMOLAGENT_CPUS` |
| `SMOLAGENT_MEM` | `1024` | Memory in MB passed to QEMU (positive integer) |
| `-m <mb>` | `SMOLAGENT_MEM` | Per-launch memory override; takes precedence over `SMOLAGENT_MEM` |
| `SMOLAGENT_RESIZE` | `1` | Set to `0` to disable automatic serial console resizing |
| `WAARN_API_KEY` | unset | Forwarded into the VM for `crush.json` authentication |

Additional arguments after the project directory pass straight through to `startnb.sh`:

```sh
SMOLAGENT_CPUS=4 SMOLAGENT_MEM=2048 WAARN_API_KEY=your-key ./run.sh /path/to/your/project
./run.sh /path/to/your/project -c 1 -m 512
```

When targeting the current directory, omit the path (`SMOLAGENT_CPUS=4 SMOLAGENT_MEM=2048 ./run.sh`).

## Configuration

On launch, `run.sh` injects a `crush.json` into the microVM via QEMU `fw_cfg`, installing it at `/home/crush/.config/crush/crush.json`. It selects the config in this order:

1. Host `~/.config/crush/crush.json`, if it exists.
2. Bundled `crush.json` from this repo (also copied into the project directory if that file is missing).
3. Project-level settings inside `/mnt`, which override the guest's global config.

The bundled `crush.json` defaults to `yolo` mode. Keep API keys in `WAARN_API_KEY` on the host instead of writing them into `crush.json`; the bundled config references `$WAARN_API_KEY`, and `run.sh` forwards it to the VM.

### Proxy setup

Edit whichever `crush.json` `run.sh` injects (`~/.config/crush/crush.json` if present, otherwise `crush.json` in this repo). Set `providers.waarn.base_url` to your proxy's OpenAI-compatible base URL, including any path prefix and `/v1`. For example, a host proxy on port `8080` serving `/custom/v1` uses:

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
  alias smolagent='/path/to/smolagent/run.sh'
  ```
- **fish** (`~/.config/fish/config.fish`):
  ```fish
  alias smolagent '/path/to/smolagent/run.sh'
  ```

Reload your shell (for example, `source ~/.zshrc`), then run `smolagent` inside any project directory or pass a path (`smolagent /path/to/project`). Export `WAARN_API_KEY` in your shell config (`export WAARN_API_KEY="your-key"` or `set -gx WAARN_API_KEY "your-key"`) or pass it inline (`WAARN_API_KEY=your-key smolagent`).

## Serial Console Resizing

Automatic resizing is active whenever `./run.sh` starts from an interactive terminal. Grow or shrink your terminal window while Crush runs: the host writes changed dimensions to a temporary `.smolagent-size.*` file in the project directory, the guest reads it over the existing 9P mount and updates the console TTY, and `run.sh` removes the file on exit. Keyboard input and display stay on QEMU serial. Set `SMOLAGENT_RESIZE=0` to disable resizing.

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
