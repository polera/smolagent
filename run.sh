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
	*[[:space:],\"\'\\\`\$\\\;\&\|\<\>\(\)\*\?\[\]\#\~\!]*)
		echo "Unsupported characters in $1: $2" >&2
		exit 1
		;;
	esac
}

check_safe_extra() {
	case "$2" in
	*[\"\'\\\`\$\\\;\&\|\<\>\(\)\*\?\[\]\#\~\!]*|*"
"*)
		echo "Unsupported characters in $1: $2" >&2
		exit 1
		;;
	esac
}

check_ident() {
	case "$2" in
	''|[0-9]*|*[!A-Za-z0-9_]*)
		echo "Invalid $1 name: $2" >&2
		exit 1
		;;
	esac
}

validate_fw_env_list() {
	_rest=$1
	while [ -n "${_rest}" ]; do
		case "${_rest}" in
		*,*)
			_entry=${_rest%%,*}
			_rest=${_rest#*,}
			;;
		*)
			_entry=${_rest}
			_rest=
			;;
		esac
		case "${_entry}" in
		*=*)
			_k=${_entry%%=*}
			_v=${_entry#*=}
			;;
		*)
			echo "Invalid -e entry (expected KEY=VALUE): ${_entry}" >&2
			exit 1
			;;
		esac
		check_ident "environment variable" "${_k}"
		if [ "${_k}" = "OSC7577_TOKEN" ]; then
			echo "Refusing to forward OSC7577_TOKEN into the microVM." >&2
			exit 1
		fi
		check_safe_arg "environment value for ${_k}" "${_v}"
	done
}

validate_fw_files_list() {
	_rest=$1
	while [ -n "${_rest}" ]; do
		case "${_rest}" in
		*,*)
			_entry=${_rest%%,*}
			_rest=${_rest#*,}
			;;
		*)
			_entry=${_rest}
			_rest=
			;;
		esac
		case "${_entry}" in
		*=*)
			_k=${_entry%%=*}
			_p=${_entry#*=}
			;;
		*)
			echo "Invalid -E entry (expected NAME=PATH): ${_entry}" >&2
			exit 1
			;;
		esac
		check_ident "fw_cfg file" "${_k}"
		check_safe_arg "fw_cfg file path for ${_k}" "${_p}"
		if [ ! -r "${_p}" ]; then
			echo "fw_cfg file not found or unreadable: ${_p}" >&2
			exit 1
		fi
	done
}

CRUSH_CONFIG="${SCRIPT_DIR}/vm/crush.json"
if [ -n "${HOME:-}" ] && [ -f "${HOME}/.config/crush/crush.json" ]; then
	CRUSH_CONFIG="${HOME}/.config/crush/crush.json"
fi

if [ ! -r "${CRUSH_CONFIG}" ]; then
	echo "Crush config not found or unreadable: ${CRUSH_CONFIG}" >&2
	exit 1
fi

check_safe_arg "project directory" "${WORKDIR}"
check_safe_arg "script directory" "${SCRIPT_DIR}"
check_safe_arg "crush config path" "${CRUSH_CONFIG}"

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
	-f|-f*)
		echo "Option -f is not allowed in run.sh." >&2
		exit 1
		;;
	-w|-w*)
		echo "Option -w is managed by run.sh; pass project-dir as the first argument." >&2
		exit 1
		;;
	-e)
		if [ "${I}" -ge "${ARGC}" ]; then
			echo "Option -e requires an argument." >&2
			exit 1
		fi
		validate_fw_env_list "$1"
		USER_FW_ENV="${USER_FW_ENV}${USER_FW_ENV:+,}$1"
		shift
		I=$((I + 1))
		;;
	-e*)
		_val=${arg#-e}
		validate_fw_env_list "${_val}"
		USER_FW_ENV="${USER_FW_ENV}${USER_FW_ENV:+,}${_val}"
		;;
	-E)
		if [ "${I}" -ge "${ARGC}" ]; then
			echo "Option -E requires an argument." >&2
			exit 1
		fi
		validate_fw_files_list "$1"
		USER_FW_FILES="${USER_FW_FILES}${USER_FW_FILES:+,}$1"
		shift
		I=$((I + 1))
		;;
	-E*)
		_val=${arg#-E}
		validate_fw_files_list "${_val}"
		USER_FW_FILES="${USER_FW_FILES}${USER_FW_FILES:+,}${_val}"
		;;
	-x)
		if [ "${I}" -ge "${ARGC}" ]; then
			echo "Option -x requires an argument." >&2
			exit 1
		fi
		check_safe_extra "-x argument" "$1"
		USER_EXTRA="${USER_EXTRA}${USER_EXTRA:+ }$1"
		shift
		I=$((I + 1))
		;;
	-x*)
		_val=${arg#-x}
		check_safe_extra "-x argument" "${_val}"
		USER_EXTRA="${USER_EXTRA}${USER_EXTRA:+ }${_val}"
		;;
	-a|-c|-i|-k|-l|-m|-n|-p|-r|-t|-X)
		if [ "${I}" -ge "${ARGC}" ]; then
			echo "Option ${arg} requires an argument." >&2
			exit 1
		fi
		check_safe_arg "option ${arg} argument" "$1"
		set -- "$@" "${arg}" "$1"
		shift
		I=$((I + 1))
		;;
	--)
		set -- "$@" "${arg}"
		while [ "${I}" -lt "${ARGC}" ]; do
			check_safe_arg "pass-through argument" "$1"
			set -- "$@" "$1"
			shift
			I=$((I + 1))
		done
		;;
	*)
		check_safe_arg "pass-through argument" "${arg}"
		set -- "$@" "${arg}"
		;;
	esac
