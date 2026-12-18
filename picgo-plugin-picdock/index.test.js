"use strict";
const { test } = require("node:test");
const assert = require("node:assert/strict");
const plugin = require("./index");

function context(settings, response) {
  let uploader;
  const ctx = {
    output: [{ fileName: "photo.png", buffer: Buffer.from("image") }],
    getConfig: () => settings,
    helper: {
      uploader: {
        register(name, value) {
          assert.equal(name, "picdock");
          uploader = value;
        },
      },
    },
    async request(options) {
      assert.equal(options.url, "https://img.example.com/api/upload");
      assert.equal(options.headers.Authorization, "Bearer secret");
      assert.equal(options.formData.file.options.filename, "photo.png");
      assert.equal(options.formData.storage_id, "storage-id");
      return JSON.stringify(response);
    },
  };
  plugin(ctx).register();
  return { ctx, uploader };
}

test("uploads using the PicGo request API and replaces buffer with URL", async () => {
  const { ctx, uploader } = context(
    {
      serverUrl: "https://img.example.com",
      token: "secret",
      storageId: "storage-id",
    },
    {
      success: true,
      data: { id: "image-id", url: "https://img.example.com/i/image.png" },
    },
  );
  await uploader.handle(ctx);
  assert.equal(ctx.output[0].imgUrl, "https://img.example.com/i/image.png");
  assert.equal(ctx.output[0].buffer, undefined);
  assert.equal(ctx.output[0].picdockId, "image-id");
});

test("preserves the image when upload fails", async () => {
  const { ctx, uploader } = context(
    {
      serverUrl: "https://img.example.com",
      token: "secret",
      storageId: "storage-id",
    },
    { success: false, error: { message: "Rejected" } },
  );
  await assert.rejects(uploader.handle(ctx), /Rejected/);
  assert.ok(ctx.output[0].buffer);
});

test("validates origin and configuration", async () => {
  for (const settings of [
    {},
    { serverUrl: "file:///etc/passwd", token: "secret" },
    { serverUrl: "https://host/path", token: "secret" },
  ]) {
    const { ctx, uploader } = context(settings, {});
    await assert.rejects(uploader.handle(ctx));
  }
});
