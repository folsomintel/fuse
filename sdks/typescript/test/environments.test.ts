import { afterEach, describe, expect, it } from "vitest";
import { pathOf, queryOf, readBody, serve, type TestServer } from "./server.js";
import {
  FuseApiError,
  isConflict,
  isFuseApiError,
  isTerminalState,
  State,
} from "../src/index.js";

let current: TestServer | undefined;
afterEach(async () => {
  await current?.close();
  current = undefined;
});

describe("environments", () => {
  it("create posts JSON to /v1/environments and decodes the response", async () => {
    let method: string | undefined;
    let path: string | undefined;
    let auth: string | undefined;
    let body = "";
    current = await serve(async (req, res) => {
      method = req.method;
      path = pathOf(req);
      auth = req.headers.authorization;
      body = await readBody(req);
      res.setHeader("Content-Type", "application/json");
      res.end(`{"id":"vm-1","state":"running","task_id":"task-1","url":"https://x"}`);
    });

    const env = await current.client.environments.create({ task_id: "task-1" });

    expect(method).toBe("POST");
    expect(path).toBe("/v1/environments");
    expect(auth).toBe("Bearer tok");
    expect(JSON.parse(body)).toEqual({ task_id: "task-1" });
    expect(env.id).toBe("vm-1");
    expect(env.state).toBe("running");
  });

  it("create serializes spec.gpu_profile for a fractional MIG request", async () => {
    let body = "";
    current = await serve(async (req, res) => {
      body = await readBody(req);
      res.setHeader("Content-Type", "application/json");
      res.end(`{"id":"vm-1","state":"running","task_id":"task-1","url":"https://x"}`);
    });

    await current.client.environments.create({
      task_id: "task-1",
      spec: { gpus: 2, gpu_kind: "a100", gpu_profile: "1g.10gb" },
    });

    expect(JSON.parse(body)).toEqual({
      task_id: "task-1",
      spec: { gpus: 2, gpu_kind: "a100", gpu_profile: "1g.10gb" },
    });
  });

  it("create serializes spec.vulkan and decodes it from the response", async () => {
    let body = "";
    current = await serve(async (req, res) => {
      body = await readBody(req);
      res.setHeader("Content-Type", "application/json");
      res.end(
        `{"id":"vm-1","state":"running","task_id":"task-1","url":"https://x","spec":{"vulkan":true}}`,
      );
    });

    const env = await current.client.environments.create({
      task_id: "task-1",
      spec: { vulkan: true },
    });

    expect(JSON.parse(body)).toEqual({ task_id: "task-1", spec: { vulkan: true } });
    expect(env.spec?.vulkan).toBe(true);
  });

  it("create serializes the desktop block with its window manager", async () => {
    let body = "";
    current = await serve(async (req, res) => {
      body = await readBody(req);
      res.setHeader("Content-Type", "application/json");
      res.end(`{"id":"vm-1","state":"running","task_id":"task-1","url":"https://x"}`);
    });

    await current.client.environments.create({
      task_id: "task-1",
      desktop: { width: 1280, height: 800, wm: "xfwm4" },
    });

    expect(JSON.parse(body)).toEqual({
      task_id: "task-1",
      desktop: { width: 1280, height: 800, wm: "xfwm4" },
    });
  });

  it("create serializes spec.image and expose to snake_case JSON", async () => {
    let body = "";
    current = await serve(async (req, res) => {
      body = await readBody(req);
      res.setHeader("Content-Type", "application/json");
      res.end(`{"id":"vm-1","state":"running","task_id":"task-1","url":"https://x"}`);
    });

    await current.client.environments.create({
      task_id: "task-1",
      spec: { cpus: 2, image: "ghcr.io/acme/app:latest" },
      expose: [{ port: 8080, as: "web" }, { port: 5432 }],
    });

    expect(JSON.parse(body)).toEqual({
      task_id: "task-1",
      spec: { cpus: 2, image: "ghcr.io/acme/app:latest" },
      expose: [{ port: 8080, as: "web" }, { port: 5432 }],
    });
  });

  it("create carries expose protocol and omits it when unset", async () => {
    let body = "";
    current = await serve(async (req, res) => {
      body = await readBody(req);
      res.setHeader("Content-Type", "application/json");
      res.end(`{"id":"vm-1","state":"running","task_id":"task-1","url":"https://x"}`);
    });

    await current.client.environments.create({
      task_id: "task-1",
      expose: [{ port: 5353, as: "dns", protocol: "udp" }, { port: 8080 }],
    });

    // an entry that names no protocol serializes exactly as it did before the
    // field existed, so upgrading the SDK alone is not a wire change.
    expect(JSON.parse(body)).toEqual({
      task_id: "task-1",
      expose: [{ port: 5353, as: "dns", protocol: "udp" }, { port: 8080 }],
    });
  });

  it("get decodes destroy_failed as a live, non-terminal state", async () => {
    current = await serve((req, res) => {
      res.setHeader("Content-Type", "application/json");
      res.end(
        `{"id":"vm-1","state":"destroy_failed","task_id":"","url":"u","error":"host down"}`,
      );
    });

    const env = await current.client.environments.get("vm-1");

    expect(env.state).toBe(State.DestroyFailed);
    // the environment still exists, so a wait for its end must keep going.
    expect(isTerminalState(env.state)).toBe(false);
  });

  it("get decodes an endpoint protocol, including one it does not know", async () => {
    // protocol is typed as string rather than a union, so a server that grows
    // a third transport does not break decoding. endpoints come back on every
    // environment read, so a strict type here would be a hard failure.
    current = await serve((req, res) => {
      res.setHeader("Content-Type", "application/json");
      res.end(
        `{"id":"vm-1","state":"running","task_id":"task-1","url":"u",` +
          `"endpoints":[{"as":"dns","url":"h:1","port":5353,"protocol":"udp"},` +
          `{"as":"web","url":"h:2","port":8080},` +
          `{"as":"x","url":"h:3","port":1,"protocol":"sctp"}]}`,
      );
    });

    const env = await current.client.environments.get("vm-1");

    expect(env.endpoints?.map((e) => e.protocol)).toEqual(["udp", undefined, "sctp"]);
  });

  it("create carries egress and omits it when unset", async () => {
    const bodies: string[] = [];
    current = await serve(async (req, res) => {
      bodies.push(await readBody(req));
      res.setHeader("Content-Type", "application/json");
      res.end(`{"id":"vm-1","state":"running","task_id":"task-1","url":"https://x"}`);
    });

    await current.client.environments.create({
      task_id: "task-1",
      egress: { mode: "proxy", provider: "mock", protocol: "socks5" },
    });
    await current.client.environments.create({ task_id: "task-1" });
    await current.client.environments.create({
      task_id: "task-1",
      secrets: { WG_CONF: "d2c=" },
      egress: { mode: "proxy", provider: "wireguard", secret: "WG_CONF" },
    });

    // a request that never mentions egress serializes exactly as it did before
    // the field existed, so upgrading the SDK alone is not a wire change.
    expect(bodies.map((b) => JSON.parse(b))).toEqual([
      {
        task_id: "task-1",
        egress: { mode: "proxy", provider: "mock", protocol: "socks5" },
      },
      { task_id: "task-1" },
      {
        task_id: "task-1",
        secrets: { WG_CONF: "d2c=" },
        egress: { mode: "proxy", provider: "wireguard", secret: "WG_CONF" },
      },
    ]);
  });

  it("get decodes an egress status and tolerates a server that omits it", async () => {
    // mode is typed as string rather than a union, so a server that grows a
    // new mode or provider does not break decoding. egress comes back on every
    // environment read from a new server, so a strict type here would be a
    // hard failure.
    current = await serve((req, res) => {
      res.setHeader("Content-Type", "application/json");
      if (pathOf(req) === "/v1/environments/vm-old") {
        res.end(`{"id":"vm-old","state":"running","task_id":"task-1","url":"u"}`);
        return;
      }
      res.end(
        `{"id":"vm-1","state":"running","task_id":"task-1","url":"u",` +
          `"egress":{"mode":"proxy","provider":"mock","protocol":"socks5",` +
          `"endpoint":"socks5h://10.200.3.1:1080"}}`,
      );
    });

    const env = await current.client.environments.get("vm-1");
    expect(env.egress).toEqual({
      mode: "proxy",
      provider: "mock",
      protocol: "socks5",
      endpoint: "socks5h://10.200.3.1:1080",
    });

    const old = await current.client.environments.get("vm-old");
    expect(old.egress).toBeUndefined();
  });

  it("get decodes an endpoints array on EnvironmentInfo", async () => {
    current = await serve((req, res) => {
      res.setHeader("Content-Type", "application/json");
      res.end(
        `{"id":"vm-1","state":"running","task_id":"task-1","url":"u",` +
          `"endpoints":[{"as":"web","url":"https://web.x","port":8080},` +
          `{"url":"https://db.x","port":5432}]}`,
      );
    });

    const env = await current.client.environments.get("vm-1");

    expect(env.endpoints).toEqual([
      { as: "web", url: "https://web.x", port: 8080 },
      { url: "https://db.x", port: 5432 },
    ]);
  });

  it("fork posts action=fork with a ForkOptions body and decodes the result", async () => {
    let method: string | undefined;
    let path: string | undefined;
    let query: string | undefined;
    let body = "";
    current = await serve(async (req, res) => {
      method = req.method;
      path = pathOf(req);
      query = queryOf(req);
      body = await readBody(req);
      res.setHeader("Content-Type", "application/json");
      res.end(
        `{"children":[{"id":"vm-2","state":"running","task_id":"task-1","url":"u"},{"id":"vm-3","state":"running"}]}`,
      );
    });

    const envs = await current.client.environments.fork("vm-1", {
      reuse_snapshot_id: "snap-1",
      comment: "forked",
      live: true,
      count: 2,
    });

    expect(method).toBe("POST");
    expect(path).toBe("/v1/environments/vm-1");
    expect(query).toBe("action=fork");
    expect(JSON.parse(body)).toEqual({
      reuse_snapshot_id: "snap-1",
      comment: "forked",
      live: true,
      count: 2,
    });
    expect(envs.map((e) => e.id)).toEqual(["vm-2", "vm-3"]);
  });

  it("fork refuses a count below 1 before sending", async () => {
    let calls = 0;
    current = await serve(async (_req, res) => {
      calls++;
      res.end("{}");
    });
    await expect(current.client.environments.fork("vm-1", { count: 0 })).rejects.toThrow(
      /count/,
    );
    expect(calls).toBe(0);
  });

  it("migrate posts action=migrate with a MigrateOptions body and decodes the result", async () => {
    let method: string | undefined;
    let path: string | undefined;
    let query: string | undefined;
    let body = "";
    current = await serve(async (req, res) => {
      method = req.method;
      path = pathOf(req);
      query = queryOf(req);
      body = await readBody(req);
      res.setHeader("Content-Type", "application/json");
      res.end(`{"id":"vm-2","state":"running","task_id":"migrate-abc","url":"u"}`);
    });

    const env = await current.client.environments.migrate("vm-1", {
      target_host_id: "host-b",
      live: true,
      lazy: true,
    });

    expect(method).toBe("POST");
    expect(path).toBe("/v1/environments/vm-1");
    expect(query).toBe("action=migrate");
    expect(JSON.parse(body)).toEqual({
      target_host_id: "host-b",
      live: true,
      lazy: true,
    });
    expect(env.id).toBe("vm-2");
  });

  it("exec posts action=exec with an argv body and decodes the result", async () => {
    let method: string | undefined;
    let path: string | undefined;
    let query: string | undefined;
    let body = "";
    current = await serve(async (req, res) => {
      method = req.method;
      path = pathOf(req);
      query = queryOf(req);
      body = await readBody(req);
      res.setHeader("Content-Type", "application/json");
      res.end(`{"exit_code":0,"stdout":"hi\\n","stderr":""}`);
    });

    const out = await current.client.environments.exec("vm-1", {
      cmd: ["ls", "-l"],
      timeout_ms: 5000,
    });

    expect(method).toBe("POST");
    expect(path).toBe("/v1/environments/vm-1");
    expect(query).toBe("action=exec");
    expect(JSON.parse(body)).toEqual({ cmd: ["ls", "-l"], timeout_ms: 5000 });
    expect(out).toEqual({ exit_code: 0, stdout: "hi\n", stderr: "" });
  });

  it("exec returns a non-zero exit_code instead of throwing", async () => {
    current = await serve((req, res) => {
      // the command ran and failed: still a 200, not an api error.
      res.setHeader("Content-Type", "application/json");
      res.end(`{"exit_code":2,"stdout":"","stderr":"no such file\\n"}`);
    });

    const out = await current.client.environments.exec("vm-1", {
      cmd: ["cat", "/nope"],
    });

    expect(out.exit_code).toBe(2);
    expect(out.stderr).toBe("no such file\n");
    expect(out.stdout).toBe("");
  });

  it("exec posts a shell body for pipelines", async () => {
    let query: string | undefined;
    let body = "";
    current = await serve(async (req, res) => {
      query = queryOf(req);
      body = await readBody(req);
      res.setHeader("Content-Type", "application/json");
      res.end(`{"exit_code":0,"stdout":"3\\n","stderr":""}`);
    });

    const out = await current.client.environments.exec("vm-1", {
      shell: "ls | wc -l",
    });

    expect(query).toBe("action=exec");
    expect(JSON.parse(body)).toEqual({ shell: "ls | wc -l" });
    expect(out.stdout).toBe("3\n");
  });

  it("exec throws a FuseApiError when the vm is not running", async () => {
    current = await serve((req, res) => {
      res.statusCode = 409;
      res.setHeader("Content-Type", "application/json");
      res.end(`{"error":{"code":"conflict","message":"vm is draining"}}`);
    });

    let caught: unknown;
    try {
      await current.client.environments.exec("vm-1", { cmd: ["ls"] });
    } catch (err) {
      caught = err;
    }

    expect(isFuseApiError(caught)).toBe(true);
    expect(isConflict(caught)).toBe(true);
    expect((caught as FuseApiError).status).toBe(409);
  });

  it("exec rejects a body that is not exactly one of cmd or shell", async () => {
    let called = false;
    current = await serve((req, res) => {
      called = true;
      res.setHeader("Content-Type", "application/json");
      res.end(`{"exit_code":0,"stdout":"","stderr":""}`);
    });

    await expect(current.client.environments.exec("vm-1", {})).rejects.toThrow(
      "one of cmd or shell is required",
    );
    await expect(
      current.client.environments.exec("vm-1", { cmd: ["ls"], shell: "ls" }),
    ).rejects.toThrow("cmd and shell are mutually exclusive");

    expect(called).toBe(false);
  });

  it("list sends snake_case query and unwraps the envelope", async () => {
    let method: string | undefined;
    let path: string | undefined;
    let query: string | undefined;
    current = await serve((req, res) => {
      method = req.method;
      path = pathOf(req);
      query = queryOf(req);
      res.setHeader("Content-Type", "application/json");
      res.end(
        `{"environments":[{"id":"vm-1","state":"running","task_id":"task-1","url":"u"},` +
          `{"id":"vm-2","state":"draining","task_id":"task-1","url":"u"}]}`,
      );
    });

    const envs = await current.client.environments.list({ taskId: "task-1" });

    expect(method).toBe("GET");
    expect(path).toBe("/v1/environments");
    // list() auto-paginates (walks every page), so it always sends the max
    // page size alongside the caller's filters.
    expect(query).toBe("task_id=task-1&limit=200");
    expect(envs.map((e) => e.id)).toEqual(["vm-1", "vm-2"]);
  });

  it("listPage round-trips the next_cursor into the cursor query param", async () => {
    const seen: (string | undefined)[] = [];
    current = await serve((req, res) => {
      const q = queryOf(req);
      seen.push(q);
      res.setHeader("Content-Type", "application/json");
      if (!q.includes("cursor=")) {
        res.end(
          `{"environments":[{"id":"vm-1","state":"running","url":"u"}],"next_cursor":"YWJj"}`,
        );
      } else {
        res.end(`{"environments":[{"id":"vm-2","state":"running","url":"u"}]}`);
      }
    });

    const page1 = await current.client.environments.listPage({ limit: 1 });
    expect(page1.nextCursor).toBe("YWJj");
    expect(page1.environments.map((e) => e.id)).toEqual(["vm-1"]);

    const page2 = await current.client.environments.listPage({
      cursor: page1.nextCursor,
    });
    expect(page2.nextCursor).toBeUndefined();
    expect(page2.environments.map((e) => e.id)).toEqual(["vm-2"]);
    expect(seen).toEqual(["limit=1", "cursor=YWJj"]);
  });

  it("list auto-paginates across next_cursor pages", async () => {
    let calls = 0;
    current = await serve((req, res) => {
      calls++;
      const q = queryOf(req);
      res.setHeader("Content-Type", "application/json");
      if (!q.includes("cursor=")) {
        res.end(
          `{"environments":[{"id":"vm-1","state":"running","url":"u"}],"next_cursor":"YWJj"}`,
        );
      } else {
        res.end(`{"environments":[{"id":"vm-2","state":"running","url":"u"}]}`);
      }
    });

    const envs = await current.client.environments.list();
    expect(envs.map((e) => e.id)).toEqual(["vm-1", "vm-2"]);
    expect(calls).toBe(2);
  });

  it("drain posts action=drain and returns the updated environment", async () => {
    let method: string | undefined;
    let path: string | undefined;
    let query: string | undefined;
    current = await serve((req, res) => {
      method = req.method;
      path = pathOf(req);
      query = queryOf(req);
      res.setHeader("Content-Type", "application/json");
      res.end(`{"id":"vm-1","state":"draining","task_id":"task-1","url":"u"}`);
    });

    const env = await current.client.environments.drain("vm-1");

    expect(method).toBe("POST");
    expect(path).toBe("/v1/environments/vm-1");
    expect(query).toBe("action=drain");
    expect(env.state).toBe("draining");
  });

  it("rotateToken posts action=rotate-token and resolves on 204", async () => {
    let method: string | undefined;
    let path: string | undefined;
    let query: string | undefined;
    current = await serve((req, res) => {
      method = req.method;
      path = pathOf(req);
      query = queryOf(req);
      res.statusCode = 204;
      res.end();
    });

    await expect(
      current.client.environments.rotateToken("vm-1"),
    ).resolves.toBeUndefined();

    expect(method).toBe("POST");
    expect(path).toBe("/v1/environments/vm-1");
    expect(query).toBe("action=rotate-token");
  });

  it("destroy issues DELETE and resolves on 204", async () => {
    let method: string | undefined;
    let path: string | undefined;
    current = await serve((req, res) => {
      method = req.method;
      path = pathOf(req);
      res.statusCode = 204;
      res.end();
    });

    await current.client.environments.destroy("vm-1");

    expect(method).toBe("DELETE");
    expect(path).toBe("/v1/environments/vm-1");
  });
});
