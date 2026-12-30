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

CRUSH_CONFIG="${SCRIPT_DIR}/crush.json"
if [ -n "${HOME:-}" ] && [ -f "${HOME}/.config/crush/crush.json" ]; then
	CRUSH_CONFIG="${HOME}/.config/crush/crush.json"
elif [ ! -e "${WORKDIR}/crush.json" ] && [ ! -L "${WORKDIR}/crush.json" ]; then
	cp -i "${CRUSH_CONFIG}" "${WORKDIR}/crush.json" </dev/null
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
RESIZE_FILE=
RESIZE_PID=
cleanup() {
	if [ -n "${RESIZE_PID}" ]; then
		kill "${RESIZE_PID}" 2>/dev/null || :
		wait "${RESIZE_PID}" 2>/dev/null || :
	fi
	if [ -n "${RESIZE_FILE}" ]; then
		rm -f "${RESIZE_FILE}"
	fi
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

FW_FILES="crush=${CRUSH_CONFIG}"
FW_ENV=
if [ "${SMOLAGENT_RESIZE:-1}" = 1 ] && [ -t 0 ]; then
	RESIZE_FILE=$(mktemp "${WORKDIR}/.smolagent-size.XXXXXX")
	chmod 644 "${RESIZE_FILE}"
	FW_FILES="${FW_FILES},resize_helper=${SCRIPT_DIR}/serial-resize.sh"
	FW_ENV="SMOLAGENT_SIZE_FILE=${RESIZE_FILE##*/}"
	(
		last=
		while :; do
			size=$(stty size </dev/tty 2>/dev/null) || break
			if [ "${size}" != "${last}" ]; then
				printf '%s\n' "${size}" > "${RESIZE_FILE}"
				last=${size}
			fi
			sleep 0.25
		done
	) &
	RESIZE_PID=$!
fi
set -- -f "${CONF}" -m 1024 -w "${WORKDIR}" -E "${FW_FILES}" -x "-snapshot -no-reboot" "$@"
if [ -n "${WAARN_API_KEY:-}" ]; then
	FW_ENV="${FW_ENV}${FW_ENV:+,}WAARN_API_KEY=${WAARN_API_KEY}"
fi
if [ -n "${FW_ENV}" ]; then
	set -- "$@" -e "${FW_ENV}"
fi

./startnb.sh "$@"
