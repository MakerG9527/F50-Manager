// Explicit hardware test. Only use against an isolated temporary F50 Manager.
import { randomBytes, createHash } from "node:crypto";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { request } from "node:http";
import { setTimeout as pause } from "node:timers/promises";
const hash = (b) => createHash("sha256").update(b).digest("hex");
const dir = "verify-" + randomBytes(5).toString("hex");
let cookie = "";
async function api(op, params = {}, body, expected = 200) {
  const response = await fetch(
    "http://127.0.0.1:18094/api/" + op + "?" + new URLSearchParams(params),
    {
      method: "POST",
      headers: { "X-F50": "1", cookie },
      body,
      redirect: "error",
      signal: AbortSignal.timeout(170000),
    },
  );
  if (response.status !== expected)
    throw Error(op + " HTTP " + response.status);
  if (op === "login") cookie = response.headers.get("set-cookie").split(";")[0];
  if (op === "download") return Buffer.from(await response.arrayBuffer());
  if (expected === 200) return response.json();
}
// Wait for Go to start reading before breaking a connection. This covers
// tmpfs staging only and never interrupts an in-flight MTP write.
function probe(path, mode) {
  return new Promise((resolve, reject) => {
    const name = mode + ".bin";
    const start = performance.now();
    let reading = false,
      aborted = false,
      timer;
    const req = request(
      "http://127.0.0.1:18094/api/upload?" +
        new URLSearchParams({ path, name }),
      {
        method: "POST",
        agent: false,
        headers: {
          cookie,
          "X-F50": "1",
          Expect: "100-continue",
          "Content-Length": (mode === "oversize" ? 17 : 16) * 1024 * 1024,
        },
        signal: AbortSignal.timeout(115000),
      },
    );
    req.on("continue", () => {
      reading = true;
      if (mode === "oversize")
        return req.destroy(Error("unexpected body read"));
      req.write(randomBytes(512 * 1024), () => {
        if (mode === "abort")
          timer = setTimeout(() => {
            aborted = true;
            req.destroy();
          }, 3500);
      });
    });
    req.on("response", (res) => {
      res.resume();
      const elapsed = Math.round(performance.now() - start);
      console.log(mode, res.statusCode, elapsed, "ms");
      if (mode === "oversize" && res.statusCode === 413 && !reading)
        return resolve();
      if (
        mode === "timeout" &&
        reading &&
        elapsed >= 89000 &&
        [400, 408].includes(res.statusCode)
      )
        return resolve();
      reject(Error("unexpected " + mode + " response"));
    });
    req.on("error", (e) => {
      if (aborted && e.code === "ECONNRESET") return resolve();
      reject(e);
    });
    req.on("close", () => {
      clearTimeout(timer);
      if (aborted) resolve();
    });
    req.flushHeaders();
  });
}
async function recovery(path, stall) {
  const list = async () => (await api("list", { path })).items;
  for (const mode of ["oversize", "abort", ...(stall ? ["timeout"] : [])]) {
    console.log("starting", mode);
    await probe(path, mode);
    assert.equal((await list()).length, 0);
    console.log("PASS", mode, "no remote residue");
    // Leave a gap for one-second tmpfs sampling between probes.
    await pause(2200);
  }
  const name = "恢复 check.bin";
  const bytes = randomBytes(65536);
  await api("upload", { path, name }, bytes, 204);
  await api("upload", { path, name }, Buffer.from("duplicate"), 409);
  await api(
    "upload",
    { path, name: name.toUpperCase() },
    Buffer.from("case collision"),
    409,
  );
  const items = await list();
  assert.equal(items.length, 1);
  const [f] = items;
  assert.equal(f.Name, name);
  assert.equal(f.Size, bytes.length);
  const copy = await api("download", { path, name, version: f.Version });
  assert.equal(hash(copy), hash(bytes));
  console.log("PASS duplicate 409, case 409, recovery SHA256", hash(copy));
}
const stability = process.argv[2] === "--recovery-test";
assert(stability || process.argv[2] === "--write-test-files");
await api("login", {}, readFileSync(0, "utf8").trim(), 204);
try {
  const s = await api("status");
  assert(
    s.online && !s.mock && !s.readonly && !s.deletion && s.limit === 16777216,
  );
  const volumes = s.device.Volumes;
  assert.equal(volumes.length, 2);
  console.log("Run", dir, "port", s.device.Port);
  for (const v of volumes) {
    assert(v.Free > 2 ** 30 + 2 * s.limit);
    console.log(v.Root, v.Label, "free", v.Free);
    const base = v.Root + "/F50-Manager";
    const root = await api("list", { path: v.Root });
    if (!root.items.some((i) => i.Dir && i.Name === "F50-Manager"))
      await api("mkdir", { path: v.Root, name: "F50-Manager" }, undefined, 204);
    await api("mkdir", { path: base, name: dir }, undefined, 204);
    const path = base + "/" + dir;
    assert.equal((await api("list", { path })).items.length, 0);
    if (stability) {
      await recovery(path, v === volumes[0]);
      continue;
    }
    for (const size of [1, 16]) {
      const name = size === 1 ? "sample-1.bin" : "sample 16.bin";
      const bytes = randomBytes(size * 1024 * 1024);
      const sha = hash(bytes);
      console.log("source", name, sha);
      const start = performance.now();
      await api("upload", { path, name }, bytes, 204);
      const upload = performance.now() - start;
      const entries = (await api("list", { path })).items.filter(
        (i) => i.Name === name,
      );
      assert.equal(entries.length, 1);
      const file = entries[0];
      assert.equal(file.Size, bytes.length);
      const t = performance.now();
      const copy = await api("download", { path, name, version: file.Version });
      const download = performance.now() - t;
      assert.equal(copy.length, bytes.length);
      assert.equal(hash(copy), sha);
      console.log(
        "PASS",
        name,
        copy.length,
        hash(copy),
        "upload ms",
        Math.round(upload),
        "download ms",
        Math.round(download),
      );
    }
  }
  console.log("metrics", await api("metrics"));
} finally {
  await api("logout", {}, undefined, 204);
}
