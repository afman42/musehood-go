#!/bin/bash
# Helper SSH ke VPS (via proxy egress VM). Pemakaian: vps-ssh.sh '<perintah remote>'
exec ssh -i /home/hatch/.ssh/id_ed25519 -o IdentitiesOnly=yes \
  -o ProxyCommand="python3 /home/hatch/workspace/goals/stack-9router-hermes-bridge-muse/hidden_files/ssh-proxy.py %h %p" \
  -o ConnectTimeout=30 -o BatchMode=yes -p 24700 root@169.58.223.6 "$@"
