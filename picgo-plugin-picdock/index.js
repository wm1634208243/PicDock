"use strict";

module.exports = (ctx) => {
  const config = () => {
    const saved = ctx.getConfig("picBed.picdock") || {};
    return [
      {
        name: "serverUrl",
        type: "input",
        alias: "Server URL / 服务器地址",
        default: saved.serverUrl || "",
        required: true,
      },
      {
        name: "token",
        type: "password",
        alias: "Upload token / 上传凭证",
        default: saved.token || "",
        required: true,
      },
      {
        name: "storageId",
        type: "input",
        alias: "Storage ID / 存储 ID（可选）",
        default: saved.storageId || "",
        required: false,
      },
    ];
  };

  const handle = async (context) => {
    const settings = context.getConfig("picBed.picdock") || {};
    if (!settings.serverUrl || !settings.token)
      throw new Error(
        "Configure the picDock server URL and upload token first.",
      );
    const server = new URL(settings.serverUrl);
    if (
      !["https:", "http:"].includes(server.protocol) ||
      server.username ||
      server.password ||
      server.search ||
      server.hash ||
      server.pathname !== "/"
    ) {
      throw new Error(
        "Server URL must be an HTTP(S) origin, for example https://img.example.com",
      );
    }
    for (const image of context.output) {
      const buffer =
        image.buffer ||
        (image.base64Image ? Buffer.from(image.base64Image, "base64") : null);
      if (!buffer || !image.fileName)
        throw new Error("PicGo image buffer or filename is missing.");
      const formData = {
        file: { value: buffer, options: { filename: image.fileName } },
      };
      if (settings.storageId) formData.storage_id = settings.storageId;
      const response = await context.request({
        method: "POST",
        url: server.origin + "/api/upload",
        headers: { Authorization: "Bearer " + settings.token },
        formData,
        timeout: 150000,
      });
      const result =
        typeof response === "string" ? JSON.parse(response) : response;
      if (!result.success || !result.data?.url)
        throw new Error(result.error?.message || "picDock upload failed.");
      const imageUrl = new URL(result.data.url);
      if (!["https:", "http:"].includes(imageUrl.protocol))
        throw new Error("picDock returned an invalid image URL.");
      image.imgUrl = imageUrl.href;
      image.picdockId = result.data.id;
      delete image.buffer;
      delete image.base64Image;
    }
    return context;
  };

  return {
    register() {
      ctx.helper.uploader.register("picdock", {
        name: "picDock",
        handle,
        config,
      });
    },
  };
};
