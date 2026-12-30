#!/bin/sh

case ${SMOLAGENT_SIZE_FILE:-} in
	.smolagent-size.*) ;;
	*) exit 0 ;;
esac
case $SMOLAGENT_SIZE_FILE in
	*/*) exit 0 ;;
esac

size_file=/mnt/$SMOLAGENT_SIZE_FILE
last=
while :; do
	if IFS=' ' read -r rows cols rest <"$size_file" && [ -z "$rest" ]; then
		case $rows:$cols in
			*[!0-9:]*|:*|*:|*:*:*) ;;
			*)
				if [ "$rows" -gt 0 ] && [ "$rows" -le 4096 ] &&
				   [ "$cols" -gt 0 ] && [ "$cols" -le 4096 ] &&
				   [ "$rows:$cols" != "$last" ] &&
				   stty rows "$rows" cols "$cols" <&3; then
					last=$rows:$cols
				fi
				;;
		esac
	fi
	sleep 0.25
done
