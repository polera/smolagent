#!/bin/sh
set -e

SCRIPT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
SMOLBSD_DIR="${SCRIPT_DIR}/smolBSD"

if [ ! -d "${SMOLBSD_DIR}" ]; then
	echo "smolBSD not found at ${SMOLBSD_DIR}. Run ./setup.sh first." >&2
	exit 1
fi

if [ $# -ge 1 ]; then
	if [ -d "$1" ]; then
		WORKDIR=$(CDPATH= cd -- "$1" && pwd)
		shift
	else
		case "$1" in
		-*)
			WORKDIR=$(pwd)
			;;
		*)
			echo "Project directory not found: $1" >&2
			exit 1
			;;
		esac
	fi
else
	WORKDIR=$(pwd)
fi

check_safe_arg() {
	case "$2" in
	*[[:space:],\"\'\`\$\\\;\&\|\<\>\(\)\*\?\[\]\#\~\!]*)
		echo "Unsupported characters in $1: $2" >&2
		exit 1
		;;
	esac
}

CRUSH_CONFIG="${SCRIPT_DIR}/crush.json"
USING_HOST_CONFIG=0
if [ -n "${HOME:-}" ] && [ -f "${HOME}/.config/crush/crush.json" ]; then
	CRUSH_CONFIG="${HOME}/.config/crush/crush.json"
	USING_HOST_CONFIG=1
fi

if [ ! -r "${CRUSH_CONFIG}" ]; then
	echo "Crush config not found or unreadable: ${CRUSH_CONFIG}" >&2
	exit 1
fi

check_safe_arg "project directory" "${WORKDIR}"
check_safe_arg "script directory" "${SCRIPT_DIR}"
check_safe_arg "crush config path" "${CRUSH_CONFIG}"
if [ -n "${WAARN_API_KEY:-}" ]; then
	check_safe_arg "WAARN_API_KEY" "${WAARN_API_KEY}"
fi

CPUS="${SMOLAGENT_CPUS:-2}"
case "${CPUS}" in
''|*[!0-9]*)
	echo "SMOLAGENT_CPUS must be a positive integer: ${SMOLAGENT_CPUS}" >&2
	exit 1
	;;
esac
CPUS=$(printf '%s' "${CPUS}" | sed 's/^0*//')
if [ -z "${CPUS}" ]; then
	echo "SMOLAGENT_CPUS must be a positive integer: ${SMOLAGENT_CPUS}" >&2
	exit 1
fi

MEM="${SMOLAGENT_MEM:-1024}"
case "${MEM}" in
''|*[!0-9]*)
	echo "SMOLAGENT_MEM must be a positive integer: ${SMOLAGENT_MEM}" >&2
	exit 1
	;;
esac
MEM=$(printf '%s' "${MEM}" | sed 's/^0*//')
if [ -z "${MEM}" ]; then
	echo "SMOLAGENT_MEM must be a positive integer: ${SMOLAGENT_MEM}" >&2
	exit 1
fi

cd "${SMOLBSD_DIR}"
ARCH=$(scripts/uname.sh -m)
IMG="images/crush-${ARCH}:latest.img"

if [ ! -f "${IMG}" ]; then
	echo "Crush image not found at ${SMOLBSD_DIR}/${IMG}. Run ./setup.sh first." >&2
	exit 1
fi

if [ "${USING_HOST_CONFIG}" = 0 ] && [ ! -e "${WORKDIR}/crush.json" ] && [ ! -L "${WORKDIR}/crush.json" ]; then
	if [ -w "${WORKDIR}" ]; then
		(set -C; cat <"${CRUSH_CONFIG}" >"${WORKDIR}/crush.json") 2>/dev/null || :
	fi
fi

USER_FW_ENV=
USER_FW_FILES=
USER_EXTRA=
ARGC=$#
I=0
while [ "${I}" -lt "${ARGC}" ]; do
	arg=$1
	shift
	I=$((I + 1))
	case "${arg}" in
	-e)
		if [ "${I}" -ge "${ARGC}" ]; then
			echo "Option -e requires an argument." >&2
			exit 1
		fi
		USER_FW_ENV="${USER_FW_ENV}${USER_FW_ENV:+,}$1"
		shift
		I=$((I + 1))
		;;
	-e*)
		USER_FW_ENV="${USER_FW_ENV}${USER_FW_ENV:+,}${arg#-e}"
		;;
	-E)
		if [ "${I}" -ge "${ARGC}" ]; then
			echo "Option -E requires an argument." >&2
			exit 1
		fi
		USER_FW_FILES="${USER_FW_FILES}${USER_FW_FILES:+,}$1"
		shift
		I=$((I + 1))
		;;
	-E*)
		USER_FW_FILES="${USER_FW_FILES}${USER_FW_FILES:+,}${arg#-E}"
		;;
	-x)
		if [ "${I}" -ge "${ARGC}" ]; then
			echo "Option -x requires an argument." >&2
			exit 1
		fi
		USER_EXTRA="${USER_EXTRA}${USER_EXTRA:+ }$1"
		shift
		I=$((I + 1))
		;;
	-x*)
		USER_EXTRA="${USER_EXTRA}${USER_EXTRA:+ }${arg#-x}"
		;;
	--)
		set -- "$@" "${arg}"
		while [ "${I}" -lt "${ARGC}" ]; do
			set -- "$@" "$1"
			shift
			I=$((I + 1))
		done
		;;
	*)
		set -- "$@" "${arg}"
		;;
	esac
