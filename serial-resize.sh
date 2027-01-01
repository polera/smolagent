#!/bin/sh

[ "${SMOLAGENT_RESIZE_SHARE:-}" = 1 ] || exit 0

mount_dir=/var/run/smolagent-resize
size_file=${mount_dir}/size

if ! mount | grep -q " ${mount_dir} "; then
	mkdir -p "${mount_dir}" || exit 0
	if [ ! -e /dev/vio9p1 ] && [ -f /etc/MAKEDEV ]; then
		(cd /dev && sh /etc/MAKEDEV vio9p1) >/dev/null 2>&1 || exit 0
	fi
	mount_9p -cu -o ro /dev/vio9p1 "${mount_dir}" >/dev/null 2>&1 || exit 0
fi

last=
fast=0
while :; do
	if [ ! -L "$size_file" ] && [ -f "$size_file" ] && [ -r "$size_file" ] &&
	   IFS=' ' read -r rows cols rest <"$size_file" && [ -z "$rest" ]; then
		case $rows:$cols in
			*[!0-9:]*|:*|*:|*:*:*) ;;
			*)
				if [ "$rows" -gt 0 ] && [ "$rows" -le 4096 ] &&
				   [ "$cols" -gt 0 ] && [ "$cols" -le 4096 ] &&
				   [ "$rows:$cols" != "$last" ] &&
				   stty rows "$rows" cols "$cols" <&3; then
					last=$rows:$cols
					fast=8
				fi
				;;
		esac
	fi
	if [ "$fast" -gt 0 ]; then
		fast=$((fast - 1))
		sleep 0.25
	else
		sleep 1
	fi
done
