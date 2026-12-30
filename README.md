# smolagent

<p align="center">
  <img src="assets/smolagent.svg" alt="smolagent mascot" width="180">
</p>

Lightweight [smolBSD](https://github.com/NetBSDfr/smolBSD) (NetBSD) microVM setup for running a terminal AI coding agent ([`crush`](https://github.com/charmbracelet/crush)) configured against the local `waarn` proxy.

![Sample smolagent session running Crush inside a smolBSD microVM](assets/smolagent-session.png)

## Files

- `setup.sh` — Installs host prerequisites (`brew` on macOS, `apt-get` on Debian/Ubuntu), clones `smolBSD`, and builds `crush-<arch>:latest`.
- `run.sh` — Launches the `crush` microVM with a host directory mounted at `/mnt` and `crush.json` injected via `fw_cfg`.
- `crush.json` — `crush` provider configuration pointing `waarn` at `http://10.0.2.2:4000/v1` (QEMU user-mode networking's gateway to host `127.0.0.1:4000`).

## Quickstart

By default, run [`polera/waarn`](https://github.com/polera/waarn) (https://waarn.dev) on your host. It provides the proxy that the microVM connects to at `http://10.0.2.2:4000/v1`. To use a different address or an OpenAI API-compatible proxy instead, see [Proxy configuration](#proxy-configuration).

```sh
git clone <your-repo-url> smolagent
cd smolagent
./setup.sh
```

Run `crush` against a project directory (defaults to the current directory):

```sh
./run.sh /path/to/your/project
```

On launch, `run.sh` injects the host's `~/.config/crush/crush.json` into the microVM via QEMU `fw_cfg` if the file exists. The guest installs it as `/home/crush/.config/crush/crush.json`, so Crush loads it even when `/mnt` has no config. Existing project settings can still override the guest's global settings. If you already have a Crush image, rerun `./setup.sh` to rebuild it with the updated config location.

If the host config is absent, `run.sh` injects the checkout's bundled `crush.json` and copies it into the project directory only if that path is missing. Existing project configs are left untouched.

To pass `WAARN_API_KEY`:

```sh
WAARN_API_KEY=your-key ./run.sh /path/to/your/project
```

Exiting `crush` cleanly halts the microVM. To force-exit at any time, press **`Ctrl-A` `x`**.

## Automatic serial console resizing

Serial console resizing is enabled by default when you launch `./run.sh` from an interactive terminal.

Grow and shrink the window while Crush is running. The host writes terminal dimensions to a temporary `.smolagent-size.*` file in the writable project directory; the guest reads it over the existing 9P mount and updates the console TTY. Keyboard input and display still use QEMU serial, and no extra network port is opened. The launcher removes the file on exit.

## Proxy configuration

Before launching `run.sh`, edit the config it will inject: `~/.config/crush/crush.json` if present, otherwise `crush.json` in the smolagent checkout. Change `providers.waarn.base_url` to the proxy's OpenAI-compatible API base URL, including any required path prefix and `/v1` (or whatever base path your proxy specifies). For example, a host proxy on port 8080 with a `/custom/v1` base path would use:

```json
"base_url": "http://10.0.2.2:8080/custom/v1"
```

The URL must be reachable **from the microVM**: `10.0.2.2` is QEMU's host gateway, while `127.0.0.1` inside the VM refers to the VM itself. For a remote proxy, use its reachable hostname and HTTPS URL. `run.sh` injects `crush.json` when it launches the VM.

To use another OpenAI API-compatible proxy, keep `providers.waarn.type` as `openai-compat`, set its `base_url` as above, and replace the entries in `providers.waarn.models` with model IDs and limits supported by that proxy. The `waarn` provider name can remain unchanged. For example, replace the `models` array with:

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

Substitute the proxy's actual model ID and limits, then select that model in Crush. If the proxy requires a key, set `WAARN_API_KEY` to its key: the existing `api_key` setting references that variable, and `run.sh` forwards it to the VM. Avoid putting the key directly in `crush.json`.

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

Reload your shell (e.g., `source ~/.zshrc`), then run `smolagent` inside any project directory (or `smolagent /path/to/project`).

> **Hint:** `run.sh` automatically forwards `WAARN_API_KEY` from your environment. Either export it in your shell config (`export WAARN_API_KEY="your-key"` in bash/zsh, or `set -gx WAARN_API_KEY "your-key"` in fish) or pass it inline when invoking the alias:
> ```sh
> WAARN_API_KEY=your-key smolagent
> ```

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

## Start on Boot and Halt on Host Shutdown

For unattended/background VMs, run `startnb.sh` in the foreground under your host service manager (`launchd` on macOS, `systemd` on Linux):

- Do **not** pass `-d` (the service manager supervises the process and sends `SIGTERM` on shutdown).
- Do **not** use `-P` / `use_pty=y` (no TTY is attached at boot). Use `-t <port>` (e.g., `-t 4444`) to expose the serial console over TCP (`nc 127.0.0.1 4444`), or run `sshd` inside the guest.
- **Clean guest halt:** `startnb.sh` traps `SIGTERM` and stops QEMU. This is safe out of the box for read-only roots (`MOUNTRO=y`). For read-write images, send `halt -p` over SSH or trigger an ACPI powerdown via QMP before stopping QEMU.

### macOS (`launchd`)

1. Create a wrapper script (e.g. `service-run.sh`, `chmod +x`):

   ```sh
   #!/bin/sh
   cd /Users/polera/org/projects/smolagent/smolBSD || exit 1
   exec ./startnb.sh \
     -k kernels/evbarm-aarch64/smolbsd \
     -i images/crush-evbarm-aarch64:latest.img \
     -m 1024 \
     -t 4444 \
     -w /Users/polera/org/projects/smolagent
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
       <string>/Users/polera/org/projects/smolagent/service-run.sh</string>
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
ExecStart=/path/to/smolagent/smolBSD/startnb.sh -k kernels/amd64/smolbsd -i images/crush-amd64:latest.img -m 1024 -t 4444 -w /path/to/project -x "-qmp unix:/tmp/qmp-crush.sock,server,nowait"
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
