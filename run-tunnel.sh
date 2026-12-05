#!/bin/bash
# tunnl.gg tunnel for Musehood Go (port 3001). Restarts ssh on drop.
set -a; source /home/hatch/muse-secrets/proxy.env; set +a
export NO_PROXY=localhost,127.0.0.1 no_proxy=localhost,127.0.0.1
while true; do
  # -t (not -N): tunnl.gg's server drops bare -N forwards immediately
  # ("Broken pipe" right after the forward succeeds); a TTY session stays
  # up and forwards traffic. stdin is /dev/null under systemd; -t forces
  # the pty anyway.
  /usr/bin/ssh -t -o ServerAliveInterval=15 -o ServerAliveCountMax=3 \
    -o StrictHostKeyChecking=yes -o UserKnownHostsFile=/home/hatch/.ssh/known_hosts_tunnl \
    -o ProxyCommand="/home/hatch/workspace/goals/stack-9router-hermes-bridge-muse/hidden_files/ssh-proxy.py %h %p" \
    -i /home/hatch/.ssh/id_ed25519 -R 80:localhost:3001 stable@proxy.tunnl.gg < /dev/null
  echo "$(date -u +%FT%TZ) tunnel ssh exited code $? — restarting in 5s" >> /home/hatch/workspace/musehood-go/tunnel.log
  sleep 5
done
