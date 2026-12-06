import test from "node:test";
import assert from "node:assert/strict";
import { createServer } from "node:http";
import { createHash } from "node:crypto";
import { mkdtemp, writeFile, rm, readdir } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { applicationRequest } from "../src/client.mjs";

function isolatedStorage(t,root){
 const previous=process.env.DSH_FPL_STORAGE_CONFIG;
 process.env.DSH_FPL_STORAGE_CONFIG=join(root,"no-user-storage-config.json");
 t.after(()=>{if(previous===undefined)delete process.env.DSH_FPL_STORAGE_CONFIG;else process.env.DSH_FPL_STORAGE_CONFIG=previous});
}

test("large exports and JSON attachments use streaming Core resources and remove temporary files", async t => {
  const root = await mkdtemp(join(tmpdir(), "fpl-stream-export-"));
  isolatedStorage(t,root);
  const previous = process.env.DSH_FPL_TRANSFER_ROOT;
  process.env.DSH_FPL_TRANSFER_ROOT = join(root, "transfers");
  t.after(async () => { if (previous === undefined) delete process.env.DSH_FPL_TRANSFER_ROOT; else process.env.DSH_FPL_TRANSFER_ROOT = previous; await rm(root, { recursive: true, force: true }); });
  const data = Buffer.alloc(9 * 1024 * 1024, "x");
  const server = createServer((req, res) => {
    assert.equal(req.headers.authorization, "Bearer isolated-transfer-token");
    res.setHeader("Content-Type", req.url === "/json" ? "application/json" : "application/zip");
    res.setHeader("Content-Disposition", "attachment; filename=export.json");
    res.end(req.url === "/json" ? '{"test":true}' : data);
  });
  await new Promise(resolve => server.listen(0, "127.0.0.1", resolve));
  t.after(() => new Promise(resolve => server.close(resolve)));
  const endpoint = new URL("http://127.0.0.1:" + server.address().port), credentialFile = join(root, "plugin.json");
  await writeFile(credentialFile, JSON.stringify({ endpoint: endpoint.origin, token: "isolated-transfer-token" }), { mode: 0o600 });
  let total = 0;
  const ctx = { dshCore: {
    async importResourceStream(source, metadata, signal) {
      const hash = createHash("sha256"); let size = 0;
      for await (const chunk of source) { signal.throwIfAborted(); assert.ok(chunk.length <= 256 * 1024); size += chunk.length; hash.update(chunk); }
      assert.equal(size, metadata.byte_size); assert.equal(hash.digest("hex"), metadata.sha256); total += size;
      return { id: "resource-" + size, ...metadata };
    },
    importResource() { assert.fail("Large export used the whole-file compatibility API"); },
  } };
  for (const path of ["/large", "/json"]) {
    const value = await applicationRequest(ctx, { credentialFile }, endpoint, "presentation-workshop", { method: "GET", path }, {}, { signal: new AbortController().signal });
    assert.ok(value.resource.id);
    assert.deepEqual(await readdir(process.env.DSH_FPL_TRANSFER_ROOT), []);
  }
  assert.ok(total > 9 * 1024 * 1024);
});

test("resource digest mismatch prevents upload and cleans its private spool", async t => {
  const root = await mkdtemp(join(tmpdir(), "fpl-stream-upload-")), previous = process.env.DSH_FPL_TRANSFER_ROOT;
  isolatedStorage(t,root);
  process.env.DSH_FPL_TRANSFER_ROOT = join(root, "transfers");
  t.after(async () => { if (previous === undefined) delete process.env.DSH_FPL_TRANSFER_ROOT; else process.env.DSH_FPL_TRANSFER_ROOT = previous; await rm(root, { recursive: true, force: true }); });
  const credentialFile = join(root, "plugin.json"), endpoint = new URL("http://127.0.0.1:19399");
  await writeFile(credentialFile, JSON.stringify({ endpoint: endpoint.origin, token: "isolated-transfer-token" }), { mode: 0o600 });
  const ctx = { dshCore: { async resourceChunk(id, offset, signal) {
    assert.equal(id, "private-resource"); assert.ok(signal);
    return { offset, next_offset: 1, byte_size: 1, eof: true, sha256: "0".repeat(64), data_base64: "eA==", name: "sample.bin", mime_type: "application/octet-stream" };
  } } };
  await assert.rejects(() => applicationRequest(ctx, { credentialFile }, endpoint, "presentation-workshop", { method: "POST", path: "/upload" },
    { files: { upload: "private-resource" } }, { signal: new AbortController().signal }), error => error.code === "FPL_RESOURCE_DIGEST");
  assert.deepEqual(await readdir(process.env.DSH_FPL_TRANSFER_ROOT), []);
});
