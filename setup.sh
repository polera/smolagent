#!/bin/sh
set -e

SCRIPT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
SMOLBSD_DIR="${SCRIPT_DIR}/smolBSD"
SMOLBSD_COMMIT="13c2b61e60918c3dbaf1c47fae78f26661026ccb"

OS=$(uname -s)
case "$OS" in
Darwin)
	if ! command -v brew >/dev/null 2>&1; then
		echo "Homebrew is required on macOS: https://brew.sh" >&2
		exit 1
	fi
	echo "Installing smolBSD dependencies via Homebrew..."
	brew install curl git bmake qemu socat jq lsof picocom
	MAKE_EXTRA="NOSUDO=1"
	;;
Linux)
	if command -v apt-get >/dev/null 2>&1; then
		case "$(uname -m)" in
		aarch64|arm64) QEMU_PKG="qemu-system-arm" ;;
		*) QEMU_PKG="qemu-system-x86" ;;
		esac
		echo "Installing smolBSD dependencies via apt-get..."
		sudo apt-get update
		sudo apt-get install -y curl git bmake "${QEMU_PKG}" uuid-runtime binutils libarchive-tools gdisk socat jq lsof picocom
	else
		echo "Please ensure curl, git, bmake, qemu, uuidgen, nm, bsdtar, sgdisk, socat, jq, lsof, and picocom are installed." >&2
	fi
	MAKE_EXTRA=""
	;;
NetBSD)
	MAKE_EXTRA=""
	;;
*)
	echo "Unsupported host OS: $OS" >&2
	exit 1
	;;
esac

if [ ! -d "${SMOLBSD_DIR}/.git" ]; then
	echo "Cloning smolBSD (${SMOLBSD_COMMIT}) into ${SMOLBSD_DIR}..."
	mkdir -p "${SMOLBSD_DIR}"
	git -C "${SMOLBSD_DIR}" init -q
	git -C "${SMOLBSD_DIR}" remote add origin https://github.com/NetBSDfr/smolBSD.git
	git -C "${SMOLBSD_DIR}" fetch --depth 1 origin "${SMOLBSD_COMMIT}"
	git -C "${SMOLBSD_DIR}" checkout -q FETCH_HEAD
fi

SHUTDOWN_TMP=
RESIZE_RECIPE=
cleanup() {
	trap - EXIT
	if [ -n "${SHUTDOWN_TMP}" ]; then
		rm -f "${SHUTDOWN_TMP}"
	fi
	if [ -n "${RESIZE_RECIPE}" ]; then
		rm -f "${RESIZE_RECIPE}"
	fi
}
trap cleanup EXIT
trap 'cleanup; exit 129' HUP
trap 'cleanup; exit 130' INT
trap 'cleanup; exit 143' TERM

SHUTDOWN_SCRIPT="${SMOLBSD_DIR}/service/common/shutdown"
if [ -f "${SHUTDOWN_SCRIPT}" ] && grep -q '^halt -lq$' "${SHUTDOWN_SCRIPT}"; then
	SHUTDOWN_TMP=$(mktemp "${SHUTDOWN_SCRIPT}.tmp.XXXXXX")
	sed '/^halt -lq$/d' "${SHUTDOWN_SCRIPT}" > "${SHUTDOWN_TMP}"
	cat >> "${SHUTDOWN_TMP}" <<'EOF'
sync
case "$(uname -m)" in
evbarm*) poweroff -lnq ;;
*) reboot -lnq ;;
esac
EOF
	chmod 644 "${SHUTDOWN_TMP}"
	mv "${SHUTDOWN_TMP}" "${SHUTDOWN_SCRIPT}"
	SHUTDOWN_TMP=
fi

echo "Building crush microVM image..."
cd "${SMOLBSD_DIR}"
RESIZE_RECIPE=$(mktemp smolerfiles/SMOLerfile.crush-resize.XXXXXX)
awk '
	/^ARG CONF_FILES=/ {
		print "ARG CONF_FILES=/var/qemufwcfg/opt/org.smolbsd.file.crush /mnt/crush.json"
		print "ARG CONF_MODE=600"
		files = 1
		next
	}
	/^ARG CONF_TARGET=/ {
		print "ARG CONF_TARGET=.config/crush/crush.json"
		target = 1
		next
	}
	{ print }
	$0 == "INCLUDE smolerfiles/agent.inc" {
		print "USER root"
		print "RUN echo '\''if [ \"${SMOLAGENT_RESIZE_SHARE:-}\" = 1 ] && [ -r /var/qemufwcfg/opt/org.smolbsd.file.resize_helper ]; then /bin/sh /var/qemufwcfg/opt/org.smolbsd.file.resize_helper 3</dev/console </dev/null >/dev/null 2>&1 & fi'\'' >>/etc/rc.local"
		print "USER crush"
		print "RUN echo '\''set -as terminal-features \",tmux-256color:sync:RGB\"'\'' >>.tmux.conf"
		agent = 1
	}
	$0 == "INCLUDE smolerfiles/agent-launch.inc" {
		print "RUN sed -i.bak '\''/^[[:space:]]*chown -R crush /d'\'' cmd.sh && ! cmp -s cmd.sh cmd.sh.bak && ! grep -q '\''chown -R crush '\'' cmd.sh && rm cmd.sh.bak"
		print "RUN sed -i.bak '\''s|^[[:space:]]*crush$|if [ -z \"${WAARN_API_KEY:-}\" ] \\&\\& [ -r /var/qemufwcfg/opt/org.smolbsd.file.waarn_api_key ]; then IFS= read -r WAARN_API_KEY </var/qemufwcfg/opt/org.smolbsd.file.waarn_api_key; export WAARN_API_KEY; fi; crush --cwd /mnt --data-dir /home/crush/.local/share/crush/mnt|'\'' .profile && ! cmp -s .profile .profile.bak && grep -q -- '\''--cwd /mnt --data-dir /home/crush/.local/share/crush/mnt'\'' .profile && rm .profile.bak"
		launch = 1
	}
	END { if (!files || !target || !agent || !launch) exit 1 }
' smolerfiles/SMOLerfile.crush > "$RESIZE_RECIPE" || {
	echo "Could not configure the upstream Crush recipe." >&2
	exit 1
}
set -- -y
if [ -n "${MAKE_EXTRA}" ]; then
	set -- "$@" "${MAKE_EXTRA}"
fi
./smoler.sh build "$@" "$RESIZE_RECIPE"

echo "Setup complete. Run ./run.sh [project-dir] to start the microVM."
