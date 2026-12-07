#!/bin/bash
# restore-units.sh — idempotent restore of the 6 Musehood Go systemd units.
# /etc/systemd/system does NOT survive VM replacement; /home/hatch does.
# Safe to run anytime: units already present+active are left alone.
# Does NOT touch the old 9Router/Hermes/bridge stack.
set -u

# Versi binary produksi yang diharapkan di /healthz. Alarm bila
# healthz menjawab versi lain (mis. "dev" dari build dev yang
# tertukar dengan binary produksi).
EXPECTED_VERSION="v1.12.23"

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

# Periksa /healthz musehood-go: status ok dan versi sama dengan yang
# diharapkan. Diam bila sehat; alarm (stderr + exit bukan 0) bila
# healthz tidak menjawab atau versinya beda.
if systemctl is-active --quiet musehood-go; then
  healthz="$(curl -s --noproxy '*' --max-time 5 http://127.0.0.1:3001/healthz 2>/dev/null || true)"
  version="$(printf '%s' "$healthz" | grep -o '"version":"[^"]*"' | head -1 | cut -d'"' -f4)"
  if [ -z "$version" ]; then
    echo "ALARM healthz musehood-go tidak menjawab: $healthz" >&2
    failed=1
  elif [ "$version" != "$EXPECTED_VERSION" ]; then
    echo "ALARM healthz musehood-go versi $version, diharapkan $EXPECTED_VERSION" >&2
    failed=1
  fi
fi
exit "$failed"
