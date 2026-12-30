#!/bin/sh
set -e

SCRIPT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
SMOLBSD_DIR="${SCRIPT_DIR}/smolBSD"

if [ ! -d "${SMOLBSD_DIR}" ]; then
	echo "smolBSD not found at ${SMOLBSD_DIR}. Run ./setup.sh first." >&2
	exit 1
fi

if [ $# -ge 1 ] && [ -d "$1" ]; then
	WORKDIR=$(CDPATH= cd -- "$1" && pwd)
	shift
else
	WORKDIR=$(pwd)
fi

cd "${SMOLBSD_DIR}"
ARCH=$(scripts/uname.sh -m)
IMG="images/crush-${ARCH}:latest.img"

TMPBASE="${TMPDIR:-/tmp}"
case "${TMPBASE}" in
*[[:space:]]*) TMPBASE="/tmp" ;;
esac
TMPCONF=$(mktemp "${TMPBASE%/}/crush-$$.XXXXXX")
CONF="${TMPCONF}.conf"
mv "${TMPCONF}" "${CONF}"
SVC=$(basename "${CONF}" .conf)
cleanup() {
	rm -f "${TMPCONF}" "${CONF}" "${SMOLBSD_DIR}/qemu-${SVC}.pid"
}
trap cleanup EXIT
trap 'cleanup; exit 129' HUP
trap 'cleanup; exit 130' INT
trap 'cleanup; exit 143' TERM
cat > "${CONF}" <<EOF
img="${IMG}"
root="NAME=crushroot"
EOF

set -- -f "${CONF}" -m 1024 -w "${WORKDIR}" -E "crush=${SCRIPT_DIR}/crush.json" -x "-snapshot -no-reboot" "$@"
if [ -n "${WAARN_API_KEY:-}" ]; then
	set -- "$@" -e "WAARN_API_KEY=${WAARN_API_KEY}"
fi

./startnb.sh "$@"
