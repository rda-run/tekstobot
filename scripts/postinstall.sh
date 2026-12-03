#!/bin/bash

QUADLET_DIR="/etc/containers/systemd"
TEMPLATE_DIR="/usr/share/tekstobot/deploy"

if [ -x /usr/bin/nvidia-ctk ] || [ -f /usr/lib64/libcuda.so ]; then
    WHISPER="gpu"
else
    WHISPER="cpu"
fi
echo "Configuring Whisper for $WHISPER..."
install -D -m 644 "$TEMPLATE_DIR/whisper-$WHISPER.container" "$QUADLET_DIR/whisper.container"

mkdir -p /var/lib/tekstobot/whisper/cache
# Versões antigas guardavam áudios de usuários aqui: só root (serviço e container) precisa entrar.
chmod 750 /var/lib/tekstobot

systemctl daemon-reload

echo "Note: You must edit /etc/tekstobot.env to configure your database before starting."
