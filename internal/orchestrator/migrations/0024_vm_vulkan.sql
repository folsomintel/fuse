-- Vulkan: whether a vm's guest has a vulkan device (venus over virtio-gpu
-- with no gpus, the nvidia driver on passed-through gpus). It is fixed when
-- the vm boots and read again on fork and migrate, so it is persisted like
-- the gpu fields.
--
-- Default false is the pre-vulkan behaviour for every existing row.
ALTER TABLE orchestrator_vms
    ADD COLUMN IF NOT EXISTS vulkan BOOLEAN NOT NULL DEFAULT FALSE;
