#!/bin/sh
set -e

SCRIPT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
SMOLBSD_DIR="${SCRIPT_DIR}/smolBSD"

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
		echo "Installing smolBSD dependencies via apt-get..."
		sudo apt-get update
		sudo apt-get install -y curl git bmake qemu-system-x86 uuid-runtime binutils libarchive-tools gdisk socat jq lsof picocom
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
	echo "Cloning smolBSD into ${SMOLBSD_DIR}..."
	git clone --depth 1 https://github.com/NetBSDfr/smolBSD.git "${SMOLBSD_DIR}"
fi

SHUTDOWN_SCRIPT="${SMOLBSD_DIR}/service/common/shutdown"
if [ -f "${SHUTDOWN_SCRIPT}" ] && grep -q '^halt -lq$' "${SHUTDOWN_SCRIPT}"; then
	SHUTDOWN_TMP="${SHUTDOWN_SCRIPT}.tmp"
	sed '/^halt -lq$/d' "${SHUTDOWN_SCRIPT}" > "${SHUTDOWN_TMP}"
	cat >> "${SHUTDOWN_TMP}" <<'EOF'
sync
case "$(uname -m)" in
evbarm*) poweroff -lnq ;;
*) reboot -lnq ;;
esac
EOF
	mv "${SHUTDOWN_TMP}" "${SHUTDOWN_SCRIPT}"
fi

echo "Building crush microVM image..."
cd "${SMOLBSD_DIR}"
RESIZE_RECIPE=$(mktemp smolerfiles/SMOLerfile.crush-resize.XXXXXX)
trap 'rm -f "$RESIZE_RECIPE"' EXIT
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
		print "RUN echo '\''if [ -n \"\\${SMOLAGENT_SIZE_FILE:-}\" ] && [ -r /var/qemufwcfg/opt/org.smolbsd.file.resize_helper ]; then /bin/sh /var/qemufwcfg/opt/org.smolbsd.file.resize_helper 3</dev/console </dev/null >/dev/null 2>&1 & fi'\'' >>/etc/rc.local"
		print "USER crush"
	}
	$0 == "INCLUDE smolerfiles/agent-launch.inc" {
		print "RUN sed -i.bak '\''/^[[:space:]]*chown -R crush /d'\'' cmd.sh && rm cmd.sh.bak"
		print "RUN sed -i.bak '\''s|^[[:space:]]*crush$|crush --cwd /mnt --data-dir /home/crush/.local/share/crush/mnt|'\'' .profile && rm .profile.bak"
		launch = 1
	}
	END { if (!files || !target || !launch) exit 1 }
' smolerfiles/SMOLerfile.crush > "$RESIZE_RECIPE" || {
	echo "Could not configure the upstream Crush recipe." >&2
	exit 1
}
./smoler.sh build -y ${MAKE_EXTRA} "$RESIZE_RECIPE"

echo "Setup complete. Run ./run.sh [project-dir] to start the microVM."
