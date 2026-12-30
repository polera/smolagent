#!/bin/sh

case ${SMOLAGENT_SIZE_FILE:-} in
	*/*) exit 0 ;;
	.smolagent-size.?*) ;;
	*) exit 0 ;;
esac

size_file=/mnt/$SMOLAGENT_SIZE_FILE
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
