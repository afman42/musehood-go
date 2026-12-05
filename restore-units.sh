#!/bin/bash
# restore-units.sh — idempotent restore of the 6 Musehood Go systemd units.
# /etc/systemd/system does NOT survive VM replacement; /home/hatch does.
# Safe to run anytime: units already present+active are left alone.
# Does NOT touch the old 9Router/Hermes/bridge stack.
set -u

declare -A SRC=(
  [musehood-go.service]=/home/hatch/workspace/musehood-go/musehood-go.service
  [lhr-tunnel.service]=/home/hatch/workspace/musehood-go/lhr-tunnel.service
  [tunnlgg-tunnel.service]=/home/hatch/workspace/musehood-go/tunnlgg-tunnel.service
  [agentrouter-proxy.service]=/home/hatch/workspace/agentrouter-proxy/agentrouter-proxy.service
  [free-pi-proxy.service]=/home/hatch/workspace/free-pi-proxy/free-pi-proxy.service
  [freepi-proxy.service]=/home/hatch/workspace/freepi-proxy/freepi-proxy.service
)

changed=0
failed=0
for unit in "${!SRC[@]}"; do
  if [ ! -f "/etc/systemd/system/$unit" ]; then
    if [ ! -f "${SRC[$unit]}" ]; then
      echo "MISSING SOURCE ${SRC[$unit]} (unit $unit)" >&2
      failed=1
      continue
    fi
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
    if systemctl start "$svc"; then
      echo "started $svc"
    else
      echo "FAILED to start $svc" >&2
      failed=1
    fi
  else
    echo "ok $svc (already active)"
  fi
done
exit "$failed"
