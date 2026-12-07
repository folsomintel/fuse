# venus spike (phase 1)

result: venus works on a host with no gpu, using only debian 13 packages. a guest
gets a `Virtio-GPU Venus (llvmpipe)` vulkan 1.3 device and renders headless
workloads through it. three things the design doc missed: a render-node device on
the host, the separate `virgl-server` package, and venus work escaping the vm's
cpu limit.

## setup

- spike host: debian 13 arm64 vm under vfkit with nested kvm on an apple m5 pro
  (8 vcpu, 16 GiB). no gpu. booted by `spike-host.sh up`.
- guests: debian 13 generic arm64 qcow2 overlays, 2 vcpu, 2 GiB, booted by
  `boot.sh <display> <hostmem> <idx>` (copied in this dir from the spike runs).
- arm64 only. the production qemu-agent is x86_64; every package below exists
  under the same names on x86_64 trixie, but nothing here ran on x86.

## 1. version pins: distro packages are enough

| component                                       | debian 13 version                                                                  | needed for                                                       |
| ----------------------------------------------- | ---------------------------------------------------------------------------------- | ---------------------------------------------------------------- |
| qemu-system-arm / qemu-system-x86               | 1:10.0.13+ds-0+deb13u1                                                             | `virtio-gpu-gl-pci` with `venus`, `blob`, `hostmem`              |
| qemu-system-modules-opengl                      | same                                                                               | the gl display backend module                                    |
| libvirglrenderer1                               | 1.1.0-2 (built `-Dvenus=true -Drender-server=true -Drender-server-worker=process`) | host venus renderer                                              |
| virgl-server                                    | 1.1.0-2                                                                            | ships `/usr/libexec/virgl_render_server`; without it venus fails |
| libegl1, libegl-mesa0, libgbm1, libgl1-mesa-dri | mesa 25.0.7                                                                        | egl on the render node                                           |
| mesa-vulkan-drivers                             | 25.0.7-2+deb13u1                                                                   | host lavapipe; guest venus icd (`virtio_icd.json`)               |
| linux-image-arm64 (host)                        | 6.12.118                                                                           | ships `vgem`; the `-cloud` kernel does not                       |
| guest kernel                                    | debian generic 6.12.118                                                            | `virtio_gpu` driver, udmabuf=y                                   |

recommendation: distro packages, no pinned builds. evidence: every flag and
symbol needed is present in the shipped binaries (`-device virtio-gpu-gl-pci,help`
lists `venus`, `blob`, `hostmem`; the library carries `VK_MESA_venus_protocol`).

failure seen before `virgl-server` was installed: guest `vkCreateInstance` ->
`VK_ERROR_OUT_OF_HOST_MEMORY` ("failed to allocate/map ring shmem"); qemu log
`virgl blob create error: Invalid argument`. silent unless qemu runs with `-D`.

## 2. display backend: egl-headless, and the host needs a render node

- `-display none` is refused: "The display backend does not have OpenGL support
  enabled".
- `-display egl-headless` needs a drm render node: "egl: no drm render node
  available" on a gpu-less host.
- on a gpu-less host, `modprobe vgem` creates `/dev/dri/renderD128`, and
  egl-headless then starts. the cloud kernel has no vgem module.

recommendation: `-display egl-headless`; on hosts with no gpu, the install script
loads `vgem` (persisted in `/etc/modules-load.d`) and requires the generic kernel.
the capacity probe reports `venus: false` when no render node exists.

## 3. memfd backing

used for every run (`-object memory-backend-memfd,share=on` +
`-machine memory-backend=`). not yet tested without it. idle 2 GiB guest after
boot: qemu pss 811-887 MiB, render server rss 58 MiB.

## 4. hostmem window

| hostmem | vkmark (cube + texture)      | failures |
| ------- | ---------------------------- | -------- |
| 256M    | 1093                         | none     |
| 1G      | 893 (cube + phong + texture) | none     |

recommendation: 256M default. vkmark-class workloads fit; raise only on evidence
from a heavier workload.

## 5. guest kernel

debian's generic arm64 kernel needs nothing extra: `virtio_gpu` initialises with
`+virgl +resource_blob +host_visible +context_init` and capset 4 (venus). not
yet proven by removal.

## 6. isolation

| event                              | guest app                            | guest os      | qemu          | other vms      | recovers                                                                                               |
| ---------------------------------- | ------------------------------------ | ------------- | ------------- | -------------- | ------------------------------------------------------------------------------------------------------ |
| `kill -9` render server mid-render | aborts ("expired ring alive status") | keeps running | keeps running | not tested yet | no: every later `vkCreateInstance` fails until the vm restarts; the dead server stays a zombie of qemu |

recommendation: qemu-agent health check runs a vulkan probe (or watches the
render-server child of each qemu) and marks the vm `vulkan: degraded` or restarts
it. this is new work, not in the design doc.

## 7. density

pending (4 vms, 1G hostmem each).

## 8. coverage

- guest venus device: `Virtio-GPU Venus (llvmpipe (LLVM 19.1.7, 128 bits))`,
  driver `venus`, api 1.3.269, conformance 1.3.0.0. host lavapipe reports 1.4.305,
  so venus caps the guest at vulkan 1.3.
- deqp-vk: not packaged in debian; not run. needs a build of vk-gl-cts.
- `vulkaninfo --json` extension diff host vs guest: not run yet.

## 9. workloads

| workload                          | through venus                            | guest lavapipe (2 vcpu) |
| --------------------------------- | ---------------------------------------- | ----------------------- |
| vkmark headless cube              | 1389 fps                                 | 1209 fps                |
| vkmark phong shading              | 521 fps                                  | 303 fps                 |
| vkmark texture                    | 771 fps                                  | 382 fps                 |
| vkmark score                      | 893                                      | 631                     |
| vkcube                            | no headless wsi in debian's vkcube (`xcb | xlib                    | wayland | display` only) |     |
| headless chrome, llama.cpp vulkan | not run yet                              |                         |

finding: venus beats in-guest lavapipe because rendering runs on host threads
(qemu at 120% cpu during vkmark on a 2 vcpu guest). venus work is not bounded by
the vm's vcpus. the render server and its workers need their own cgroup cpu
limit, or a venus vm can take host cpu beyond what it was scheduled for.

## upstream issues

not checked yet.

## for andrew (product choices, not settled by experiment)

- field shape: `vulkan: bool` vs `gpu_backend: venus`
- headless only vs qemu desktop in this pr. note: vkcube has no headless mode, so
  "accelerated apps" with a window needs a display anyway
- venus image opt-in vs default qemu base image
- per-host venus vm limit, and whether venus cpu is billed/limited separately
- passthrough vulkan in this pr or later
- whether gpu-less (lavapipe) venus hosts are a product tier or only a test rig
