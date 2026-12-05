#!/usr/bin/env bash
# boots a throwaway debian 13 arm64 vm with nested kvm under vfkit, for the
# venus spike. state lives in ~/.fuse/venus-spike, separate from fuse local.
# usage: spike-host.sh up | ssh [cmd...] | down
set -euo pipefail
DIR="$HOME/.fuse/venus-spike"
MAC="52:54:00:f5:5e:42"
IMG="https://cloud.debian.org/images/cloud/trixie/latest/debian-13-genericcloud-arm64.tar.xz"
KEY="$DIR/id_ed25519"

lease_ip() {
  # debian leases with a dhcp duid, not the mac, so match the hostname.
  # leases are newest first; take the first match.
  awk '/name=/{n=substr($0,index($0,"=")+1)} /ip_address=/{if (n=="venus-spike") {print substr($0,index($0,"=")+1); exit}}' /var/db/dhcpd_leases
}

case "${1:-}" in
up)
  mkdir -p "$DIR"
  [ -f "$KEY" ] || ssh-keygen -q -t ed25519 -N '' -f "$KEY"
  if [ ! -f "$DIR/disk.raw" ]; then
    curl -fsSL --retry 3 -o "$DIR/img.tar.xz" "$IMG"
    mkdir -p "$DIR/unpack" && tar -xf "$DIR/img.tar.xz" -C "$DIR/unpack"
    mv "$DIR"/unpack/*.raw "$DIR/disk.raw" && rm -rf "$DIR/unpack" "$DIR/img.tar.xz"
    truncate -s 40G "$DIR/disk.raw"
  fi
  cat > "$DIR/user-data" <<UD
#cloud-config
hostname: venus-spike
users:
  - name: spike
    sudo: ALL=(ALL) NOPASSWD:ALL
    shell: /bin/bash
    ssh_authorized_keys:
      - $(cat "$KEY.pub")
UD
  printf 'instance-id: venus-spike\nlocal-hostname: venus-spike\n' > "$DIR/meta-data"
  if [ -f "$DIR/vfkit.pid" ] && kill -0 "$(cat "$DIR/vfkit.pid")" 2>/dev/null; then echo "already running"; else
    nohup vfkit --cpus 8 --memory 16384 \
      --bootloader "efi,variable-store=$DIR/efistore.nvram,create" \
      --device "virtio-blk,path=$DIR/disk.raw" \
      --cloud-init "$DIR/user-data,$DIR/meta-data" \
      --device "virtio-net,nat,mac=$MAC" \
      --device "virtio-serial,logFilePath=$DIR/console.log" \
      --device virtio-rng --nested >"$DIR/vfkit.log" 2>&1 &
    echo $! > "$DIR/vfkit.pid"; disown
  fi
  for _ in $(seq 1 90); do
    ip=$(lease_ip || true)
    if [ -n "$ip" ] && ssh -q -i "$KEY" -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -o ConnectTimeout=3 "spike@$ip" true 2>/dev/null; then
      echo "$ip" > "$DIR/ip"; echo "up at $ip"; exit 0
    fi
    sleep 2
  done
  echo "timed out waiting for ssh"; exit 1 ;;
ssh)
  shift; exec ssh -q -i "$KEY" -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null "spike@$(cat "$DIR/ip")" "$@" ;;
down)
  [ -f "$DIR/vfkit.pid" ] && kill "$(cat "$DIR/vfkit.pid")" 2>/dev/null || true; rm -f "$DIR/vfkit.pid" ;;
*) echo "usage: $0 up|ssh|down"; exit 2 ;;
esac
