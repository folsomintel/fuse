# usage: boot.sh <display> <hostmem> <idx>
cd ~/g; D=$1; HM=$2; I=${3:-0}
[ -f g$I.qcow2 ] || qemu-img create -q -f qcow2 -F qcow2 -b guest.qcow2 g$I.qcow2
[ -f v$I.fd ] || cp vars.fd v$I.fd
sudo env VKR_DEBUG=${VKR_DEBUG:-} qemu-system-aarch64 -M virt -accel kvm -cpu host -smp 2 \
  -object memory-backend-memfd,id=mem,size=2G,share=on -machine memory-backend=mem -m 2G \
  -drive if=pflash,format=raw,readonly=on,file=/usr/share/AAVMF/AAVMF_CODE.fd \
  -drive if=pflash,format=raw,file=v$I.fd \
  -drive file=g$I.qcow2,if=virtio -drive file=seed.iso,if=virtio,format=raw \
  -netdev user,id=n0,hostfwd=tcp::$((2222+I))-:22 -device virtio-net-pci,netdev=n0 \
  -device virtio-gpu-gl-pci,hostmem=$HM,blob=true,venus=true \
  -display $D -serial file:/tmp/serial$I.log -daemonize -pidfile /tmp/q$I.pid -D /tmp/qemu$I.log -d guest_errors,unimp 2>/tmp/qemu$I.err
echo rc=$?
