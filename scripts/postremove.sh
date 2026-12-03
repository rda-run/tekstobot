#!/bin/bash

# $1 == 0: uninstall; $1 >= 1: upgrade
if [ "$1" = "0" ]; then
    rm -f /etc/containers/systemd/whisper.container
    systemctl daemon-reload
fi