done

find_rex_bin() {
	if _bin=$(command -v rex 2>/dev/null) && [ -n "${_bin}" ]; then
		printf '%s\n' "${_bin}"
		return 0
	fi
	if [ -n "${REX_BIN_DIR:-}" ] && [ -x "${REX_BIN_DIR}/rex" ]; then
		printf '%s\n' "${REX_BIN_DIR}/rex"
		return 0
	fi
	return 1
}

IN_REX=0
REX_BIN=
REX_RESIZE_SCRIPT="${SCRIPT_DIR}/rex-resize.lua"
case "${SMOLAGENT_REX:-auto}" in
0)
	IN_REX=0
	;;
auto)
	if [ -n "${REX_BLOCK:-}" ] && [ -n "${REX_SERVER:-}" ]; then
		REX_BIN=$(find_rex_bin || true)
		if [ -n "${REX_BIN}" ]; then
			IN_REX=1
		fi
	fi
	;;
1)
	if [ -z "${REX_BLOCK:-}" ] || [ -z "${REX_SERVER:-}" ]; then
		echo "SMOLAGENT_REX=1 requires REX_BLOCK and REX_SERVER." >&2
		exit 1
	fi
	REX_BIN=$(find_rex_bin || true)
	if [ -z "${REX_BIN}" ]; then
		echo "SMOLAGENT_REX=1 requires rex on PATH or in REX_BIN_DIR." >&2
		exit 1
	fi
	IN_REX=1
	;;
*)
	echo "SMOLAGENT_REX must be auto, 0, or 1: ${SMOLAGENT_REX}" >&2
	exit 1
	;;
esac

emit_rex_status() {
	[ "${IN_REX}" = 1 ] || return 0
	[ -t 1 ] || return 0
	command -v base64 >/dev/null 2>&1 || return 0
	_state=$1
	_msg=$(printf '%s' "$2" | tr -d '\000-\037\177' | cut -c1-120)
	_encoded=$(printf '%s' "${_msg}" | base64 | tr -d '\r\n') || return 0
	printf '\033]7501;state=%s:app=smolagent:msg=%s\033\\' "${_state}" "${_encoded}" 2>/dev/null || :
}

run_poll_resize() {
	last=$1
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
}

