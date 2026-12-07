-- venus per host: the qemu agent reports it can run venus vulkan guests
-- (virtio-gpu-gl with venus, virgl_render_server installed, a drm render
-- node). probed at registration, never declared. false is a firecracker
-- host, a qemu host without the packages, or a row from before this column.
ALTER TABLE orchestrator_hosts
    ADD COLUMN IF NOT EXISTS venus BOOLEAN NOT NULL DEFAULT FALSE;
