#!/usr/bin/env bash
# end-to-end test for venus vulkan environments against a real orchestrator
# and a qemu host that reports venus (see benchmark/vulkan-venus/SPIKE.md for
# the host packages: virgl-server, a render node, mesa-vulkan-drivers).
#
#   FUSE_URL=http://<orchestrator>:8080 FUSE_TOKEN=<master token> \
#     FUSE_BIN=/tmp/fuse-main ./test/e2e/vulkan-venus.sh
#
# the cli must already be connected to the same orchestrator, as for run.sh.
# set VULKAN_GPU=1 to also run the passthrough case (needs a gpu qemu host).
set -uo pipefail

FUSE="${FUSE_BIN:-fuse}"
URL="${FUSE_URL:-}"
TOKEN="${FUSE_TOKEN:-}"
PREFIX="${E2E_PREFIX:-e2e}"
WORK="$(mktemp -d)"

PASS=0; FAIL=0
ok()    { printf '  \033[32mok\033[0m   %s\n' "$1"; PASS=$((PASS + 1)); }
bad()   { printf '  \033[31mFAIL\033[0m %s\n' "$1"; FAIL=$((FAIL + 1)); }
note()  { printf '       %s\n' "$1"; }
head_() { printf '\n\033[1m== %s\033[0m\n' "$1"; }

if [ -z "$URL" ] || [ -z "$TOKEN" ]; then
  echo "FUSE_URL and FUSE_TOKEN (the master token) must both be set" >&2
  exit 2
fi

ENVS=()
cleanup() {
  for id in ${ENVS[@]+"${ENVS[@]}"}; do
    "$FUSE" environment destroy "$id" --yes >/dev/null 2>&1 && note "destroyed $id"
  done
  rm -rf "$WORK"
}
trap cleanup EXIT INT TERM

# call <method> <path> [json-body] - prints the body, then the http status on
# the last line.
call() {
  local args=(-sS -X "$1" "$URL$2" -H "Authorization: Bearer $TOKEN" -w '\n%{http_code}')
  [ -n "${3:-}" ] && args+=(-H "Content-Type: application/json" -d "$3")
  curl "${args[@]}"
}

# create <name> <spec-json> - creates an env, prints its id, or nothing.
create() {
  local out
  out=$(call POST /v1/environments "{\"task_id\":\"$PREFIX-$1-$$\",\"spec\":$2}")
  if [ "$(printf '%s\n' "$out" | tail -n 1)" != "201" ] && [ "$(printf '%s\n' "$out" | tail -n 1)" != "200" ]; then
    note "$(printf '%s\n' "$out" | sed '$d')"
    return
  fi
  printf '%s\n' "$out" | sed '$d' | jq -r .id
}

head_ "rejects"
code=$(call POST /v1/environments '{"task_id":"'"$PREFIX"'-mig","spec":{"vulkan":true,"gpus":1,"gpu_kind":"a100","gpu_profile":"1g.10gb"}}' | tail -n 1)
[ "$code" = "400" ] && ok "vulkan with gpu_profile is 400" || bad "vulkan with gpu_profile is 400 (got $code)"

head_ "venus"
id=$(create venus '{"cpus":2,"ram_mb":2048,"storage_gb":10,"vulkan":true}')
if [ -z "$id" ]; then
  bad "venus environment created"
else
  ENVS+=("$id"); ok "venus environment created ($id)"
  got=$(call GET "/v1/environments/$id" | sed '$d' | jq -r .spec.vulkan)
  [ "$got" = "true" ] && ok "spec.vulkan echoed" || bad "spec.vulkan echoed (got $got)"
  "$FUSE" environment exec "$id" -- vulkaninfo --summary >"$WORK/vi.out" 2>&1
  grep -q "Venus" "$WORK/vi.out" && ok "guest sees a venus device" || { bad "guest sees a venus device"; note "$(tail -5 "$WORK/vi.out")"; }
  "$FUSE" environment exec "$id" --shell \
    'command -v vkmark >/dev/null || sudo apt-get install -y -qq vkmark >/dev/null; vkmark --winsys headless -b cube:duration=5' \
    >"$WORK/vk.out" 2>&1
  grep -q "vkmark Score" "$WORK/vk.out" && ok "vkmark renders through venus ($(grep 'vkmark Score' "$WORK/vk.out"))" \
    || { bad "vkmark renders through venus"; note "$(tail -5 "$WORK/vk.out")"; }
fi

if [ "${VULKAN_GPU:-0}" = "1" ]; then
  head_ "passthrough"
  id=$(create gpu '{"cpus":4,"ram_mb":8192,"storage_gb":20,"gpus":1,"vulkan":true}')
  if [ -z "$id" ]; then
    bad "passthrough vulkan environment created"
  else
    ENVS+=("$id"); ok "passthrough vulkan environment created ($id)"
    "$FUSE" environment exec "$id" -- vulkaninfo --summary >"$WORK/gpu.out" 2>&1
    grep -qi "nvidia" "$WORK/gpu.out" && ok "guest sees the nvidia vulkan device" || { bad "guest sees the nvidia vulkan device"; note "$(tail -5 "$WORK/gpu.out")"; }
  fi
fi

head_ "result"
echo "  $PASS passed, $FAIL failed"
[ "$FAIL" -eq 0 ]