TMPBASE="${TMPDIR:-/tmp}"
case "${TMPBASE}" in
*[[:space:],\"\'\\\`\$\\\;\&\|\<\>\(\)\*\?\[\]\#\~\!]*) TMPBASE="/tmp" ;;
esac
CONF_DIR=
SVC=
RESIZE_DIR=
RESIZE_FILE=
RESIZE_TMP=
RESIZE_PID=
PROJECT_NAME=$(basename -- "${WORKDIR}")
VM_STARTED=0
INTERRUPTED=0
cleanup() {
	_status=$?
	trap - EXIT
	if [ -n "${RESIZE_PID}" ]; then
		kill "${RESIZE_PID}" 2>/dev/null || :
		wait "${RESIZE_PID}" 2>/dev/null || :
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
	if [ "${VM_STARTED}" = 1 ]; then
		if [ "${INTERRUPTED}" = 1 ]; then
			emit_rex_status idle "Stopped ${PROJECT_NAME}"
		elif [ "${_status}" -eq 0 ]; then
			emit_rex_status done "Exited ${PROJECT_NAME}"
		else
			emit_rex_status error "Failed ${PROJECT_NAME} (exit ${_status})"
		fi
	fi
}
trap cleanup EXIT
trap 'INTERRUPTED=1; cleanup; exit 129' HUP
trap 'INTERRUPTED=1; cleanup; exit 130' INT
trap 'INTERRUPTED=1; cleanup; exit 143' TERM

CONF_DIR=$(mktemp -d "${TMPBASE%/}/crush-$$.XXXXXX")
chmod 700 "${CONF_DIR}"
SVC="${CONF_DIR##*/}"
CONF="${CONF_DIR}/${SVC}.conf"
cat > "${CONF}" <<EOF
img="${IMG}"
root="NAME=crushroot"
EOF

FW_FILES="crush=${CRUSH_CONFIG}"
FW_ENV=
QEMU_EXTRA="-snapshot -no-reboot"

if [ -n "${WAARN_API_KEY:-}" ]; then
	WAARN_KEY_FILE="${CONF_DIR}/waarn_api_key"
	(umask 077 && printf '%s\n' "${WAARN_API_KEY}" > "${WAARN_KEY_FILE}")
	chmod 600 "${WAARN_KEY_FILE}"
	FW_FILES="${FW_FILES},waarn_api_key=${WAARN_KEY_FILE}"
fi

if [ "${SMOLAGENT_RESIZE:-1}" = 1 ] && [ -t 0 ]; then
	RESIZE_DIR="${CONF_DIR}/resize"
	mkdir -m 755 "${RESIZE_DIR}"
	RESIZE_FILE="${RESIZE_DIR}/size"
	RESIZE_TMP="${RESIZE_DIR}/size.tmp"
	FW_FILES="${FW_FILES},resize_helper=${SCRIPT_DIR}/serial-resize.sh"
	FW_ENV="SMOLAGENT_RESIZE_SHARE=1"
	QEMU_EXTRA="${QEMU_EXTRA} -fsdev local,path=${RESIZE_DIR},security_model=none,readonly=on,id=resize0 -device virtio-9p-device,fsdev=resize0,mount_tag=resize0"
	if [ "${IN_REX}" = 1 ] && [ -r "${REX_RESIZE_SCRIPT}" ]; then
		initial_size=
		if initial_size=$(stty size </dev/tty 2>/dev/null); then
			printf '%s\n' "${initial_size}" > "${RESIZE_TMP}" &&
				chmod 644 "${RESIZE_TMP}" &&
				mv -f "${RESIZE_TMP}" "${RESIZE_FILE}" || :
		fi
		(
			rex_pid=
			stop_rex() {
				if [ -n "${rex_pid}" ]; then
					kill "${rex_pid}" 2>/dev/null || :
					wait "${rex_pid}" 2>/dev/null || :
				fi
				exit 0
			}
			trap stop_rex HUP INT TERM
			(
				umask 022
				exec "${REX_BIN}" do -b "${REX_BLOCK}" "${REX_RESIZE_SCRIPT}" \
					"block_id=${REX_BLOCK}" \
					"size_file=${RESIZE_FILE}" \
					"tmp_file=${RESIZE_TMP}"
			) </dev/null >/dev/null 2>&1 &
			rex_pid=$!
			if ! wait "${rex_pid}" 2>/dev/null; then
				rex_pid=
				run_poll_resize "${initial_size}"
			fi
		) &
		RESIZE_PID=$!
	else
		run_poll_resize "" &
		RESIZE_PID=$!
	fi
fi

if [ -n "${USER_FW_FILES}" ]; then
	FW_FILES="${FW_FILES},${USER_FW_FILES}"
fi
if [ -n "${USER_FW_ENV}" ]; then
	FW_ENV="${FW_ENV}${FW_ENV:+,}${USER_FW_ENV}"
fi
if [ -n "${USER_EXTRA}" ]; then
	QEMU_EXTRA="${QEMU_EXTRA} ${USER_EXTRA}"
fi

set -- -f "${CONF}" -c "${CPUS}" -m "${MEM}" -w "${WORKDIR}" -E "${FW_FILES}" -x "${QEMU_EXTRA}" "$@"
if [ -n "${FW_ENV}" ]; then
	set -- "$@" -e "${FW_ENV}"
fi

VM_STARTED=1
emit_rex_status working "Running ${PROJECT_NAME}"
./startnb.sh "$@"
