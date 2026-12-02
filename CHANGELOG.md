# Changelog

## [2.0.0](https://github.com/folsomintel/fuse/compare/v1.5.0...v2.0.0) (2026-12-02)


### ⚠ BREAKING CHANGES

* **cli:** the cli only discovers fuse.yaml and fuse.yml. rename an existing Fusefile (mv Fusefile fuse.yaml) or pass it with -f.
* **cli:** rename the fusefile to fuse.yaml and drop discovery of the old names

### Features

* add --egress-allow on create and fuse environment egress allow ([ed2685f](https://github.com/folsomintel/fuse/commit/ed2685f1181c3bd2973905a76cb741745648e41d))
* add a replaceable direct egress allowlist to fc-agent ([8202557](https://github.com/folsomintel/fuse/commit/8202557503a358e4da671bc89f0a412ac4cb4a16))
* add egress allow to all four sdks with a set egress allow call ([7f1ca34](https://github.com/folsomintel/fuse/commit/7f1ca349a663d811d5f2dd7f9f7dccb2804eeb02))
* add egress.allow on create and a put route that replaces it while the environment runs ([daa1783](https://github.com/folsomintel/fuse/commit/daa178303d9a774e21a6bb1f88cc469c04428ed4))
* add egress.allow to the fusefile and validate it like the server ([87f32bc](https://github.com/folsomintel/fuse/commit/87f32bc187dfd44a58f755fcf1791f3697edb71c))
* add the direct egress allowlist to qemu-agent ([4dd5688](https://github.com/folsomintel/fuse/commit/4dd568802beceb3cda4cfa4bab2d1845563193ae))
* **cli:** rename the fusefile to fuse.yaml and drop discovery of the old names ([4d442ea](https://github.com/folsomintel/fuse/commit/4d442ea5f3121f030c8d8e6090a5cac391174068))
* egress allowlist in the cli, fusefile and all four sdks ([3c892db](https://github.com/folsomintel/fuse/commit/3c892dbb633b5cd52067aafea33278a8303f4511))
* normalize and validate the direct egress allowlist in the egress spec ([57bce25](https://github.com/folsomintel/fuse/commit/57bce25b595ed6a6ea6cbcfd8301378db24c9c17))
* replace a running vm's egress allowlist and persist it on the vm spec ([f34379a](https://github.com/folsomintel/fuse/commit/f34379a7ebdcaef49f902bcfc134d2a01d2613ef))
* send the egress allowlist to host agents and add a set egress allow client ([00fbe01](https://github.com/folsomintel/fuse/commit/00fbe01d82a2a53fefd547c6750809ee70ec17df))


### Bug Fixes

* **cli:** name an old-named fusefile in the not-found error and stop init scaffolding next to it ([c080423](https://github.com/folsomintel/fuse/commit/c08042390fd08fdb18f0fb2288f714072bb9ad3c))
* **cli:** name an old-named fusefile in the not-found error and stop init scaffolding next to it ([ef72f41](https://github.com/folsomintel/fuse/commit/ef72f41f01162282cd4859972241c709b862d75d))

## [1.5.0](https://github.com/folsomintel/fuse/compare/v1.4.0...v1.5.0) (2026-11-28)


### Features

* add an in-guest doctor self-check with fuse doctor and GET /v1/environments/{vmId}/doctor ([c5568f5](https://github.com/folsomintel/fuse/commit/c5568f5c9c23fdb7bee0b60075ff616479b27cb8))
* add fuse doctor, an in-guest self-check across fused, api, cli and all four sdks ([330ca1b](https://github.com/folsomintel/fuse/commit/330ca1bb0bdb7c22cfa4ae2f29acd8d79fdcd1d3))
* cover the rest of [#203](https://github.com/folsomintel/fuse/issues/203) in doctor: each display piece, machine-id, dbus, dns, egress, clock and a boot-time run ([2c2b845](https://github.com/folsomintel/fuse/commit/2c2b845506c53fb5b0a240de2ca80dce8ef05994))
* fence host-agent requests to the vm incarnation they were made for ([96b70ef](https://github.com/folsomintel/fuse/commit/96b70eff33fb4d4855bb4a30fdb8444065ffafe5))
* fence host-agent requests to the vm incarnation they were made for ([4e379e5](https://github.com/folsomintel/fuse/commit/4e379e50b5f4099e8f404d29a79565040d00cbf6))
* refresh host last_seen every reconcile cycle so it tracks agent liveness ([5298a2f](https://github.com/folsomintel/fuse/commit/5298a2fb5ea29c82e105e1ac011b53a7ce9a3958))
* refresh host last_seen every reconcile cycle so it tracks agent liveness ([562c0ad](https://github.com/folsomintel/fuse/commit/562c0ad06885dd43f2de246492229ff1c67bbed5))


### Bug Fixes

* answer a hung guest's doctor with 503 and keep the boot-time doctor off the network ([23c7504](https://github.com/folsomintel/fuse/commit/23c7504216fb0ad7e60598c46f4992b7a6e1204e))
* answer a stale-epoch host refusal with 409, keep epoch records 30 days from destroy, adopt pre-fencing vms ([f28cae3](https://github.com/folsomintel/fuse/commit/f28cae37a2892c30531da6a306c3d9e9fd054e2b))
* bound the doctor relay and stop it counting as idle activity ([ddd268e](https://github.com/folsomintel/fuse/commit/ddd268e3e1f307cb1dc4484f220c36049abcb522))
* fence the cleanup destroy of a vm a failed create, fork or migrate dropped to its epoch ([dfdf2e2](https://github.com/folsomintel/fuse/commit/dfdf2e21e11373892de373fc12925f2e2a9d23d2))
* ignore a list answer from a provider the host was re-registered away from ([0a6c01b](https://github.com/folsomintel/fuse/commit/0a6c01b8752c895f36a40a7de3b8a17ba18f3ca3))
* key the delete of an earlier incarnation apart so a retried boot keeps its create key ([a2b801b](https://github.com/folsomintel/fuse/commit/a2b801b051cb7c60daba557d606318ddcade0201))
* map a create lost to a later incarnation to 409 and document the epoch header ([b0a1ff3](https://github.com/folsomintel/fuse/commit/b0a1ff3a16221adbddf93bc8b8304b1065fc9528))
* refresh each host's last_seen as its list answers and bound the list at 30s ([e0ca3d6](https://github.com/folsomintel/fuse/commit/e0ca3d60a4559df7770940549851508346a9eda8))
* refuse a boot a later incarnation of its vm supersedes as a task conflict ([3c866a0](https://github.com/folsomintel/fuse/commit/3c866a0cb0cbbf7f2e4d61f9d333b97a8e6e5b01))

## [1.4.0](https://github.com/folsomintel/fuse/compare/v1.3.0...v1.4.0) (2026-11-23)


### Features

* add live postgres fork demo example ([ff7f333](https://github.com/folsomintel/fuse/commit/ff7f333e0236ec030f60c2631057e090f882a6e5))
* boot vms in parallel by reserving the slot under the create lock and waiting on the xtables lock ([e9e2ccd](https://github.com/folsomintel/fuse/commit/e9e2ccd7cef819ffc7552e6e587e5ffbaf088c15))
* boot vms in parallel on one host by reserving the slot under the create lock ([8c2da65](https://github.com/folsomintel/fuse/commit/8c2da6528c8faaddb94b7d8141c9b49cf10d0191))
* **fork:** live fork and count fan-out with a list response ([96a3f23](https://github.com/folsomintel/fuse/commit/96a3f23cc3043aebf761d8d45aec7b7ac183fa1d))
* **fork:** live fork and count fan-out with a list response ([77cd954](https://github.com/folsomintel/fuse/commit/77cd95415e442a5f7bf60f2660d17922533f63fd))
* **sdk:** fork returns every child and takes live and count in all four sdks and the cli ([35ce363](https://github.com/folsomintel/fuse/commit/35ce363968009899862f84bc1fa939b9d1a1219d))


### Bug Fixes

* boot main from a fusefile without image when using --from-build ([48376df](https://github.com/folsomintel/fuse/commit/48376dfb7af8df2fefc74ba19a5f9a172abb8540))
* delete each copy's lineage records before the fork seed ([8e08e5f](https://github.com/folsomintel/fuse/commit/8e08e5fa7d2b663c4234b1379a3c0a76a625e79e))
* delete only the seed this run's fork took, not other snapshots of main ([abaf59f](https://github.com/folsomintel/fuse/commit/abaf59f782213c2d92f34ca335bb728571d54d98))
* destroy main on every exit and fail the demo on a cold copy ([5b4f3a1](https://github.com/folsomintel/fuse/commit/5b4f3a1f2139c11a4a21dab6aa895debbfd01d9e))
* **fork:** keep a partly failed fan-out on its restate key so a retry replays its children ([d9bfd80](https://github.com/folsomintel/fuse/commit/d9bfd8025ffef530f507db7251110ec3ec52b3bb))
* keep a fan-out failure unsettled while any child is unsettled ([582d0e1](https://github.com/folsomintel/fuse/commit/582d0e1788c039151772a8f4f65bee191f129266))
* keep the fork comment stable so a reused idempotency key replays ([1ee323e](https://github.com/folsomintel/fuse/commit/1ee323eef8a851149d4d6c285113c266ff4ba558))
* kill a vm process whose pid was never saved when undoing an interrupted create ([cbfb888](https://github.com/folsomintel/fuse/commit/cbfb8880a69426096d875b10e7bf135d5cbe99af))
* refuse a fork onto its own source vm at once instead of after the create lock wait ([5454787](https://github.com/folsomintel/fuse/commit/5454787e48db797b2c67ce534360ef506b0941fc))
* serialize resumes of one snapshot on its shared drive path ([0fa35c2](https://github.com/folsomintel/fuse/commit/0fa35c2c954f40f0fbb3bbaddb83aa46bf4150dc))
* skip the fork capacity check when replaying an existing fan-out ([f55a515](https://github.com/folsomintel/fuse/commit/f55a515a62e0d90ec8ef4c82b9bf9a0d47656336))
* time copy readiness outside the --parallel limit on heavy work ([693fd5d](https://github.com/folsomintel/fuse/commit/693fd5db1f451466b1fe3b4cd47ca263723e9d0a))
* write the boot fusefile beside the original so relative sources resolve ([0235945](https://github.com/folsomintel/fuse/commit/023594501f6671c5c45f956dd64e2999b68660e6))

## [1.3.0](https://github.com/folsomintel/fuse/compare/v1.2.0...v1.3.0) (2026-11-20)


### Features

* add density, churn and fork fan-out benchmarks with a host sampler and leak audit ([5e05d6b](https://github.com/folsomintel/fuse/commit/5e05d6b154930edcdf5cd499d9c6d059bf2dfd0a))
* give each firecracker vm its own network namespace and lift the 249-vm cap ([b579715](https://github.com/folsomintel/fuse/commit/b579715d9a8394f1da91642a3d40f5c61326cafe))
* refuse forks and creates with no capacity, with retry-after and sdk retry across api and all four sdks ([9029a3f](https://github.com/folsomintel/fuse/commit/9029a3f66281f47ce043981727e482c188e8be0d))


### Bug Fixes

* carry retry_after on a failed operation so polled 503s wait as long ([acb5f74](https://github.com/folsomintel/fuse/commit/acb5f7415d40437fd3ac941076502575ebc1b258))
* keep a resumed guest's egress proxy url stable by dialing its gateway ([af30db3](https://github.com/folsomintel/fuse/commit/af30db3635cbde0960815eebab01b74895088bb5))
* keep fan-out's failure status through the cleanup trap ([3214cb8](https://github.com/folsomintel/fuse/commit/3214cb88b1f408a8ed2d2a36de4eccadc4eafbd4))
* re-check the live host when charging a fork's placement ([62279f2](https://github.com/folsomintel/fuse/commit/62279f214cb9c14a370c24cd318bd65ccd7d5a6f))
* refuse to format a bench disk with partitions unless BENCH_FORCE=1 ([61e7002](https://github.com/folsomintel/fuse/commit/61e70029ff3fb6d0d4819ef13379c5a5f9a2380c))
* report firecracker pss as unknown when no smaps_rollup is readable ([4c0bba4](https://github.com/folsomintel/fuse/commit/4c0bba4de8d0248eae2e34335649812d5607a7d8))
* track the sampler's own pid so bench_finish stops it ([5f928c9](https://github.com/folsomintel/fuse/commit/5f928c99a3483fecf2b024e76dac9fe660a9aac2))
* wait for in-flight creates before the ramp destroys its vms ([0dc9ae3](https://github.com/folsomintel/fuse/commit/0dc9ae344efe17860db62e9fc4cf501c4866d84c))

## [1.2.0](https://github.com/folsomintel/fuse/compare/v1.1.0...v1.2.0) (2026-11-20)


### Features

* charge a shared seed's memory image once per host plus private headroom per vm ([378997e](https://github.com/folsomintel/fuse/commit/378997e9fba1688df19791fad4857c0f40d67fb3))
* hardlink a seed's memory image into each vm resumed from it ([f52e780](https://github.com/folsomintel/fuse/commit/f52e780028a01871ebe6b97afc734cc0e1f196a5))
* share a live snapshot's memory image across the vms resumed from it ([d82779b](https://github.com/folsomintel/fuse/commit/d82779bbf592a434263c46e6514c8c31ff0827b3))


### Bug Fixes

* install docker in fc-deps so bootstrap works on a fresh host ([#433](https://github.com/folsomintel/fuse/issues/433)) ([dfa9b62](https://github.com/folsomintel/fuse/commit/dfa9b62a308c07c664d0558bee677525700f6458))
* relink a retried resume's mem and never inherit a source's shared seed binding ([1c2697a](https://github.com/folsomintel/fuse/commit/1c2697ab009267938826f60d9c81c03303e48d8f))
* signal fused's mainpid for token reloads and give fuse local the 6.1 kernel ([15c894a](https://github.com/folsomintel/fuse/commit/15c894aac79706c55e511627a345855fe032c9cd))
* signal fused's mainpid for token reloads and give fuse local the 6.1 kernel ([093775e](https://github.com/folsomintel/fuse/commit/093775ec0e539e1f4ed257f0d4886dd11ed67545))

## [1.1.0](https://github.com/folsomintel/fuse/compare/v1.0.0...v1.1.0) (2026-11-19)


### Features

* make vms resumed from one snapshot unique with the 6.1 guest kernel, clock_realtime and live token reload ([#428](https://github.com/folsomintel/fuse/issues/428)) ([74a1dc1](https://github.com/folsomintel/fuse/commit/74a1dc1fe475caf614cb03dee85c3c473388cebf))


### Bug Fixes

* give each image convert attempt its own watch, write its outcome event once and wait on the pinned host ([#430](https://github.com/folsomintel/fuse/issues/430)) ([006b108](https://github.com/folsomintel/fuse/commit/006b108ccd051d5ca1d2b7f0b273224efeac0254))
* run image convert as a keyed operation and let a failed keyed call run again ([#429](https://github.com/folsomintel/fuse/issues/429)) ([91f9326](https://github.com/folsomintel/fuse/commit/91f93265155a5fe4d7365de20b5377fc193ea361))

## [1.0.0](https://github.com/folsomintel/fuse/compare/v0.47.0...v1.0.0) (2026-11-19)


### ⚠ BREAKING CHANGES

* make restate required and remove the in-process op paths ([#409](https://github.com/folsomintel/fuse/issues/409))

### Features

* destroy reconcile orphans through Environment/{vm}.DestroyOrphan with the retry count in object state ([60a6712](https://github.com/folsomintel/fuse/commit/60a671292092ac12a13008cd20271513ba88b30c))
* make restate required and remove the in-process op paths ([#409](https://github.com/folsomintel/fuse/issues/409)) ([72eceb9](https://github.com/folsomintel/fuse/commit/72eceb9dcea6b7514c292c5888fd59896c8df95e))
* run host register, cordon, uncordon and remove through the Host/{host_id} restate object ([b1133c0](https://github.com/folsomintel/fuse/commit/b1133c0635e0921ad5393d2afb3c195772ddde5e))


### Bug Fixes

* address review findings in durable reconcile (lease leak, remove replay, host snapshot race, stop tracker, orphan dedupe, unclaim guard, drain ctx) ([22723dc](https://github.com/folsomintel/fuse/commit/22723dce8e9750af138c6961625b28d0babe1482))
* bound drain step writes, seal the host token explicitly before a durable register and pin the host sentinel statuses ([4869a22](https://github.com/folsomintel/fuse/commit/4869a22cb353818542aa841979d71c23ede47976))
* default cpus/ram_mb/storage_gb left at 0 before scheduling so a bare fusefile boots instead of reaching firecracker as 0 vcpus ([991cacf](https://github.com/folsomintel/fuse/commit/991cacfd6fd026002bb706e23116a86deb68bb96))
* drop a reaped vm's egress reservation before its id is free instead of releasing it in the background ([7ea1b39](https://github.com/folsomintel/fuse/commit/7ea1b39c71095d1ec9afc114a8bbf3aca7f0a8fc))
* keep a host's live allocations when it is registered again ([d06e214](https://github.com/folsomintel/fuse/commit/d06e2140aaf11d10ffb126f89a832ed30f5cbb40))
* mark a host whose vm list fails unreachable for the cycle instead of aborting reconcile ([e680f74](https://github.com/folsomintel/fuse/commit/e680f742842611a011222265e1b79b6adc43368a))
* persist the wireguard config fingerprint with the vm so the one-host-per-key reservation survives a restart ([353b9ef](https://github.com/folsomintel/fuse/commit/353b9efb2b4abae7675fa600ba7b5dd28dbab3ae))
* refresh the local appliance's stack files on every up and stage what oci image convert needs ([#413](https://github.com/folsomintel/fuse/issues/413)) ([26423fd](https://github.com/folsomintel/fuse/commit/26423fd49c511353ddbcd6ce3d420c403919d5da))
* restore egress leases only for live vms and take a resend as queued only right after an attempt ([a3865ca](https://github.com/folsomintel/fuse/commit/a3865cab9aecb2675b7fa0acba4d072a7fd168aa))
* stamp orphan attempts at their end, release egress on reap, write the expired vm row last and make bad host records terminal ([31e52ad](https://github.com/folsomintel/fuse/commit/31e52ad25766609fec642f9507730d4157064e4c))
* write durable expiry and drain steps before they return, serialize host record writes and have Stop wait for background work ([62db313](https://github.com/folsomintel/fuse/commit/62db313e6a2125f62007b6f5b73fe2140a24dacb))

## [0.47.0](https://github.com/folsomintel/fuse/compare/v0.46.0...v0.47.0) (2026-11-18)


### Features

* run oci image conversion as a durable restate op ([2238b38](https://github.com/folsomintel/fuse/commit/2238b381f27c4de5b43bdb563c90021f1d0bf3b1))


### Bug Fixes

* carry the image cache full error across restate and stop keyed calls retrying a 507 ([2f0f18b](https://github.com/folsomintel/fuse/commit/2f0f18bf52807e4c8896122ef968d64f4065f9bd))
* end an image watch as failed when its attempt was retried under it ([cd22947](https://github.com/folsomintel/fuse/commit/cd229475724adf226001084f59918a2a05784e85))
* fail the image convert done step when its outcome event does not land so restate retries it ([07690c7](https://github.com/folsomintel/fuse/commit/07690c723981e14220d42a51b81d0f07b902cfe0))
* forward the caller's idempotency key on image convert so a retry attaches to the first restate invocation, across all four sdks ([2a14303](https://github.com/folsomintel/fuse/commit/2a14303e907f08060517fe530584798d999c3aec))
* journal the image convert host choice as its own step so a replay keeps the host ([32903e8](https://github.com/folsomintel/fuse/commit/32903e84e7b73c8fa63d2f9fbded5831f10cdd4a))
* send the image watch unkeyed when the agent reports no attempt time ([dc6f93e](https://github.com/folsomintel/fuse/commit/dc6f93e35e37287bd6be736fcab2e4812cbcbcc3))

## [0.46.0](https://github.com/folsomintel/fuse/compare/v0.45.0...v0.46.0) (2026-11-18)


### Features

* bake debian, ubuntu and fedora base images from an oci ref ([#398](https://github.com/folsomintel/fuse/issues/398)) ([9ed72e2](https://github.com/folsomintel/fuse/commit/9ed72e28a911cddcb09fa003345717b2d8d78dfc))
* boot a user's oci image with from: in the fusefile ([#401](https://github.com/folsomintel/fuse/issues/401)) ([4daf265](https://github.com/folsomintel/fuse/commit/4daf265edaa98afdfbec8d4438c3a99a27b7ad6b))
* fork as a durable restate workflow with compensation ([#394](https://github.com/folsomintel/fuse/issues/394)) ([fdda62e](https://github.com/folsomintel/fuse/commit/fdda62edea1c6f4a0ad9731c25c00167f541dc9b))
* lru-evict converted oci images under a per-host size cap ([#402](https://github.com/folsomintel/fuse/issues/402)) ([5f8e538](https://github.com/folsomintel/fuse/commit/5f8e53804d392aef9270bf1c0174e4730df711e2))

## [0.45.0](https://github.com/folsomintel/fuse/compare/v0.44.0...v0.45.0) (2026-11-15)


### Features

* create as a durable restate workflow with compensation ([#386](https://github.com/folsomintel/fuse/issues/386)) ([9d4afbb](https://github.com/folsomintel/fuse/commit/9d4afbbb40988f4ae4a87d667c5417b34d7c6b66))
* drain, ttl and idle expiry on restate durable timers ([#385](https://github.com/folsomintel/fuse/issues/385)) ([4e0751d](https://github.com/folsomintel/fuse/commit/4e0751d0074c1e1e501145fa0e87b769ff4bdba7))
* live and delta migrate as a durable restate workflow ([#387](https://github.com/folsomintel/fuse/issues/387)) ([fe75f8b](https://github.com/folsomintel/fuse/commit/fe75f8b0fc3bbb750cbcfb93a8e9abd6472a101d))
* server-side fusefile build workflow across api, cli and all four sdks ([#388](https://github.com/folsomintel/fuse/issues/388)) ([97890a4](https://github.com/folsomintel/fuse/commit/97890a4ef47036592de2b15df6ad4651346138df))


### Bug Fixes

* resend an interrupted build submit, carry the outcome on the builder's last event and finish with the snapshot step's artifact ([#393](https://github.com/folsomintel/fuse/issues/393)) ([52be136](https://github.com/folsomintel/fuse/commit/52be136c2d3d5c1b1930c1eb040158ae87f7201c))
* stale environment create sweep on restate asks only about vms recovered provisioning, never a fork or migrate in flight ([#392](https://github.com/folsomintel/fuse/issues/392)) ([8798012](https://github.com/folsomintel/fuse/commit/8798012fb2e4c3807f4652faa911fdbbb4ac2302))

## [0.44.0](https://github.com/folsomintel/fuse/compare/v0.43.0...v0.44.0) (2026-11-15)


### Features

* go sdk idempotency keys and operations, fuse operation show and wait ([8bec344](https://github.com/folsomintel/fuse/commit/8bec34458048ce4fe2275def250a6f9ebfd56e5e))
* idempotency-key and /v1/operations on mutating routes, forwarded to restate ingress ([5fbb84e](https://github.com/folsomintel/fuse/commit/5fbb84e03d8efd842d92dd82cba82bfad314ce77))
* python sdk idempotency keys and operations ([ae823df](https://github.com/folsomintel/fuse/commit/ae823dfec615499144f1f8f72305cd323855abb6))
* rust sdk idempotency keys and operations ([f127b0a](https://github.com/folsomintel/fuse/commit/f127b0a9f5533a10a4eca8bfd5eb0148e196bf52))
* typescript sdk idempotency keys and operations ([30e0c95](https://github.com/folsomintel/fuse/commit/30e0c95427de92523b29b02b0a7a20360cc6c318))


### Bug Fixes

* answer 404 for operations past their retention ([77135fb](https://github.com/folsomintel/fuse/commit/77135fb035cfd25e6c48ae1c6adeae775cd9f506))
* bound the python and rust operation wait by its timeout ([70673f4](https://github.com/folsomintel/fuse/commit/70673f41ea82933c1c00702951ba3ff0e19f1976))
* drain running operations within the shutdown budget ([773522d](https://github.com/folsomintel/fuse/commit/773522d210e022ca19136525f09954b00d992476))
* keep unexpired operation keys instead of evicting them at the cap ([a880cb0](https://github.com/folsomintel/fuse/commit/a880cb066ef8b513a34e10ac2848e0505792f855))
* log operation panics with their stack ([5106e1c](https://github.com/folsomintel/fuse/commit/5106e1c1a2ddd31f4e2497734c15efb27939f4a6))
* refuse new operations once the registry is at its cap ([77f46e1](https://github.com/folsomintel/fuse/commit/77f46e17f1c5f727339c2bee844ae7cbfecacb96))

## [0.43.0](https://github.com/folsomintel/fuse/compare/v0.42.0...v0.43.0) (2026-11-15)


### Features

* deliver hitl webhooks as the restate Webhooks.Deliver service, retrying by delayed self-sends within a 24h window ([7b14335](https://github.com/folsomintel/fuse/commit/7b143359aa56f360618a8b9f74f81b9647552b90))
* hitl decision, decider and run latency metrics ([f1d55d3](https://github.com/folsomintel/fuse/commit/f1d55d3b337b45a2786357c2d13fa789376894ad))
* hitl webhook attempts, failures, backlog, last status and dead letter metrics by endpoint host ([17f7ee4](https://github.com/folsomintel/fuse/commit/17f7ee46f3cdedc5bddfb50f86da8984f2ccb9db))
* intervention object on restate runs approved hitl actions once and fires deadline timers ([de09521](https://github.com/folsomintel/fuse/commit/de0952160b74c259b2c1383d990c0d627a40cf09))
* meter host-to-host artifact copies by bytes, duration, hosts and failures ([5d54a4a](https://github.com/folsomintel/fuse/commit/5d54a4a6065ba799f0e588ff5435b24203f6452c))
* plan artifact moves as journal-safe jobs with retry-safe steps and a durable mover hook ([932ba41](https://github.com/folsomintel/fuse/commit/932ba416bc3135179a36919448b6470481caaca6))
* run approved hitl actions and deadlines as fleet steps restate can drive ([6e25cca](https://github.com/folsomintel/fuse/commit/6e25ccaf0b54b3c12420c2f1c41db26358e5bb84))
* run artifact moves and pull pins as restate Artifacts and ArtifactPin objects ([cae984a](https://github.com/folsomintel/fuse/commit/cae984a15ab511a1e6aa2f6355b9e1214ecc5eef))
* run snapshot, restore, the checkpoint chain and snapshot gc on the restate environment object ([fb2f217](https://github.com/folsomintel/fuse/commit/fb2f217460e48eb960a94c9634b0a4b04447355d))
* run token rotation as the restate Environment RotateToken handler ([94cf618](https://github.com/folsomintel/fuse/commit/94cf618a10da1e3fa2ab2ec5a5e65e6a5268a481))
* split hitl webhook delivery into journal-safe steps with the endpoint sealed, a durable hook and a dead letter ([8fbf8e2](https://github.com/folsomintel/fuse/commit/8fbf8e2331853727e72c2ee4628510812cb98327))
* split token rotation into journal-safe steps that carry only ciphertext, with a durable rotator hook and rotate_token op metric ([2a5b3ff](https://github.com/folsomintel/fuse/commit/2a5b3ff5b7bc8932454b4a498d5d8d556c3454bb))


### Bug Fixes

* keep partial copies and checkpoint files while a durable move may still be running ([472976c](https://github.com/folsomintel/fuse/commit/472976cd55d42a145898330c7c9b2192989a8435))
* make chain holds exclusive and owned, retry a dropped chain's cleanup, and re-check pins before snapshot gc deletes ([29db969](https://github.com/folsomintel/fuse/commit/29db96945be6f92ddb3c501b6a93e003d4da6dd7))
* publish the webhook backlog under its lock so a stale count never lands after a newer one ([f15de8c](https://github.com/folsomintel/fuse/commit/f15de8cee30ddd7041ed3e363ceb639b2f9357c9))
* refuse to pull a move source that snapshot gc is deleting ([dbfa130](https://github.com/folsomintel/fuse/commit/dbfa130c203eb0fcac07df72e9a7fe1d96f5f418))
* release a webhook send slot before the in-process fallback so its retries do not hold up other notifications ([042139d](https://github.com/folsomintel/fuse/commit/042139d46bf55c73eb97d04443d767f06a472aae))
* retry a rotation's persist without an attempt bound once the guest holds the new token ([4eeb996](https://github.com/folsomintel/fuse/commit/4eeb99655bcaf5163689948d031dd91e74a34c9c))
* settle exec retries past the agent key window, queue one run send per approval, time expiry at send and meter approved lifecycle ops ([4716e94](https://github.com/folsomintel/fuse/commit/4716e94ca4f86bd20504c008845e156229a7a099))
* tell a failed move from an abandoned wait and hold move pins until the move releases them ([f3e8fbd](https://github.com/folsomintel/fuse/commit/f3e8fbd09f1f638aec52cf7d404528aebca569cd))
* upload rotated credentials one at a time in path order so a retried step keys each file as before ([dc27792](https://github.com/folsomintel/fuse/commit/dc27792338558e2e6ce24661e7506fcd460f5380))
* wait on a durable token rotation without the ingress request timeout and keep server-side refusals unexported ([1196b8f](https://github.com/folsomintel/fuse/commit/1196b8f6aba0ecfbe8311d2a6cfe4d1c3024ea30))

## [0.42.0](https://github.com/folsomintel/fuse/compare/v0.41.0...v0.42.0) (2026-11-14)


### Features

* idempotency keys on host-agent mutations so durable steps can retry after a lost response ([#370](https://github.com/folsomintel/fuse/issues/370)) ([a36dd44](https://github.com/folsomintel/fuse/commit/a36dd448e644f756cde549fba21e169660d3394c))
* restate cloud mode with signed handler requests over the tunnel or a public url ([#369](https://github.com/folsomintel/fuse/issues/369)) ([08463b5](https://github.com/folsomintel/fuse/commit/08463b51e6d8df345800dd4bce26791c8288d1ca))
* run a pinned restate-server in docker from the orchestrator installer with drain-aware upgrades ([#366](https://github.com/folsomintel/fuse/issues/366)) ([6337862](https://github.com/folsomintel/fuse/commit/6337862785f5536652f7d9bae207f293ec81cc37))
* run destroy as a durable restate handler with retries, destroy_failed dead letters and reconcile re-sends ([363d24f](https://github.com/folsomintel/fuse/commit/363d24ff5638e28369120f8471ff3819cd3e3e5f))
* trace api requests through fleet ops, restate steps and host agents with request-id propagation ([#368](https://github.com/folsomintel/fuse/issues/368)) ([05186fb](https://github.com/folsomintel/fuse/commit/05186fba7d6e3b9c3be0cfac30a9f3dd7ebe22a1))
* wire restate sdk-go with a durable handler endpoint and a local restate-server ([#365](https://github.com/folsomintel/fuse/issues/365)) ([10e7cd4](https://github.com/folsomintel/fuse/commit/10e7cd4a0e9529340fe4760e72d8eab84c153faa))


### Bug Fixes

* fail the dead-letter step when the destroy dead letter cannot be written ([4f34392](https://github.com/folsomintel/fuse/commit/4f3439209c3f68497f9e7fd17322ad6a1ab0aec1))
* keep destroy lifecycle events when a begin or finish write is retried ([2cde236](https://github.com/folsomintel/fuse/commit/2cde2368bd2dd00b5b4f71110a9bc27ea739eaa1))
* revoke keys, grants and interventions of reaped destroy_failed vms ([7e1e175](https://github.com/folsomintel/fuse/commit/7e1e17546d58e85527f0ebe8548bdadbe43cf355))
* send durable destroys off the reconcile loop with bounded concurrency ([0bd99a6](https://github.com/folsomintel/fuse/commit/0bd99a6fe5e171b1941225b7ab8004902c9e8dd8))
* skip a create cleanup when a retried create has reused the vm id ([f275c43](https://github.com/folsomintel/fuse/commit/f275c43ec4c50f1c465934949ba46875e19b831e))

## [0.41.0](https://github.com/folsomintel/fuse/compare/v0.40.0...v0.41.0) (2026-11-11)


### Features

* keep open tunnel streams across a token rotation ([#356](https://github.com/folsomintel/fuse/issues/356)) ([adf4855](https://github.com/folsomintel/fuse/commit/adf485536deac81304247f1a7d7f07c52300c6ad))
* make merged delta copies movable to a third host with chunk-table mem digests ([#359](https://github.com/folsomintel/fuse/issues/359)) ([e52a487](https://github.com/folsomintel/fuse/commit/e52a4872ae3e0077b0b88c50d47cfac83a777422))
* pick the checkpoint standby by capacity and re-pick when it is cordoned or full ([#355](https://github.com/folsomintel/fuse/issues/355)) ([09bc430](https://github.com/folsomintel/fuse/commit/09bc430c66f48f16057567605ada6ebc378efb0d))
* serve lazy-migrate page faults concurrently over keep-alive connections ([#360](https://github.com/folsomintel/fuse/issues/360)) ([c1657b4](https://github.com/folsomintel/fuse/commit/c1657b42747187c315d46147e980840040a8c65e))
* show each host's firecracker version and flag skew across api, cli and all four sdks ([#358](https://github.com/folsomintel/fuse/issues/358)) ([9084cca](https://github.com/folsomintel/fuse/commit/9084ccab231f9fbe0483cfd34f9393a4a62e040d))


### Bug Fixes

* bump go toolchain to 1.26.11 for GO-2026-6859 ([#364](https://github.com/folsomintel/fuse/issues/364)) ([26c0fb1](https://github.com/folsomintel/fuse/commit/26c0fb1757eb69906deeebe82e76554d62a0c7e4))
* destroy environments stuck in draining and bound the reconcile orphan destroy ([#357](https://github.com/folsomintel/fuse/issues/357)) ([cb3edc4](https://github.com/folsomintel/fuse/commit/cb3edc41fb4420bfed5f26f435879a904e790f0a))


### Performance Improvements

* diff the rootfs by extent map during the final migrate pause ([#354](https://github.com/folsomintel/fuse/issues/354)) ([e847991](https://github.com/folsomintel/fuse/commit/e84799115c5824c8e58703e752baf94f6c5a0322))

## [0.40.0](https://github.com/folsomintel/fuse/compare/v0.39.0...v0.40.0) (2026-11-10)


### Features

* add wireguard egress provider with a per-environment config secret ([#323](https://github.com/folsomintel/fuse/issues/323)) ([5808e2d](https://github.com/folsomintel/fuse/commit/5808e2d61fba23e97288538ccbb812e0c84ac21c))

## [0.39.0](https://github.com/folsomintel/fuse/compare/v0.38.0...v0.39.0) (2026-11-05)


### Features

* add hitl computer gates, desktop takeover, review requests and deciders across api, cli and all four sdks ([#331](https://github.com/folsomintel/fuse/issues/331)) ([0c2d14d](https://github.com/folsomintel/fuse/commit/0c2d14dfef99e07cbc5a0f2ca91c37c0a03277ad))

## [0.38.0](https://github.com/folsomintel/fuse/compare/v0.37.1...v0.38.0) (2026-11-05)


### Features

* add hitl exec and lifecycle gates across api, cli and all four sdks ([#324](https://github.com/folsomintel/fuse/issues/324)) ([d994a79](https://github.com/folsomintel/fuse/commit/d994a79b7a99c2ff8329b7cdccbe9c719eb8e0b8))
* add hitl intervention core with ask requests across api, cli and all four sdks ([#318](https://github.com/folsomintel/fuse/issues/318)) ([8e571a8](https://github.com/folsomintel/fuse/commit/8e571a817757433a59ce7455a0e4676b562fca8c))
* add hitl scoped keys, actors, audit log and webhooks across api, cli and all four sdks ([#319](https://github.com/folsomintel/fuse/issues/319)) ([4e5bf09](https://github.com/folsomintel/fuse/commit/4e5bf090b463532e144a5be25868dcc989d6aa54))
* add hitl secret requests, terminal takeover and stall/expiry signals across api, cli and all four sdks ([#325](https://github.com/folsomintel/fuse/issues/325)) ([343ccc1](https://github.com/folsomintel/fuse/commit/343ccc1c3fa9593ad0cddb0ae9d72f24cdafe645))

## [0.37.1](https://github.com/folsomintel/fuse/compare/v0.37.0...v0.37.1) (2026-10-23)


### Bug Fixes

* migrate homebrew cask post install hook to install_steps for goreleaser 2.19 ([#307](https://github.com/folsomintel/fuse/issues/307)) ([e6a02c9](https://github.com/folsomintel/fuse/commit/e6a02c90361104bdb565698ad8de8aa579f602a3))
* resolve open dependabot alerts across docs and the sdks ([#304](https://github.com/folsomintel/fuse/issues/304)) ([1cf865a](https://github.com/folsomintel/fuse/commit/1cf865a24dfd4728c2191fac5da38c1cae2e53a6))

## [0.37.0](https://github.com/folsomintel/fuse/compare/v0.36.0...v0.37.0) (2026-10-03)


### Features

* pick a host other than the source when a migrate names no target ([#301](https://github.com/folsomintel/fuse/issues/301)) ([312a65e](https://github.com/folsomintel/fuse/commit/312a65e92404eebd70cae2373e7d8720b36b645f))

## [0.36.0](https://github.com/folsomintel/fuse/compare/v0.35.2...v0.36.0) (2026-10-03)


### Features

* export prometheus metrics from fuse-proxy ([#298](https://github.com/folsomintel/fuse/issues/298)) ([6ca3e69](https://github.com/folsomintel/fuse/commit/6ca3e69e66753c033797cc93315768a16020c83b))
* per-host, fleet and lifecycle metrics plus a local fuse dashboard ([#299](https://github.com/folsomintel/fuse/issues/299)) ([41d0021](https://github.com/folsomintel/fuse/commit/41d002153061d162cb55250e472c04ef8cb5e1a7))

## [0.35.2](https://github.com/folsomintel/fuse/compare/v0.35.1...v0.35.2) (2026-10-03)


### Bug Fixes

* resume a --huge-pages vm from a snapshot merged from a delta ([#296](https://github.com/folsomintel/fuse/issues/296)) ([103f706](https://github.com/folsomintel/fuse/commit/103f706f2a88fc674cf3a3746f2742f04287c705))

## [0.35.1](https://github.com/folsomintel/fuse/compare/v0.35.0...v0.35.1) (2026-10-03)


### Bug Fixes

* deflake the tunnel address-change test that blocked the v0.35.0 release ([#294](https://github.com/folsomintel/fuse/issues/294)) ([d40f0e6](https://github.com/folsomintel/fuse/commit/d40f0e69826ed722cdbfe87e78a7cbbab57a2be4))

## [0.35.0](https://github.com/folsomintel/fuse/compare/v0.34.0...v0.35.0) (2026-10-03)


### Features

* pin the firecracker version every host installs ([#291](https://github.com/folsomintel/fuse/issues/291)) ([b237a4e](https://github.com/folsomintel/fuse/commit/b237a4ee21173299e7aac13920071734223675a0))
* shrink guests with virtio-mem hotplug before a live migrate ([#289](https://github.com/folsomintel/fuse/issues/289)) ([75d7690](https://github.com/folsomintel/fuse/commit/75d76902911e40c6b0ffe82899df7cbd1f90f9ff))

## [0.34.0](https://github.com/folsomintel/fuse/compare/v0.33.0...v0.34.0) (2026-10-02)


### Features

* **desktop:** choose the window manager at bake time via FC_DESKTOP_WMS ([#275](https://github.com/folsomintel/fuse/issues/275)) ([88c4dfa](https://github.com/folsomintel/fuse/commit/88c4dfa82ec4e4df346162dc41e0b2fba1bd5f4a))
* **desktop:** pick the window manager per environment with desktop.wm ([#276](https://github.com/folsomintel/fuse/issues/276)) ([8ce510e](https://github.com/folsomintel/fuse/commit/8ce510e263cfc3c82e34bc0126ddead9389dbd22))

## [0.33.0](https://github.com/folsomintel/fuse/compare/v0.32.0...v0.33.0) (2026-10-02)


### Features

* delta live migrate and background checkpoint chains ([#273](https://github.com/folsomintel/fuse/issues/273)) ([75365da](https://github.com/folsomintel/fuse/commit/75365da4f07828f53d58b6e9f0836ffad566ee61))
* lazy live migrate via userfaultfd demand paging ([#272](https://github.com/folsomintel/fuse/issues/272)) ([408077a](https://github.com/folsomintel/fuse/commit/408077a1798b168fea9c4d88dc618109a0d61501))
* move live snapshots between hosts and resume them (live migrate) ([#269](https://github.com/folsomintel/fuse/issues/269)) ([1d2b2b3](https://github.com/folsomintel/fuse/commit/1d2b2b351f138293d232737f7be11de06e6ce0b2))
* stable environment urls via fuse-proxy and a quic tunnel ([#271](https://github.com/folsomintel/fuse/issues/271)) ([ac2e2dd](https://github.com/folsomintel/fuse/commit/ac2e2ddfaa93db3c99a616ebf8ffb6e0376ced0c))

## [0.32.0](https://github.com/folsomintel/fuse/compare/v0.31.0...v0.32.0) (2026-09-20)


### Features

* add migrate API handler, types, and OpenAPI spec ([#258](https://github.com/folsomintel/fuse/issues/258)) ([64270de](https://github.com/folsomintel/fuse/commit/64270de07720a06ef3e7db226f0958511d390f7f))
* add migrate CLI command and Go SDK method ([#259](https://github.com/folsomintel/fuse/issues/259)) ([7bc9346](https://github.com/folsomintel/fuse/commit/7bc93463ad3fd70643f34f75c89d5b6799cbb300))
* add MigrateVM orchestrator method ([#257](https://github.com/folsomintel/fuse/issues/257)) ([d18635a](https://github.com/folsomintel/fuse/commit/d18635aabbcc23446a41ab25032c4e5cfc2110da))


### Bug Fixes

* gofmt migrate.go ([ad17ff2](https://github.com/folsomintel/fuse/commit/ad17ff22ea8c36970b412b8bac1a17eda9a9bf9c))

## [0.31.0](https://github.com/folsomintel/fuse/compare/v0.30.0...v0.31.0) (2026-09-17)


### Features

* **egress:** boot wiring, public api, sdks, guest env and e2e ([#256](https://github.com/folsomintel/fuse/issues/256)) ([e626325](https://github.com/folsomintel/fuse/commit/e626325da61514d63ca2ab672ca5c4ff9a0bae14))
* **egress:** health, metrics and events, cloudflare warp, and the docs ([#254](https://github.com/folsomintel/fuse/issues/254)) ([50280d4](https://github.com/folsomintel/fuse/commit/50280d407759e30e525d63349d25400fbb95009a))
* **egress:** types, registry, mock provider and host-agent policy ([#251](https://github.com/folsomintel/fuse/issues/251)) ([b58ac10](https://github.com/folsomintel/fuse/commit/b58ac107cca78375d3ce10113bae7d8ede211618))

## [0.30.0](https://github.com/folsomintel/fuse/compare/v0.29.3...v0.30.0) (2026-09-12)


### Features

* **fusefile:** finish expose (shorthand, protocol, and the published url) ([#248](https://github.com/folsomintel/fuse/issues/248)) ([eb30443](https://github.com/folsomintel/fuse/commit/eb3044386b19c333f9e39f9e396403c311603d8a))


### Bug Fixes

* clear all 19 open security alerts (17 dependabot + 2 codeql) ([#249](https://github.com/folsomintel/fuse/issues/249)) ([d69d741](https://github.com/folsomintel/fuse/commit/d69d74170541fce9b78c0a07539e02096d39efc8))

## [0.29.3](https://github.com/folsomintel/fuse/compare/v0.29.2...v0.29.3) (2026-09-04)


### Bug Fixes

* **local:** probe leases before use, verify pid identity, and honor version on reinstall ([#232](https://github.com/folsomintel/fuse/issues/232)) ([29c7ed9](https://github.com/folsomintel/fuse/commit/29c7ed93cd81d9803a5dd18cf2145d64e7730400))

## [0.29.2](https://github.com/folsomintel/fuse/compare/v0.29.1...v0.29.2) (2026-09-02)


### Performance Improvements

* probe tcp before forking ssh in guest readiness wait ([#230](https://github.com/folsomintel/fuse/issues/230)) ([3c7816a](https://github.com/folsomintel/fuse/commit/3c7816a828ecc42ac55d8a56cd746557cfbbe6bd))
* quiet guest kernel boot log to cut serial console time ([#229](https://github.com/folsomintel/fuse/issues/229)) ([bfaaba4](https://github.com/folsomintel/fuse/commit/bfaaba482f907ef0787ec3f2e47f9f2e17b49f4f))

## [0.29.1](https://github.com/folsomintel/fuse/compare/v0.29.0...v0.29.1) (2026-08-23)


### Bug Fixes

* **orchestrator:** reject fork and seed from a live snapshot instead of failing at boot ([#221](https://github.com/folsomintel/fuse/issues/221)) ([5502c77](https://github.com/folsomintel/fuse/commit/5502c7724ce919c031cba31a378aadefb0fa6ad2))
* **test:** base64-decode exec stdout in the live snapshot e2e ([#220](https://github.com/folsomintel/fuse/issues/220)) ([01881d7](https://github.com/folsomintel/fuse/commit/01881d7824e83bdda4fdbba3d167e0d4f8fdd2a4))

## [0.29.0](https://github.com/folsomintel/fuse/compare/v0.28.0...v0.29.0) (2026-08-23)


### Features

* **fc-agent:** live memory snapshots and in-place resume ([#216](https://github.com/folsomintel/fuse/issues/216)) ([f79b8cb](https://github.com/folsomintel/fuse/commit/f79b8cb075d8bc0822789a774dcc306719b552c0))
* **snapshots:** surface live snapshots through the api, cli and sdks ([#217](https://github.com/folsomintel/fuse/issues/217)) ([499800e](https://github.com/folsomintel/fuse/commit/499800e81ce20569af53edce586f24e3bb0100a8))

## [0.28.0](https://github.com/folsomintel/fuse/compare/v0.27.0...v0.28.0) (2026-08-19)


### Features

* **desktop:** live view of the desktop with human takeover ([#207](https://github.com/folsomintel/fuse/issues/207)) ([480215e](https://github.com/folsomintel/fuse/commit/480215e8ce24132aad00c270e6349775b7b17c98))


### Bug Fixes

* keep firecracker api sockets under a short path to respect sun_len ([#214](https://github.com/folsomintel/fuse/issues/214)) ([566b22d](https://github.com/folsomintel/fuse/commit/566b22d7eafe522c1d0bed308f81f9f4f82ed352))

## [0.27.0](https://github.com/folsomintel/fuse/compare/v0.26.0...v0.27.0) (2026-08-16)


### Features

* ent orm spike for the orchestrator state store ([#206](https://github.com/folsomintel/fuse/issues/206)) ([f5fbe66](https://github.com/folsomintel/fuse/commit/f5fbe66dc7d673ec9fed4fde8810e3ec540b6bb3))

## [0.26.0](https://github.com/folsomintel/fuse/compare/v0.25.0...v0.26.0) (2026-08-16)


### Features

* **sdks:** rust sdk ([#200](https://github.com/folsomintel/fuse/issues/200)) ([a446ae6](https://github.com/folsomintel/fuse/commit/a446ae6967792e8be20b8f34c461c25257f43b46))

## [0.25.0](https://github.com/folsomintel/fuse/compare/v0.24.0...v0.25.0) (2026-08-16)


### Features

* **cli:** fuse computer commands and the desktop detail row ([#198](https://github.com/folsomintel/fuse/issues/198)) ([e20145d](https://github.com/folsomintel/fuse/commit/e20145daeb4ad74de974ac6ac4c9a5b96db017b2))


### Bug Fixes

* **host-agent:** four bugs in the desktop rootfs bake, found live-verifying computer use ([#197](https://github.com/folsomintel/fuse/issues/197)) ([1565428](https://github.com/folsomintel/fuse/commit/1565428051b7432891cff6848f7d13737513dea1))

## [0.24.0](https://github.com/folsomintel/fuse/compare/v0.23.0...v0.24.0) (2026-08-15)


### Features

* desktop block in the fusefile and the computer wire ([#191](https://github.com/folsomintel/fuse/issues/191)) ([fef55df](https://github.com/folsomintel/fuse/commit/fef55df8b27dc6049b4639792f17870b3aa5a4eb))
* **sdks:** computer use adapter, worked example, and guide ([#193](https://github.com/folsomintel/fuse/issues/193)) ([52fdc23](https://github.com/folsomintel/fuse/commit/52fdc23dbd9df5ca7c9b5e180651a83311ca3a1a))

## [0.23.0](https://github.com/folsomintel/fuse/compare/v0.22.2...v0.23.0) (2026-08-15)


### Features

* **fused:** computer control surface for the desktop image ([#190](https://github.com/folsomintel/fuse/issues/190)) ([6a72abd](https://github.com/folsomintel/fuse/commit/6a72abd77baba08e8e5f6d48ce2b94b8fcc2eaa5))
* **host-agent:** bake a desktop rootfs for computer use ([#189](https://github.com/folsomintel/fuse/issues/189)) ([141c1e0](https://github.com/folsomintel/fuse/commit/141c1e0d7062dd19c5302934eeb560df875d8071))

## [0.22.2](https://github.com/folsomintel/fuse/compare/v0.22.1...v0.22.2) (2026-08-15)


### Bug Fixes

* **ci:** always clear the release label, without needing read:org ([09b968f](https://github.com/folsomintel/fuse/commit/09b968f741ca6262ed160df8d22ba8241d86ddef))

## [0.22.1](https://github.com/folsomintel/fuse/compare/v0.22.0...v0.22.1) (2026-08-15)


### Bug Fixes

* **host-agent:** point compose at podman's socket so services can start ([25b5692](https://github.com/folsomintel/fuse/commit/25b56928dca808d0e0c4bb9fb1015d65f8d93665))
* **host-agent:** write /fuse credentials readable by root only ([25cbd9c](https://github.com/folsomintel/fuse/commit/25cbd9cfd8159925eddcf9c2ce38b4eeab666f4a))
* **orchestrator:** name the gpu when a gpu-less fleet refuses a gpu request ([2d16005](https://github.com/folsomintel/fuse/commit/2d160053ba75ee904536656e2e240fbdc3f8d832))

## [0.22.0](https://github.com/folsomintel/fuse/compare/v0.21.0...v0.22.0) (2026-08-15)


### Features

* **fusefile:** add a top-level name that sets the task id ([#179](https://github.com/folsomintel/fuse/issues/179)) ([b712c06](https://github.com/folsomintel/fuse/commit/b712c0643503cf68e095b59f90a84e51c043b591))

## [0.21.0](https://github.com/folsomintel/fuse/compare/v0.20.0...v0.21.0) (2026-08-15)


### Features

* **api:** accept a files map on create and upload it before the startup script ([b674e5c](https://github.com/folsomintel/fuse/commit/b674e5c17ec95e4050f69703d156548bb4bec8dc))
* **cli:** add .fuseignore to bound what the copy block ships ([#177](https://github.com/folsomintel/fuse/issues/177)) ([02888f7](https://github.com/folsomintel/fuse/commit/02888f7d3037d3050a3f9e4fb72495e3fffb2476))
* **cli:** scaffold the build block and label steps from it ([8f6f9b2](https://github.com/folsomintel/fuse/commit/8f6f9b2af401f02194c43f35958d73b6967d2edb))
* **cli:** walk copy sources into guest files and send them with create ([5823893](https://github.com/folsomintel/fuse/commit/5823893647f0e8be7b02fbac2f9d67a76d1b8923))
* **fusefile:** add a copy block for shipping local files into the guest ([ddce129](https://github.com/folsomintel/fuse/commit/ddce1297cf189ec613b6a619b3982cad0298d9f8))
* **fusefile:** add a copy block with from/to entries to the schema and validator ([a84bda5](https://github.com/folsomintel/fuse/commit/a84bda545bf1668b5385ea49388247be1ad08499))
* **fusefile:** add a top-level build block ([72ded77](https://github.com/folsomintel/fuse/commit/72ded7764558e5b8207357b177b64b75c574e9bc))
* **fusefile:** add a top-level build block with setup as a deprecated alias ([b60c23b](https://github.com/folsomintel/fuse/commit/b60c23bff0e3a758a7c81795b563f58799e4f80c))
* **fusefile:** add a top-level env block for setup and run ([96764b7](https://github.com/folsomintel/fuse/commit/96764b75913a525f0e66e89d35d01f874e554a0b))
* **fusefile:** add a top-level env block to the authoring schema ([fde8b8e](https://github.com/folsomintel/fuse/commit/fde8b8e7a6b114dbcc31172af10bb690d282b220))
* **fusefile:** add an environment-level healthcheck probe ([#176](https://github.com/folsomintel/fuse/issues/176)) ([6921acb](https://github.com/folsomintel/fuse/commit/6921acb6ae7927771e6a8de4c0883ee3cc1858f0))
* **fusefile:** carry the env block in the manifest and source it from the boot script ([19c0616](https://github.com/folsomintel/fuse/commit/19c06161f8ba46f0a0bf45058f2c1045d5ed74a6))
* **fusefile:** compile the build steps as a distinct phase of the startup script ([256b792](https://github.com/folsomintel/fuse/commit/256b792377a2be4e0a0a1da9d24e40299b1d449c))
* **fusefile:** resolve copy entries into absolute guest paths at compile time ([d91c9b8](https://github.com/folsomintel/fuse/commit/d91c9b8516bbb3dede95e7240c6d08770c845fe1))
* **fusefile:** validate top-level env keys and the value-or-secret pair ([23ef188](https://github.com/folsomintel/fuse/commit/23ef188c99beb4982fe45e58dfa7aa94329b58ed))
* **orchestrator:** render the manifest env block to /fuse/env with secrets resolved ([269ed90](https://github.com/folsomintel/fuse/commit/269ed901c6c040d304debeb5d0b0a8a70b823bcf))


### Bug Fixes

* **orchestrator:** re-attach in-flight provisions on restart + reclaim orphaned host allocation ([#68](https://github.com/folsomintel/fuse/issues/68)) ([#172](https://github.com/folsomintel/fuse/issues/172)) ([4ab7590](https://github.com/folsomintel/fuse/commit/4ab759064b27fc1c0fc3b0a0678b92d6f6ba2ec0))

## [0.20.0](https://github.com/folsomintel/fuse/compare/v0.19.0...v0.20.0) (2026-08-14)


### Features

* **fusefile:** accept exec-form command lists for `run` ([#170](https://github.com/folsomintel/fuse/issues/170)) ([fe83049](https://github.com/folsomintel/fuse/commit/fe83049bfc93b164f0d196b6b35553c932e33685)), closes [#91](https://github.com/folsomintel/fuse/issues/91)


### Bug Fixes

* clear the open security alerts (CodeQL + dependabot) ([#167](https://github.com/folsomintel/fuse/issues/167)) ([c454452](https://github.com/folsomintel/fuse/commit/c4544522b0d20ca06468513e165e21db05250b80))
* **host-agent:** return the artifact digest on snapshot create ([#169](https://github.com/folsomintel/fuse/issues/169)) ([94e6207](https://github.com/folsomintel/fuse/commit/94e6207fca4810187f65d25bdce87e1efe37d2ea))

## [0.19.0](https://github.com/folsomintel/fuse/compare/v0.18.0...v0.19.0) (2026-08-14)


### Features

* **api:** expose layer keys, arch filters and a resolve endpoint ([6de04bf](https://github.com/folsomintel/fuse/commit/6de04bf9db2b0e5567b3f3a87aacd80be647a6de))
* **cli:** build and boot from the setup layer cache ([ac05d40](https://github.com/folsomintel/fuse/commit/ac05d408a4798a0068e79d65cd38d6afef1245b9))
* content-addressed build layers with peer-to-peer artifact transfer ([d438ac8](https://github.com/folsomintel/fuse/commit/d438ac808a9111f075cd63a48feb2807aba001e4))
* **fusefile:** render setup steps as ranges, not only as one blob ([edc6a83](https://github.com/folsomintel/fuse/commit/edc6a833e721ca397b97c7a8c3275f842f4ca39e))
* **fusefile:** take arch out of the layer key preimage ([4112653](https://github.com/folsomintel/fuse/commit/4112653d3682964b2395c0225085d208c696243b))
* **host-agent:** hash artifacts and serve them to peer agents ([0c011bb](https://github.com/folsomintel/fuse/commit/0c011bb7826718b5c22a9aa1fa872335a94e9fc0))
* **hostwire:** mint artifact grants and verify streamed transfers ([84089e7](https://github.com/folsomintel/fuse/commit/84089e761d73e7c39c90be8e99e2e564831b4a5e))
* **orchestrator:** persist and look up build layers by cache key ([8733afb](https://github.com/folsomintel/fuse/commit/8733afb19c1a97e22fa8fc3cab57b6599c3c29f9))
* **orchestrator:** prefer hosts holding an artifact and pull when none can ([d64b77f](https://github.com/folsomintel/fuse/commit/d64b77f1444f23beb10028a738c56bb38f917a01))
* **sdks:** add the layer resolve and label operations ([939c938](https://github.com/folsomintel/fuse/commit/939c938c99d41c3690a5c19b773e30fceaa34497))
* **sdks:** mirror layer key, arch and digest across all three sdks ([3312bd3](https://github.com/folsomintel/fuse/commit/3312bd3188fa8cf5f5a0ed8b0fb34bce0706e2b2))


### Bug Fixes

* **host-agent:** keep request data out of artifact paths and headers ([a0b736e](https://github.com/folsomintel/fuse/commit/a0b736e505963ae41c7061f49fa527beb189749a))
* **orchestrator:** file layer artifacts under the caller's scope ([4d5bfe6](https://github.com/folsomintel/fuse/commit/4d5bfe6492f8a98367c460f600976c36d03ef794))

## [0.18.0](https://github.com/folsomintel/fuse/compare/v0.17.0...v0.18.0) (2026-08-10)


### Features

* **cli:** explain startup script timeouts instead of relaying invalid argument ([5670404](https://github.com/folsomintel/fuse/commit/56704045cfcad6049d6e415614ee30588dd76092))
* **cli:** harden `fuse up` for the v2 authoring surface ([6508108](https://github.com/folsomintel/fuse/commit/6508108259c72970cace2269893da30af2852985))

## [0.17.0](https://github.com/folsomintel/fuse/compare/v0.16.0...v0.17.0) (2026-08-10)


### Features

* **cli:** adaptive colors, progress bar, and status dashboard ([e7c114f](https://github.com/folsomintel/fuse/commit/e7c114f9dff01f77a0f37cb17f86d48c3ce4e55a))
* **cli:** adaptive colors, provisioning progress bar, and status dashboard ([04a72b6](https://github.com/folsomintel/fuse/commit/04a72b6472cfc965abb3d773210702ae6d1e43c4))
* cursor-paginate list endpoints, drop CreateSnapshot full-table scan ([7a804a1](https://github.com/folsomintel/fuse/commit/7a804a1204919c76fab4a49707b4ac0f5993105e))


### Bug Fixes

* address codeql alerts in host agents ([c2f3f06](https://github.com/folsomintel/fuse/commit/c2f3f065abe36ef0c4b3578808ad8fb3003db73b))

## [0.16.0](https://github.com/folsomintel/fuse/compare/v0.15.0...v0.16.0) (2026-08-02)


### Features

* local dev with the real stack (fuse local) + arch-aware scheduling ([#157](https://github.com/folsomintel/fuse/issues/157)) ([4ffe689](https://github.com/folsomintel/fuse/commit/4ffe6898c1197c5713cebc85bf1dd45cff3a2232))

## [0.15.0](https://github.com/folsomintel/fuse/compare/v0.14.0...v0.15.0) (2026-08-02)


### Features

* **fusefile:** Finish workspace semantics with per-step workdir ([#155](https://github.com/folsomintel/fuse/issues/155)) ([27f63c1](https://github.com/folsomintel/fuse/commit/27f63c10df962f61456174cc9517dffad54e9d0a))

## [0.14.0](https://github.com/folsomintel/fuse/compare/v0.13.1...v0.14.0) (2026-07-31)


### Features

* **fusefile:** close the remaining validation gaps in parse and compile ([#149](https://github.com/folsomintel/fuse/issues/149)) ([e3b6402](https://github.com/folsomintel/fuse/commit/e3b640210f7b773dd94f80e8730e7e7e076b8942))
* **fusefile:** publish a json schema for editor autocomplete and inline validation ([#151](https://github.com/folsomintel/fuse/issues/151)) ([60a0309](https://github.com/folsomintel/fuse/commit/60a0309cb57de896f004974330a03eb90f8b11b2))
* **fusefile:** unify the cpu, memory, disk, and gpu resource syntax ([#150](https://github.com/folsomintel/fuse/issues/150)) ([5dedda0](https://github.com/folsomintel/fuse/commit/5dedda04f99876666d08751dc78ef7db45186e5a))


### Bug Fixes

* **orchestrator:** register forks in fm.vms as provisioning before create so reconcile cannot orphan-destroy them ([#148](https://github.com/folsomintel/fuse/issues/148)) ([dbb1f72](https://github.com/folsomintel/fuse/commit/dbb1f720ee028842e449164e64dce809bbd50c66))

## [0.13.1](https://github.com/folsomintel/fuse/compare/v0.13.0...v0.13.1) (2026-07-31)


### Bug Fixes

* **host-agent:** bracket IPv6 and prefer IPv4 when composing host:port URLs ([#146](https://github.com/folsomintel/fuse/issues/146)) ([ce167e9](https://github.com/folsomintel/fuse/commit/ce167e9e8f64f38dfa6c0616a94beae76d25d846))

## [0.13.0](https://github.com/folsomintel/fuse/compare/v0.12.0...v0.13.0) (2026-07-31)


### Features

* **fusefile:** add region field to resources block ([#143](https://github.com/folsomintel/fuse/issues/143)) ([e5760a9](https://github.com/folsomintel/fuse/commit/e5760a93a221b8a99d4b6324301506dcfa5bcdbd))
* **fusefile:** expose compose runtime fields on services ([#144](https://github.com/folsomintel/fuse/issues/144)) ([d040a85](https://github.com/folsomintel/fuse/commit/d040a85a0a1eb0ae5069c22bbad6c3536c75bb52))

## [0.12.0](https://github.com/folsomintel/fuse/compare/v0.11.0...v0.12.0) (2026-07-31)


### Features

* **cli:** add fuse validate to check a Fusefile offline ([#130](https://github.com/folsomintel/fuse/issues/130)) ([5e2d72d](https://github.com/folsomintel/fuse/commit/5e2d72d3bbe5ce9cd80b090617546fdacef9c6b5))
* **fusefile:** add files and startup_timeout, and correct the image examples ([#137](https://github.com/folsomintel/fuse/issues/137)) ([259ca9d](https://github.com/folsomintel/fuse/commit/259ca9da41f9344efe577b33b551d3f82d94fc6f))

## [0.11.0](https://github.com/folsomintel/fuse/compare/v0.10.0...v0.11.0) (2026-07-30)


### Features

* **cli:** add fuse compile to print what a Fusefile compiles into ([#131](https://github.com/folsomintel/fuse/issues/131)) ([b0e600e](https://github.com/folsomintel/fuse/commit/b0e600e6b95eb5f4cd93bc32cd3cc908a19712a4))
* **cli:** report per-step cache state, timing, and miss reason in fuse up ([#132](https://github.com/folsomintel/fuse/issues/132)) ([5c437dc](https://github.com/folsomintel/fuse/commit/5c437dc3bf83c045a51f0a0c67a356df765d3805))
* **fusefile:** add placement block for host pinning and label selectors ([#136](https://github.com/folsomintel/fuse/issues/136)) ([420ca17](https://github.com/folsomintel/fuse/commit/420ca17fbe05b7c3b1ce17cbf7574aa2589fa29b))
* **fusefile:** add resources.idle_timeout ([#135](https://github.com/folsomintel/fuse/issues/135)) ([7b3c3e6](https://github.com/folsomintel/fuse/commit/7b3c3e6ad608c05bcbe79a0d989daf5e68b69b92))
* **fusefile:** content-addressed layer cache keys for setup steps ([#133](https://github.com/folsomintel/fuse/issues/133)) ([a6b8107](https://github.com/folsomintel/fuse/commit/a6b8107c3084caac01fade09a58cfacc802208cf))

## [0.10.0](https://github.com/folsomintel/fuse/compare/v0.9.2...v0.10.0) (2026-07-30)


### Features

* **cli:** add `fuse build` to run the build phase separately from `fuse up` ([#128](https://github.com/folsomintel/fuse/issues/128)) ([aa175ed](https://github.com/folsomintel/fuse/commit/aa175edfebded26055b001adf97f35df1f30b975))

## [0.9.2](https://github.com/folsomintel/fuse/compare/v0.9.1...v0.9.2) (2026-07-29)


### Bug Fixes

* bound request bodies and slow clients across orchestrator and host agents ([#119](https://github.com/folsomintel/fuse/issues/119)) ([70387d8](https://github.com/folsomintel/fuse/commit/70387d81bd4c82f7a2006ce463bfd32054e249e3))
* clear dependabot and CodeQL security alerts ([#88](https://github.com/folsomintel/fuse/issues/88)) ([bac883a](https://github.com/folsomintel/fuse/commit/bac883a35390671a2d6fe6e642bcf04d8c6704fa))
* contain qemu image paths to prevent cross-vm rootfs reads ([#117](https://github.com/folsomintel/fuse/issues/117)) ([c91dd27](https://github.com/folsomintel/fuse/commit/c91dd273cc34b450397cc63247f24712302f509f))
* patch reachable go vulnerabilities and gate ci on govulncheck ([#118](https://github.com/folsomintel/fuse/issues/118)) ([f0d43ca](https://github.com/folsomintel/fuse/commit/f0d43cab7e0564a06b72fdae2c0035fd285ea18d))
* preserve secure session cookies behind tls proxies and fail closed on partial tls config ([#120](https://github.com/folsomintel/fuse/issues/120)) ([5a24a58](https://github.com/folsomintel/fuse/commit/5a24a5836f52f3dde11a598b1e26bf33d97307d7))
* remove the duplicate govulncheck job that made ci.yml unparseable ([#124](https://github.com/folsomintel/fuse/issues/124)) ([4ad3d7e](https://github.com/folsomintel/fuse/commit/4ad3d7ec927409436007060e493e462287a7ff84))
* restrict host mutations and harden provider egress ([#121](https://github.com/folsomintel/fuse/issues/121)) ([6d96522](https://github.com/folsomintel/fuse/commit/6d9652265dba44116d2de53e0f89a555dc961c31))
* **security:** patch reachable go vulns and verify release asset checksums ([#110](https://github.com/folsomintel/fuse/issues/110)) ([7198070](https://github.com/folsomintel/fuse/commit/719807072099ae99dd41408b1de674cc526b592e))
* stop gatekeeper blocking the brew-installed cli on macos ([#123](https://github.com/folsomintel/fuse/issues/123)) ([f399b9e](https://github.com/folsomintel/fuse/commit/f399b9eed2eb8ec0bbc5d2a07e0feb35325715ee))
* verify goreleaser checksums before installing release assets ([#122](https://github.com/folsomintel/fuse/issues/122)) ([48a3062](https://github.com/folsomintel/fuse/commit/48a30622ac1f3ef78a81a3cae4bf09c48fa01e6e))

## [0.9.1](https://github.com/folsomintel/fuse/compare/v0.9.0...v0.9.1) (2026-07-22)


### Bug Fixes

* snapshot delete deadlock, unbounded startup scripts, and inert workspace ([#74](https://github.com/folsomintel/fuse/issues/74)) ([963f573](https://github.com/folsomintel/fuse/commit/963f5738e1392062ba81a227a7c49f7aa435fb88))

## [0.9.0](https://github.com/folsomintel/fuse/compare/v0.8.0...v0.9.0) (2026-07-20)


### Features

* per-instance MIG allocation (issue [#41](https://github.com/folsomintel/fuse/issues/41)) ([#71](https://github.com/folsomintel/fuse/issues/71)) ([6cc4132](https://github.com/folsomintel/fuse/commit/6cc41324830d1997599dcf5d71eadb87ebe53910))

## [0.8.0](https://github.com/folsomintel/fuse/compare/v0.7.0...v0.8.0) (2026-07-19)


### Features

* **cli:** expose gpu allocation in environment create, hosts list, and host metrics ([7a70b59](https://github.com/folsomintel/fuse/commit/7a70b59e3ec64201d6ef4895529fa93e1329629e))
* **cli:** expose GPU allocation in environment create, hosts list, and host metrics ([5ce4b49](https://github.com/folsomintel/fuse/commit/5ce4b49a6be8d100bc12d36cab2210eb45d29f3b))
* **docs:** re-write ([38f1244](https://github.com/folsomintel/fuse/commit/38f12443d35bc9a108cb5fda8f536a89abe2a1a6))
* **sdks:** bring typescript and python sdks to gpu parity with go ([c637018](https://github.com/folsomintel/fuse/commit/c6370182baf2bba15020900c7916c4f4696c8d47))
* **sdks:** bring TypeScript and Python SDKs to GPU parity with Go ([64a7265](https://github.com/folsomintel/fuse/commit/64a72655699b3c64130cd94d0031334217985806))


### Bug Fixes

* **cli:** make fuse up return once the environment is running ([c1ce30b](https://github.com/folsomintel/fuse/commit/c1ce30bcb2580813fcb4eb3a80aac0561793caf2))
* **cli:** make fuse up return once the environment is running ([56c052c](https://github.com/folsomintel/fuse/commit/56c052c26b8a880695723f434a0deaf149d22645))
* **cli:** treat a dropped event stream as a failure, not a ready environment ([1e3b900](https://github.com/folsomintel/fuse/commit/1e3b900dadc498cdb441a4a637110121a342ed20))
* **docs:** redirect / and /docs to the learn landing, align worker name with workers builds ([8218238](https://github.com/folsomintel/fuse/commit/82182387e84bc64af80bb04cbab1e2890023730e))
* **docs:** redirect / and /docs to the learn landing, align worker name with workers builds ([2b10bea](https://github.com/folsomintel/fuse/commit/2b10bea290515f2d02c2432b49a352a2f9ff1f9f))
* **orchestrator:** enforce MIGCapable and honor gpu_kind on MIG placement ([1ad63ee](https://github.com/folsomintel/fuse/commit/1ad63ee49751f0d9c864c47c933bda863639318f))
* **orchestrator:** enforce MIGCapable and honor gpu_kind on MIG placement ([ab5e0fb](https://github.com/folsomintel/fuse/commit/ab5e0fb030e1629b2ed43e6a844827524c8f1da3))
* **orchestrator:** gate the host-kind fallback on a device reporting no model ([adefd8c](https://github.com/folsomintel/fuse/commit/adefd8ccd30c7bfb4f28ac6a1a44a7c1ad766dcc))
* **orchestrator:** return 4xx instead of 500 for six permanent preconditions ([e1510d1](https://github.com/folsomintel/fuse/commit/e1510d1190428e09d51f9ca54d70bb6865bcfc6f))
* **orchestrator:** return 4xx instead of 500 for six permanent preconditions ([84d7ab7](https://github.com/folsomintel/fuse/commit/84d7ab7c3a4267272301c2d288f816c34377be9a))

## [0.7.0](https://github.com/folsomintel/fuse/compare/v0.6.0...v0.7.0) (2026-07-19)


### Features

* **api:** validate gpu_profile against mig-capable kind for raw callers ([#42](https://github.com/folsomintel/fuse/issues/42)) ([06281d9](https://github.com/folsomintel/fuse/commit/06281d973489309a470950d1f7675167c7de3604))
* **fusefile:** reject gpu_profile on non-mig-capable gpu kinds ([#42](https://github.com/folsomintel/fuse/issues/42)) ([c53ef8a](https://github.com/folsomintel/fuse/commit/c53ef8a5fd7e647bb81846a5beb05969d3a965e5))
* **gpu:** fractional MIG passthrough (D5 / [#32](https://github.com/folsomintel/fuse/issues/32)) ([bc94b20](https://github.com/folsomintel/fuse/commit/bc94b202a67f4a0e49539f104ea50c935f42bf10))
* **gpu:** wire fractional MIG (gpu_profile / mdev) end to end ([771a0df](https://github.com/folsomintel/fuse/commit/771a0df88a523f4b203a1d9f20d0ec498edd2f0d))
* **host-agent:** enrich vfio-inventory with per-gpu probe data ([#34](https://github.com/folsomintel/fuse/issues/34)) ([bbe4262](https://github.com/folsomintel/fuse/commit/bbe426263c674788229f47a0a287f843e3a46816))
* **host-agent:** probe per-gpu inventory in host_capacity ([#33](https://github.com/folsomintel/fuse/issues/33)) ([0a74cda](https://github.com/folsomintel/fuse/commit/0a74cda9721edbe64970278b19b85feceb070684))
* **orchestrator,cli:** probe gpu capacity with operator override ([#36](https://github.com/folsomintel/fuse/issues/36)) ([6552c2f](https://github.com/folsomintel/fuse/commit/6552c2fb8d2708f7d81eccf5571f19dcb3c41743))
* **orchestrator:** carry probed gpu inventory over the capacity wire ([#35](https://github.com/folsomintel/fuse/issues/35)) ([c5d964c](https://github.com/folsomintel/fuse/commit/c5d964c17088f2dd40546cee60ca9850391d9eba))
* **orchestrator:** device-aware gpu inventory, fit, and per-vm binding ([#37](https://github.com/folsomintel/fuse/issues/37), [#38](https://github.com/folsomintel/fuse/issues/38)) ([4d41d3d](https://github.com/folsomintel/fuse/commit/4d41d3dfdb56d557206d3d8c84b172d6c9c4fc14))
* **orchestrator:** recompute gpu allocation from live vms on restart ([#39](https://github.com/folsomintel/fuse/issues/39)) ([f2ca1b0](https://github.com/folsomintel/fuse/commit/f2ca1b04ea8d572f0b51595c164f549403593fac))
* validate gpu_profile against mig-capable kind (epic [#31](https://github.com/folsomintel/fuse/issues/31), closes [#42](https://github.com/folsomintel/fuse/issues/42)) ([fb81a8b](https://github.com/folsomintel/fuse/commit/fb81a8b9b6460847c3adab45015b6bd45828b13d))


### Bug Fixes

* **cli:** repair broken host register command from mig merge ([3e2181b](https://github.com/folsomintel/fuse/commit/3e2181b3ec6a4fcdb840f64cbcd2690bd4782039))
* **cli:** repair broken host register command from mig merge ([6af73ff](https://github.com/folsomintel/fuse/commit/6af73ff73be5319f2122bbc02664ac3e019ef735))

## [0.6.0](https://github.com/folsomintel/fuse/compare/v0.5.0...v0.6.0) (2026-07-17)


### Features

* **cli:** add support for --no-verify flag to connect and quickstart commands ([b43f7b2](https://github.com/folsomintel/fuse/commit/b43f7b254eeff90a07747811e3700af8400c5a19))

## [0.5.0](https://github.com/folsomintel/fuse/compare/v0.4.0...v0.5.0) (2026-07-17)


### Features

* **docs:** fix build ([af462c8](https://github.com/folsomintel/fuse/commit/af462c8ef849be8267d1b87304f574365cb65349))
* **orchestrator:** add /v1/version endpoint and 404 route disambiguation ([aca3600](https://github.com/folsomintel/fuse/commit/aca3600a23afad062f0f18eb4e1f49b1aac3eb58))


### Bug Fixes

* **ci:** wire NPM_TOKEN into npm publish step ([29fb525](https://github.com/folsomintel/fuse/commit/29fb525234a0258379e2f1bdd3b01a7fc1dc62a9))
* **docs:** build the open-next worker so cloudflare deploy succeeds ([c23d1b3](https://github.com/folsomintel/fuse/commit/c23d1b343ce1b875266d1e17a5445e30bf375564))
* **docs:** reduce worker size under cloudflare limit (limit shiki langs, drop dynamic og route) ([5915d1d](https://github.com/folsomintel/fuse/commit/5915d1dc91189495cb5d9c27ef64e16510a56809))
* **host-agent:** update ssh control socket path calculation and reuse logic ([c39ec7b](https://github.com/folsomintel/fuse/commit/c39ec7be0e8aaae6149f7df60f6a8ab224ff057b))

## [0.4.0](https://github.com/folsomintel/fuse/compare/v0.3.0...v0.4.0) (2026-07-15)


### Features

* **api:** expose guest exec and an attach stream over the http api ([827b2a7](https://github.com/folsomintel/fuse/commit/827b2a72feaceae959b90cc49f8cc08f4ea8bb27))
* **cli:** add environment exec and environment shell ([04b2b60](https://github.com/folsomintel/fuse/commit/04b2b605c0a153333b842d88232fc3c4bcdfd88e))
* **fork:** implement firecracker environment fork end to end ([fab5dfa](https://github.com/folsomintel/fuse/commit/fab5dfa67d7abef19f0bd125e2aa88a44e7940e1))
* **fork:** implement firecracker environment fork end to end ([a564a8a](https://github.com/folsomintel/fuse/commit/a564a8a86e424d9d3d6fafc118344617601cf6fa))
* **host-agent:** add a pty attach endpoint and honour exec timeouts ([77a2353](https://github.com/folsomintel/fuse/commit/77a235316f5771c071a4b233e7b05507cd7dc4d6))
* **host-agent:** bootstrap command for one-command host bring-up and self-registration ([e0e00c6](https://github.com/folsomintel/fuse/commit/e0e00c61e14e535f23e16fbcca479f65dfa697a1))
* **host-agent:** probe real capacity instead of trusting operator flags ([8ffaf46](https://github.com/folsomintel/fuse/commit/8ffaf464c331bc28e8f9a0b18b94986dc8e5af71))
* **orchestrator:** give Environment.Exec a faithful result and add an Attacher capability ([76a38ea](https://github.com/folsomintel/fuse/commit/76a38ea976c0250cf8135823d6d47c538654964b))
* probe host capacity from the agent instead of trusting operator-declared flags ([916cd65](https://github.com/folsomintel/fuse/commit/916cd650aac010439eded779f0f770f2f5cfc9e5))
* **sdk/go:** add Environments.Exec and an attach stream client ([c32a299](https://github.com/folsomintel/fuse/commit/c32a299e9991b7102f7a844aef98c2c58b7ad479))
* **sdk:** add exec to the typescript and python sdks ([96dae3b](https://github.com/folsomintel/fuse/commit/96dae3b610008112534c00f49c8f489b583f5516))
* **vms:** exec ([355aa71](https://github.com/folsomintel/fuse/commit/355aa71501e29b1b1136d33a85153570b4874f90))


### Bug Fixes

* **api:** reject an attach without tty=1 with a 400 instead of a 500 ([fa69107](https://github.com/folsomintel/fuse/commit/fa69107667710852ef3c1a197359aec1216775d5))
* avoid stale page-cache corruption on fc-agent snapshot restore ([faa7340](https://github.com/folsomintel/fuse/commit/faa734037fcb689bb033e4bca495ee926fbf1640))
* avoid stale page-cache corruption on fc-agent snapshot restore ([2c0732f](https://github.com/folsomintel/fuse/commit/2c0732f1ff8b0c31d0306331e6d47a7124921d92))
* **exec:** let a long guest command outlive both 60s http ceilings ([b9bc805](https://github.com/folsomintel/fuse/commit/b9bc805f0cfb23576a03d82745aaf55c11a6df7a))
* **host-agent:** clamp oversized resize and preserve empty argv elements ([ebe1413](https://github.com/folsomintel/fuse/commit/ebe14133c243712e45840d05dc8ade62d4f8d68c))
* **host-agent:** guard path components inline so codeql sees the sanitizer ([0d1bc92](https://github.com/folsomintel/fuse/commit/0d1bc92b6b537dfc251936e9c09a47c0b68029a0))
* **host-agent:** inline path-component guard at each call site for codeql ([4183e21](https://github.com/folsomintel/fuse/commit/4183e2194bd27ae7ed212e5673d1d1c3bedc3fa1))
* **host-agent:** realpath containment guard for image and snapshot paths ([a39dbee](https://github.com/folsomintel/fuse/commit/a39dbee2ce9cf3bc791c915abc057a495b205a65))
* **host-agent:** reject path traversal in image and snapshot names ([89d3602](https://github.com/folsomintel/fuse/commit/89d36024c6c08f9402512984ff4ac769f58fcdca))
* **host-agent:** simplify image containment guard to match snapshot guard ([e695bf8](https://github.com/folsomintel/fuse/commit/e695bf8a33f27b67d1470bc307ce98c72a54b26b))
* **host-agent:** validate path components with allowlist to satisfy codeql ([0b72b8e](https://github.com/folsomintel/fuse/commit/0b72b8ed0c80cbae328802142302a3e300f927c5))
* resolve blank page content caused by tabMode top grid collision, fix app branding ([7fbde14](https://github.com/folsomintel/fuse/commit/7fbde14f95ccf81eb38562fb27193b501d0b09ec))
* stage the missed Exec-signature fix and pin do_attach's execvp path to SSH_BASE[0] for codeql ([054284a](https://github.com/folsomintel/fuse/commit/054284a8e4ecfd144b584bdd0b9432b70415fc99))
* stop rootfs bake dying silently at e2fsck and unwedge agent rebuilds ([1ea3e30](https://github.com/folsomintel/fuse/commit/1ea3e302e09edaf81fdd469ca45209df50ef2101))
* stop rootfs bake dying silently at e2fsck and unwedge agent rebuilds ([7b951e4](https://github.com/folsomintel/fuse/commit/7b951e4493a4125de3eab3de4c223e994ec77600))

## [0.3.0](https://github.com/folsomintel/fuse/compare/v0.2.0...v0.3.0) (2026-07-12)


### Features

* add GPU allocation and deallocation tests for fleet hosts ([ecda396](https://github.com/folsomintel/fuse/commit/ecda396c27d912b2dc3cbd4a40092ff7de1e75eb))
* add gpu and backend fields to host and resource spec ([812a7d2](https://github.com/folsomintel/fuse/commit/812a7d26ca46da63408b6e86d350296ba0e9b783))
* add GPU support in Fusefile and CLI commands ([245de35](https://github.com/folsomintel/fuse/commit/245de359d961d01ecf0d982a072f22098cf1355b))
* construct provider from host backend at registration ([c6ee941](https://github.com/folsomintel/fuse/commit/c6ee9416e49f65b73e619c68e0a0d795e840501d))
* enhance GPU scheduling logic and startup script handling ([537b890](https://github.com/folsomintel/fuse/commit/537b890fc902e90317e49bba7a17edbf5358ec7f))
* expose gpu and backend fields in api sdks and cli ([1a6b99c](https://github.com/folsomintel/fuse/commit/1a6b99cce674c17edef08fc1820b19f1e5a60dfe))
* **host-agent:** add e2e tests and service for QEMU host agent ([4794638](https://github.com/folsomintel/fuse/commit/47946381ae3f26477b89478bbc0da2002761c6c0))
* **host-agent:** add QEMU host agent (GPU passthrough) ([9567e8a](https://github.com/folsomintel/fuse/commit/9567e8ab38623cebf9935fa2abea7c4bdac96108))
* **orchestrator:** add tests and guardrails for qemu provider's gpu passthrough ([14d29ac](https://github.com/folsomintel/fuse/commit/14d29acb37adaa4949f54f253231dddc690a714d))
* persist gpu and backend fields in postgres state store ([8c37491](https://github.com/folsomintel/fuse/commit/8c37491ad8ecad992fbe69f1fe1d2de1aba062d1))
* **qemu:** add QEMU provider implementation ([629f73c](https://github.com/folsomintel/fuse/commit/629f73c874c9b808f90086c06a03eceaf323c601))
* **qemu:** add QEMU provider implementation ([81bad92](https://github.com/folsomintel/fuse/commit/81bad92d64508ebf96b17d66321bdcaee8d7428d))
* **qemu:** host agent for gpu passthru ([079028a](https://github.com/folsomintel/fuse/commit/079028a7d54daa15c10026b5d5703db2570b2238))
* schedule gpu envs only onto matching qemu hosts ([9c9b3ee](https://github.com/folsomintel/fuse/commit/9c9b3eedf943800ecb4b11cf10e1330e4027889a))
* **sdk:** update ts verison path ([1e0afaf](https://github.com/folsomintel/fuse/commit/1e0afaf6f0cd128817ed63fbd4672bd25c315ddf))


### Bug Fixes

* enforce gpu host capacity and provider ownership ([3100f9d](https://github.com/folsomintel/fuse/commit/3100f9d8093937ea557c315901341a7caa848f24))
* make qemu gpu host setup locally testable ([8dbc5cc](https://github.com/folsomintel/fuse/commit/8dbc5cc50116fecb6b36b23654d59da3086e7360))
* reconcile vms through their host providers ([8521de4](https://github.com/folsomintel/fuse/commit/8521de4a29f6e921fbd708ad374ea11adb7cb232))
* run bake iptables bundle with host network and add nftables to host deps ([6f9911c](https://github.com/folsomintel/fuse/commit/6f9911c85207cec4a5a54b4024c96178e0c8ff9b))
* validate gpu backends and preserve qemu endpoints ([1db3ba2](https://github.com/folsomintel/fuse/commit/1db3ba28432d01c164eb6dcb686d5d99137be1e9))

## [0.2.0](https://github.com/folsomintel/fuse/compare/v0.1.0...v0.2.0) (2026-07-04)


### Features

* add fuse init scaffolding a fusefile ([45cc11b](https://github.com/folsomintel/fuse/commit/45cc11bdd53fd5edc86f8f6537c4f2bcc4a8c20e))
* add fuse up command compiling a fusefile ([d0a2b73](https://github.com/folsomintel/fuse/commit/d0a2b73e0a75fa4787bb0ad2e588c3b27c2d1f82))
* add fusefile parser with strict validation ([3c3c6d4](https://github.com/folsomintel/fuse/commit/3c3c6d4db3209e60c4df4368e1e056582f7d06d2))
* add fusefile schema types ([c081537](https://github.com/folsomintel/fuse/commit/c081537f449dfc869a1cb76380080c88fcf973a2))
* add ingress and image selection fields to create wire, compiler, and orchestrator ([1e96695](https://github.com/folsomintel/fuse/commit/1e966958ba25b76cd94eb8f59db28d5b6cbdced8))
* **api:** add fork environment action and test ([349510c](https://github.com/folsomintel/fuse/commit/349510c4fedf18141c025fad37b539a617bba710))
* bring up declared services via compose at guest boot ([69fba95](https://github.com/folsomintel/fuse/commit/69fba955288e47a887e976067b313e31f209bdd4))
* **cli:** add environment fork command and test ([62c3e00](https://github.com/folsomintel/fuse/commit/62c3e008fe0f960946dedf99441dd935030c463a))
* compile fusefile resources to resource spec ([c1de2c1](https://github.com/folsomintel/fuse/commit/c1de2c1a11416c8bc9cc633876189e105ecf2c85))
* compile fusefile to manifest and startup script ([d5d7145](https://github.com/folsomintel/fuse/commit/d5d7145b22b6049fc42d839ace4cbfea36ae3f0b))
* **orchestrator:** add support for generating Docker Compose files from Fused manifests and implement ForkEnvironment with snapshotting capabilities ([5d67add](https://github.com/folsomintel/fuse/commit/5d67add219e091bc92a2384de8ec06d0eab7fd1f))
* publish exposed ports via fc-expose at boot ([c2955bd](https://github.com/folsomintel/fuse/commit/c2955bd6b17d17ea5eb2e9f90e9991286761b964))
* **sdk-python:** add image, expose, endpoints, and fork to match go sdk ([031d6c6](https://github.com/folsomintel/fuse/commit/031d6c622991670c57650c0c787445887eed7671))
* **sdk-ts:** add image, expose, endpoints, and fork to match go sdk ([410d6bc](https://github.com/folsomintel/fuse/commit/410d6bc16ec9b49260792e614dc356b199947402))
* **sdks:** bring python and ts sdks to fusefile parity with go ([f663c66](https://github.com/folsomintel/fuse/commit/f663c66cfda208a9a2889fc335ad74dfe187f24f))
* support bring-your-own base image via fusefile ([ad8a989](https://github.com/folsomintel/fuse/commit/ad8a989129eeb01926f4aa700bc978746df5b214))


### Bug Fixes

* resolve golangci-lint staticcheck issues (ST1005, S1016) ([60bc1f2](https://github.com/folsomintel/fuse/commit/60bc1f2c6769e9cb466eba468b16c37dec9853b4))
* resolve golangci-lint staticcheck issues (ST1005, S1016) ([61df731](https://github.com/folsomintel/fuse/commit/61df731d78f4dfe04ea2a56f1b06d41ed7c2a0c6))

## [0.1.0](https://github.com/folsomintel/fuse/compare/v0.0.1...v0.1.0) (2026-06-30)


### Features

* add dbcheck --version flag ([ff33577](https://github.com/folsomintel/fuse/commit/ff33577cf3bcdacfc97e30179d504ea0506abfb8))
* **apikeys:** add API keys service ([c866ffa](https://github.com/folsomintel/fuse/commit/c866ffaa80ae61018151fc79f31274a56518aaa2))
* **auth:** add revocable API keys alongside master token ([3732355](https://github.com/folsomintel/fuse/commit/3732355cd89b54f9106f65f512d35363beda35af))
* **auth:** revocable API keys alongside master token ([47c96d7](https://github.com/folsomintel/fuse/commit/47c96d767344421073ebf13ee7e953ed841aa4cf))
* **cli:** add new commands for managing API keys, hosts, and environments ([b301d4c](https://github.com/folsomintel/fuse/commit/b301d4c6147468d6fa4261a96b6636cd25f31f74))
* **deploy:** add co-located orchestrator install to fc-agent.sh ([3981793](https://github.com/folsomintel/fuse/commit/39817935fd55dcc454a985f615ef8f1ce5a8e78a))
* **fuse:** add Go client for Fuse API ([e215c4b](https://github.com/folsomintel/fuse/commit/e215c4b5dba0ead3c6f2ac4789a2ec08ffbb83dd))
* **go:** add environments service and related endpoints ([e104b3f](https://github.com/folsomintel/fuse/commit/e104b3fe35957d5846ec91578c81fb796959b8d4))
* **go:** add Events method to EnvironmentsService for SSE stream ([4c0956c](https://github.com/folsomintel/fuse/commit/4c0956c39af9d68fa700ff139b0edd446200d761))
* **go:** add integration tests for all API endpoints ([7e40b7e](https://github.com/folsomintel/fuse/commit/7e40b7e205d6f2c57508a678923641d2ca1c561e))
* **python:** add new Python SDK client and core modules ([2ade4f8](https://github.com/folsomintel/fuse/commit/2ade4f804249247474f8282815da51e9968ec61c))
* **python:** add new services for managing API keys, environments, events, hosts, and snapshots ([c4bbcfe](https://github.com/folsomintel/fuse/commit/c4bbcfec799dcf0b12b21c403fd270e8626e6b05))
* **python:** add new types and client for Fuse SDK ([dd7fac2](https://github.com/folsomintel/fuse/commit/dd7fac244003fb039f1b54e5488db8de92c70eac))
* release the operator fuse CLI via goreleaser and a homebrew tap ([d1fbe01](https://github.com/folsomintel/fuse/commit/d1fbe016c894432fd7d78b6ef44e9396bf53f503))
* **sdk-ts:** add publishable TypeScript SDK ([cfc37ce](https://github.com/folsomintel/fuse/commit/cfc37ceb33a202f4d3190aedb7df427558bfe24f))
* **sdk-ts:** add publishable TypeScript SDK ([139df90](https://github.com/folsomintel/fuse/commit/139df90dbcbc30b5dbb4642adcba444ae55f578f))
* **sdk:** API error codes ([13c36f8](https://github.com/folsomintel/fuse/commit/13c36f8e60711833196bb218f32ead8d21a0b3d1))
* **sdk:** init it ([ab0a7e9](https://github.com/folsomintel/fuse/commit/ab0a7e96967ab09024a9355a8a907fb60ce07acc))


### Bug Fixes

* **api-keys:** gofmt and check rows.Close error for lint/CI ([fc7e107](https://github.com/folsomintel/fuse/commit/fc7e10786663c38bfaa4f391ae0311377ba7bb97))
* **apikeys_cmd.go, metrics_cmd:** warn before showing secret keys ([b86927e](https://github.com/folsomintel/fuse/commit/b86927e13d6f5a20d045376243a80d5a56bb1dbe))
* **api:** preserve http.Flusher through metrics middleware for SSE ([4bc0a8d](https://github.com/folsomintel/fuse/commit/4bc0a8dc9d30dd9effae02601870b9aa85704612))
* **api:** preserve http.Flusher through metrics middleware for SSE ([61e01f5](https://github.com/folsomintel/fuse/commit/61e01f510de03dfa5eb84f1f01cfb0e71d32e68f))
* derive Go SDK version from build info ([5ba79de](https://github.com/folsomintel/fuse/commit/5ba79dee9312a42a585f0acb732c62827de87fb5))
* derive Python SDK version from package metadata ([12d9404](https://github.com/folsomintel/fuse/commit/12d9404d079dc3b21ffc21c99df5ad5b8b435e16))
* generate TS SDK version from package.json to kill user-agent drift ([3db8131](https://github.com/folsomintel/fuse/commit/3db813123ba99deff892adfb4b234dcc402b5363))
* make CLI version a stampable var ([1b2bc46](https://github.com/folsomintel/fuse/commit/1b2bc469618da8978219bc64fd923f1512e0ad81))