done

TMPBASE="${TMPDIR:-/tmp}"
case "${TMPBASE}" in
*[[:space:],\"\'\`\$\\\;\&\|\<\>\(\)\*\?\[\]\#\~\!]*) TMPBASE="/tmp" ;;
esac
CONF_DIR=
SVC=
RESIZE_FILE=
RESIZE_TMP=
RESIZE_PID=
cleanup() {
	trap - EXIT
	if [ -n "${RESIZE_PID}" ]; then
		kill "${RESIZE_PID}" 2>/dev/null || :
		wait "${RESIZE_PID}" 2>/dev/null || :
	fi
	if [ -n "${RESIZE_TMP}" ]; then
		rm -f "${RESIZE_TMP}"
	fi
	if [ -n "${RESIZE_FILE}" ]; then
		rm -f "${RESIZE_FILE}"
	fi
	if [ -n "${CONF_DIR}" ]; then
		rm -rf "${CONF_DIR}"
	fi
	if [ -n "${SVC}" ]; then
		rm -f "${SMOLBSD_DIR}/qemu-${SVC}.pid" \
			"${SMOLBSD_DIR}/qemu-${SVC}.halted" \
			"${SMOLBSD_DIR}/qemu-${SVC}.pty" \
			"${SMOLBSD_DIR}/qemu-${SVC}.err"
	fi
}
trap cleanup EXIT
trap 'cleanup; exit 129' HUP
trap 'cleanup; exit 130' INT
trap 'cleanup; exit 143' TERM

CONF_DIR=$(mktemp -d "${TMPBASE%/}/crush-$$.XXXXXX")
SVC="${CONF_DIR##*/}"
CONF="${CONF_DIR}/${SVC}.conf"
cat > "${CONF}" <<EOF
img="${IMG}"
root="NAME=crushroot"
EOF

FW_FILES="crush=${CRUSH_CONFIG}"
FW_ENV=
if [ "${SMOLAGENT_RESIZE:-1}" = 1 ] && [ -t 0 ] && [ -w "${WORKDIR}" ]; then
	RESIZE_FILE=$(mktemp "${WORKDIR}/.smolagent-size.XXXXXX")
	RESIZE_TMP="${RESIZE_FILE}.tmp"
	chmod 644 "${RESIZE_FILE}"
	FW_FILES="${FW_FILES},resize_helper=${SCRIPT_DIR}/serial-resize.sh"
	FW_ENV="SMOLAGENT_SIZE_FILE=${RESIZE_FILE##*/}"
	(
		last=
		sleep_pid=
		stop_resize() {
			if [ -n "${sleep_pid}" ]; then
				kill "${sleep_pid}" 2>/dev/null || :
			fi
			exit 0
		}
		trap ':' WINCH 2>/dev/null || :
		trap stop_resize HUP INT TERM
		while :; do
			size=$(stty size </dev/tty 2>/dev/null) || break
			if [ "${size}" != "${last}" ]; then
				if printf '%s\n' "${size}" > "${RESIZE_TMP}" &&
				   chmod 644 "${RESIZE_TMP}" &&
				   mv -f "${RESIZE_TMP}" "${RESIZE_FILE}"; then
					last=${size}
				fi
			fi
			sleep 2 &
			sleep_pid=$!
			if ! wait "${sleep_pid}" 2>/dev/null; then
				kill "${sleep_pid}" 2>/dev/null || :
				wait "${sleep_pid}" 2>/dev/null || :
			fi
			sleep_pid=
		done
	) &
	RESIZE_PID=$!
fi

if [ -n "${USER_FW_FILES}" ]; then
	FW_FILES="${FW_FILES},${USER_FW_FILES}"
fi
if [ -n "${WAARN_API_KEY:-}" ]; then
	FW_ENV="${FW_ENV}${FW_ENV:+,}WAARN_API_KEY=${WAARN_API_KEY}"
fi
if [ -n "${USER_FW_ENV}" ]; then
	FW_ENV="${FW_ENV}${FW_ENV:+,}${USER_FW_ENV}"
fi
QEMU_EXTRA="-snapshot -no-reboot"
if [ -n "${USER_EXTRA}" ]; then
	QEMU_EXTRA="${QEMU_EXTRA} ${USER_EXTRA}"
fi

set -- -f "${CONF}" -c "${CPUS}" -m "${MEM}" -w "${WORKDIR}" -E "${FW_FILES}" -x "${QEMU_EXTRA}" "$@"
if [ -n "${FW_ENV}" ]; then
	set -- "$@" -e "${FW_ENV}"
fi

./startnb.sh "$@"
