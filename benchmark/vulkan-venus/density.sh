# usage: density.sh <hostmem> <count>
HM=$1; N=$2
sudo pkill -x qemu-system-aar; /bin/sleep 3; sudo rm -f /tmp/qemu*.log /tmp/qemu*.err
t0=$(date +%s)
for i in $(seq 0 $((N-1))); do bash ~/g/boot.sh egl-headless $HM $i >/dev/null; done
for i in $(seq 0 $((N-1))); do
  G="ssh -q -i ~/g/k -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -o ConnectTimeout=3 -p $((2222+i)) g@127.0.0.1"
  for t in $(seq 1 100); do $G true 2>/dev/null && break; /bin/sleep 3; done
done
echo "hostmem=$HM vms=$N all_ssh_up_after=$(( $(date +%s) - t0 ))s"
# first boot of a fresh overlay runs cloud-init; install vkmark where missing
for i in $(seq 0 $((N-1))); do
  G="ssh -q -i ~/g/k -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -p $((2222+i)) g@127.0.0.1"
  $G "command -v vkmark >/dev/null || (sudo DEBIAN_FRONTEND=noninteractive apt-get update -qq && sudo DEBIAN_FRONTEND=noninteractive apt-get install -y -qq mesa-vulkan-drivers vulkan-tools vkmark) >/dev/null 2>&1" &
done; wait
for i in $(seq 0 $((N-1))); do
  G="ssh -q -i ~/g/k -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -p $((2222+i)) g@127.0.0.1"
  ($G "sudo env VK_ICD_FILENAMES=/usr/share/vulkan/icd.d/virtio_icd.json timeout 120 vkmark --winsys headless -b cube:duration=10 -b texture:duration=10 2>&1 | grep -E 'Score|rror|FAIL'" | sed "s/^/vm$i /") &
done
/bin/sleep 8
free -m | sed -n 2p | awk '{print "host used_mb=" $3 " avail_mb=" $7}'
for p in $(pgrep -x qemu-system-aar); do sudo awk -v p=$p '/^Pss:/{s+=$2} END{printf "qemu %s pss_mb=%d\n", p, s/1024}' /proc/$p/smaps; done
wait
