#!/usr/bin/env bash
# Runs before tekstobot starts: the local Whisper is only needed by the local backend.
# TRANSCRIBER_BACKEND comes from the EnvironmentFile in tekstobot.service.
set -euo pipefail

backend="${TRANSCRIBER_BACKEND:-local}"
if [[ "${backend,,}" == "cloudflare" ]]; then
	systemctl stop whisper.service 2>/dev/null || true
else
	# --no-block: the first image pull is slow, and the bot health-checks the servers anyway.
	systemctl start --no-block whisper.service
fi
