#!/bin/bash
# restore-units.sh — idempotent restore of the 5 Musehood Go systemd units.
# /etc/systemd/system does NOT survive VM replacement; /home/hatch does.
# Safe to run anytime: units already present+active are left alone.
# Does NOT touch the old 9Router/Hermes/bridge stack.
set -u

declare -A SRC=(
  [musehood-go.service]=/home/hatch/workspace/musehood-go/musehood-go.service
  [lhr-tunnel.service]=/home/hatch/workspace/musehood-go/lhr-tunnel.service
  [tunnlgg-tunnel.service]=/home/hatch/workspace/musehood-go/tunnlgg-tunnel.service
  [agentrouter-proxy.service]=/home/hatch/workspace/agentrouter-proxy/agentrouter-proxy.service
  [commandcode-proxy.service]=/home/hatch/workspace/commandcode-proxy/commandcode-proxy.service
  [free-pi-proxy.service]=/home/hatch/workspace/free-pi-proxy/free-pi-proxy.service
)

changed=0
for unit in "${!SRC[@]}"; do
  if [ ! -f "/etc/systemd/system/$unit" ]; then
    cp "${SRC[$unit]}" "/etc/systemd/system/$unit"
    echo "copied $unit"
    changed=1
  fi
done
[ "$changed" = 1 ] && systemctl daemon-reload

for unit in "${!SRC[@]}"; do
  svc="${unit%.service}"
  if ! systemctl is-active --quiet "$svc"; then
    systemctl enable "$svc" >/dev/null 2>&1 || true
    systemctl start "$svc"
    echo "started $svc"
  else
    echo "ok $svc (already active)"
  fi
done
