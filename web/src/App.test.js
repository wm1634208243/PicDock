import { flushPromises, mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, test, vi } from "vitest";
import App from "./App.vue";

function jsonResponse(status, body) {
  return {
    ok: status >= 200 && status < 300,
    status,
    json: async () => body,
  };
}

function success(data, status = 200) {
  return jsonResponse(status, { success: true, data });
}

function failure(status, code, message) {
  return jsonResponse(status, { success: false, error: { code, message } });
}

const sampleStorage = {
  id: "870dbafd-6f43-4f22-9b4d-ff4117e1f482",
  name: "Local",
  kind: "local",
  is_default: true,
  image_count: 1,
  trash_count: 0,
  total_bytes: 1024,
  trash_bytes: 0,
  config: {},
};

const sampleAlbum = {
  id: "11111111-1111-4111-8111-111111111111",
  name: "博客配图",
  image_count: 1,
  created_at: "2026-12-18T08:00:00Z",
};

const sampleImage = {
  id: "33992331-dc45-4b01-9c85-fb38b4bf4ef0",
  filename: "photo.png",
  alt: "封面图",
  tags: ["封面"],
  album_id: sampleAlbum.id,
  album_name: sampleAlbum.name,
  url: "http://localhost/i/33992331-dc45-4b01-9c85-fb38b4bf4ef0.png",
  thumbnail_url: "/t/33992331-dc45-4b01-9c85-fb38b4bf4ef0.png",
  markdown: "![封面图](http://localhost/i/33992331-dc45-4b01-9c85-fb38b4bf4ef0.png)",
  html: '<img src="http://localhost/i/33992331-dc45-4b01-9c85-fb38b4bf4ef0.png" alt="封面图" />',
  bbcode: "[img]http://localhost/i/33992331-dc45-4b01-9c85-fb38b4bf4ef0.png[/img]",
  width: 800,
  height: 600,
  size: 1024,
  extension: "png",
  sha256: "abc123",
  storage_name: "Local",
  created_at: "2026-12-18T08:00:00Z",
};

function mockApi(handlers) {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (url, options = {}) => {
      const path = String(url).replace(/^.*\/api\//, "");
      const body =
        options.body && !(options.body instanceof FormData)
          ? JSON.parse(options.body)
          : {};
      const handler = handlers[path];
      if (!handler) throw new Error("unhandled " + path);
      return handler(body, options);
    }),
  );
}

function signedInHandlers(overrides = {}) {
  return {
    session: () =>
      success({
        username: "boss",
        public_url: "http://localhost",
        max_upload_mb: 20,
        version: "1.2.0",
        role: "admin",
        permissions: ["images", "upload", "storage", "tokens", "users", "settings"],
      }),
    "images/list": (body) =>
      body.trashed
        ? success({ items: [], total: 0 })
        : success({ items: [sampleImage], total: 1 }),
    "storages/list": () => success([sampleStorage]),
    "albums/list": () => success([sampleAlbum]),
    "tokens/list": () => success([]),
    "users/list": () => success([]),
    "skins/list": () => success([]),
    settings: () =>
      success({
        trash_retention_days: 30,
        dedupe_mode: "off",
        hotlink_allowlist: "",
        custom_copy_template: "![{alt}]({url})",
      }),
    "system/info": () =>
      success({
        version: "1.2.0",
        public_url: "http://localhost",
        max_upload_mb: 20,
        active_images: 1,
        active_bytes: 1024,
        trash_images: 0,
        trash_bytes: 0,
        storage_count: 1,
        token_count: 0,
        album_count: 1,
        disk_total_bytes: 100000,
        disk_free_bytes: 80000,
        last_cleanup_at: null,
      }),
    ...overrides,
  };
}

async function mountApp() {
  const wrapper = mount(App, { attachTo: document.body });
  await flushPromises();
  return wrapper;
}

function navButton(wrapper, label) {
  const btn = wrapper
    .findAll(".sidebar .nav-item")
    .find((item) => item.text().includes(label));
  if (!btn) throw new Error("nav button not found: " + label);
  return btn;
}

describe("PicDock admin UI", () => {
  beforeEach(() => {
    document.body.innerHTML = "";
    window.localStorage.clear();
    document.documentElement.removeAttribute("data-theme");
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  test("shows login screen when unauthenticated and supports all five skins plus system mode", async () => {
    mockApi({
      session: () => failure(401, "unauthorized", "请先登录"),
    });
    const wrapper = await mountApp();
    expect(wrapper.text()).toContain("登录 PicDock");
    const radios = wrapper.findAll("[aria-label='界面皮肤'] button[role='radio']");
    expect(radios.map((r) => r.text())).toEqual([
      "杂志",
      "晴岚",
      "玄夜",
      "靛序",
      "胶片",
      "跟随系统",
    ]);
    await radios[1].trigger("click");
    expect(document.documentElement.dataset.theme).toBe("soft");
    expect(window.localStorage.getItem("picdock-theme")).toBe("soft");
    expect(window.localStorage.getItem("picdock-admin-theme")).toBe("soft");
    await radios[3].trigger("click");
    expect(document.documentElement.dataset.theme).toBe("dense");
    await radios[4].trigger("click");
    expect(document.documentElement.dataset.theme).toBe("photo");
    wrapper.unmount();
  });

  test("signs in, shows real username, and toggles grid/table views", async () => {
    let authenticated = false;
    mockApi(
      signedInHandlers({
        session: () =>
          authenticated
            ? success({
                username: "boss",
                public_url: "http://localhost",
                max_upload_mb: 20,
                version: "1.2.0",
                role: "admin",
                permissions: ["images", "upload", "storage", "tokens", "users", "settings"],
              })
            : failure(401, "unauthorized", "请先登录"),
        login: (body) => {
          expect(body).toEqual({ username: "boss", password: "secret-password" });
          authenticated = true;
          return success({ username: "boss" });
        },
      }),
    );
    const wrapper = await mountApp();
    await wrapper.get("input[autocomplete='username']").setValue("boss");
    await wrapper.get("input[autocomplete='current-password']").setValue("secret-password");
    await wrapper.get("form").trigger("submit");
    await flushPromises();

    expect(wrapper.text()).toContain("boss");
    expect(wrapper.text()).toContain("photo.png");
    expect(wrapper.find(".image-grid").exists()).toBe(true);

    await wrapper.get("button[aria-label='列表视图']").trigger("click");
    expect(wrapper.find("table.data-table").exists()).toBe(true);
    expect(window.localStorage.getItem("picdock-view-mode")).toBe("table");

    await wrapper.get("button[aria-label='网格视图']").trigger("click");
    expect(wrapper.find(".image-grid").exists()).toBe(true);
    wrapper.unmount();
  });

  test("opens image detail modal with copy formats, lightbox controls, and labeled delete action", async () => {
    mockApi(signedInHandlers());
    const wrapper = await mountApp();
    await wrapper.get("button[aria-label='查看 photo.png']").trigger("click");
    const modal = wrapper.get("[aria-label='图片详情']");
    expect(modal.text()).toContain("Markdown");
    expect(modal.text()).toContain("HTML");
    expect(modal.text()).toContain("BBCode");
    expect(modal.text()).toContain("复制图片");
    expect(modal.text()).toContain("下载原图");
    expect(modal.text()).toContain("移入回收站");

    // Lightbox zoom, fit vs 1:1 readout, rotate, background switcher, and panel collapse
    expect(modal.get("button[aria-label='切换适应窗口或原始像素']").text()).toBe("适应");
    await modal.get("button[aria-label='放大']").trigger("click");
    expect(modal.get("button[aria-label='切换适应窗口或原始像素']").text()).toBe("125%");
    await modal.get("button[aria-label='切换适应窗口或原始像素']").trigger("click");
    expect(modal.get("button[aria-label='切换适应窗口或原始像素']").text()).toBe("适应");
    await modal.get("button[aria-label='适应窗口或 1:1']").trigger("click");
    expect(modal.get("button[aria-label='切换适应窗口或原始像素']").text()).toBe("100%");
    await modal.get("button[aria-label='切换适应窗口或原始像素']").trigger("click");
    expect(modal.get("button[aria-label='切换适应窗口或原始像素']").text()).toBe("适应");
    await modal.get("button[aria-label='顺时针旋转 90 度']").trigger("click");
    expect(modal.get(".stage-media-wrap").attributes("style")).toContain("rotate(90deg)");
    await modal.get("button[aria-label='放大']").trigger("click");
    expect(modal.get("button[aria-label='切换适应窗口或原始像素']").text()).toBe("125%");

    // Delta-proportional wheel zoom sensitivity, measured against 1:1 pixels
    const stageEl = modal.get(".detail-stage");
    await modal.get("button[aria-label='切换适应窗口或原始像素']").trigger("click");
    expect(modal.get("button[aria-label='切换适应窗口或原始像素']").text()).toBe("适应");
    await modal.get("button[aria-label='适应窗口或 1:1']").trigger("click");
    expect(modal.get("button[aria-label='切换适应窗口或原始像素']").text()).toBe("100%");
    await stageEl.trigger("wheel", { deltaY: -10, deltaMode: 0 });
    expect(modal.get("button[aria-label='切换适应窗口或原始像素']").text()).toBe("101%");
    await stageEl.trigger("wheel", { deltaY: 10, deltaMode: 0 });
    expect(modal.get("button[aria-label='切换适应窗口或原始像素']").text()).toBe("100%");
    await stageEl.trigger("wheel", { deltaY: -100, deltaMode: 0 });
    expect(modal.get("button[aria-label='切换适应窗口或原始像素']").text()).toBe("111%");
    await modal.get("button[aria-label='切换适应窗口或原始像素']").trigger("click");
    expect(modal.get("button[aria-label='切换适应窗口或原始像素']").text()).toBe("适应");

    // Background switcher cycles dark -> light -> checker; checker sits on the image wrap
    const stage = modal.get(".detail-stage");
    expect(stage.classes()).toContain("stage-bg-dark");
    await modal.get("button[aria-label='切换背景：当前深色背景']").trigger("click");
    expect(stage.classes()).toContain("stage-bg-light");
    await modal.get("button[aria-label='切换背景：当前浅色背景']").trigger("click");
    expect(modal.get(".stage-media-wrap").classes()).toContain("checkerboard");

    // Collapsible info panel lives in the header, not the stage toolbar
    await modal.get(".modal-head button[aria-label='收起信息栏']").trigger("click");
    expect(modal.get(".detail-layout").classes()).toContain("panel-hidden");
    await modal.get(".modal-head button[aria-label='展开信息栏']").trigger("click");
    expect(modal.get(".detail-layout").classes()).not.toContain("panel-hidden");

    await wrapper.get("button[aria-label='关闭图片详情']").trigger("click");
    expect(wrapper.find("[aria-label='图片详情']").exists()).toBe(false);
    wrapper.unmount();
  });

  test("navigates all views cleanly using semantic navigation labels", async () => {
    mockApi(signedInHandlers());
    const wrapper = await mountApp();

    await navButton(wrapper, "相册管理").trigger("click");
    await flushPromises();
    expect(wrapper.text()).toContain("博客配图");

    await navButton(wrapper, "回收站").trigger("click");
    await flushPromises();
    expect(wrapper.text()).toContain("回收站是空的");

    await navButton(wrapper, "存储空间").trigger("click");
    await flushPromises();
    expect(wrapper.text()).toContain(sampleStorage.id);

    await navButton(wrapper, "上传凭证").trigger("click");
    await flushPromises();
    expect(wrapper.text()).toContain("创建第一个凭证");

    await navButton(wrapper, "接入指南").trigger("click");
    await flushPromises();
    expect(wrapper.text()).toContain("http://localhost/api/upload");

    await navButton(wrapper, "系统设置").trigger("click");
    await flushPromises();
    expect(wrapper.text()).toContain("服务端策略");
    expect(wrapper.text()).toContain("boss");
    wrapper.unmount();
  });

  test("changes password from Settings and validates byte length", async () => {
    const calls = [];
    mockApi(
      signedInHandlers({
        password: (body) => {
          calls.push(body);
          return success({ changed: true });
        },
      }),
    );
    const wrapper = await mountApp();
    await navButton(wrapper, "系统设置").trigger("click");
    await flushPromises();
    const pwdBtn = wrapper.findAll("button").find((b) => b.text().includes("修改密码"));
    await pwdBtn.trigger("click");
    const inputs = wrapper.findAll("[aria-label='修改密码'] input");
    await inputs[0].setValue("old-password-123");
    await inputs[1].setValue("new-password-456");
    await inputs[2].setValue("new-password-456");
    await wrapper.get("[aria-label='修改密码'] form").trigger("submit");
    await flushPromises();
    expect(calls).toEqual([
      {
        current_password: "old-password-123",
        new_password: "new-password-456",
      },
    ]);
    expect(wrapper.text()).toContain("密码已更新");
    wrapper.unmount();
  });

  test("keeps session on wrong current password", async () => {
    mockApi(
      signedInHandlers({
        password: () => failure(401, "invalid_credentials", "当前密码错误"),
      }),
    );
    const wrapper = await mountApp();
    await navButton(wrapper, "系统设置").trigger("click");
    await flushPromises();
    const pwdBtn = wrapper.findAll("button").find((b) => b.text().includes("修改密码"));
    await pwdBtn.trigger("click");
    const inputs = wrapper.findAll("[aria-label='修改密码'] input");
    await inputs[0].setValue("wrong-pass");
    await inputs[1].setValue("new-password-456");
    await inputs[2].setValue("new-password-456");
    await wrapper.get("[aria-label='修改密码'] form").trigger("submit");
    await flushPromises();
    expect(wrapper.text()).toContain("当前密码错误");
    expect(wrapper.text()).toContain("系统设置");
    wrapper.unmount();
  });

  test("adjusts grid size and fit mode in localStorage", async () => {
    mockApi(signedInHandlers());
    const wrapper = await mountApp();
    const slider = wrapper.get("input[aria-label='缩略图大小']");
    await slider.setValue("160");
    expect(window.localStorage.getItem("picdock-grid-size")).toBe("160");
    expect(wrapper.get(".image-grid").attributes("data-compact")).toBe("true");
    const fitBtn = wrapper.findAll("button").find((b) => b.text() === "裁剪");
    await fitBtn.trigger("click");
    expect(window.localStorage.getItem("picdock-grid-fit")).toBe("contain");
    expect(wrapper.get(".image-grid").attributes("data-fit")).toBe("contain");
    wrapper.unmount();
  });

  test("opens top-right skin popover and updates skin, view, size, and fit", async () => {
    mockApi(signedInHandlers());
    const wrapper = await mountApp();
    await wrapper.get("button[aria-label='皮肤与外观设置']").trigger("click");
    const popover = wrapper.get("[aria-label='皮肤与外观']");
    const radios = popover.findAll("[aria-label='快捷皮肤选择'] button[role='radio']");
    expect(radios.length).toBe(6);
    await radios[3].trigger("click");
    expect(document.documentElement.dataset.theme).toBe("dense");
    await popover.get("input[aria-label='快捷缩略图大小']").setValue("260");
    expect(window.localStorage.getItem("picdock-grid-size")).toBe("260");
    await popover.findAll("[aria-label='快捷填充方式'] button")[1].trigger("click");
    expect(window.localStorage.getItem("picdock-grid-fit")).toBe("contain");
    await popover.findAll("[aria-label='快捷视图切换'] button")[1].trigger("click");
    expect(window.localStorage.getItem("picdock-view-mode")).toBe("table");
    window.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape" }));
    await flushPromises();
    expect(wrapper.find("[aria-label='皮肤与外观']").exists()).toBe(false);
    wrapper.unmount();
  });

  test("displays installed custom skins and imports a JSON skin pack", async () => {
    const installed = [
      {
        id: "sea-salt",
        name: "海盐蓝",
        description: "蓝白",
        mode: "light",
        variables: { "--bg": "#eff6ff", "--accent": "#0284c7" },
      },
    ];
    mockApi(
      signedInHandlers({
        "skins/list": () => success(installed),
        "skins/save": (body) => {
          installed.push({ ...body, id: body.id || "my-pack" });
          return success({ ...body, id: body.id || "my-pack" });
        },
      }),
    );
    const wrapper = await mountApp();
    await wrapper.get("button[aria-label='皮肤与外观设置']").trigger("click");
    const popover = wrapper.get("[aria-label='皮肤与外观']");
    expect(popover.text()).toContain("海盐蓝");
    await popover.findAll("button").find((b) => b.text().includes("自定义 / 导入皮肤")).trigger("click");
    const studio = wrapper.get("[aria-label='自定义皮肤工坊']");
    await studio.findAll("button[role='tab']")[1].trigger("click");
    await studio.get("textarea").setValue(
      JSON.stringify({
        id: "my-pack",
        name: "我的皮肤包",
        mode: "dark",
        variables: { "--bg": "#0a0a0a", "--accent": "#22d3ee" },
      }),
    );
    await studio.findAll("button").find((b) => b.text().includes("安装并启用皮肤包")).trigger("click");
    await flushPromises();
    expect(document.documentElement.getAttribute("data-skin-custom")).toBe("my-pack");
    expect(window.localStorage.getItem("picdock-theme")).toBe("my-pack");
    wrapper.unmount();
  });

  test("applies layout, font, density, surface_style, and config_schema options for custom themes", async () => {
    const installed = [
      {
        id: "aurora-glass",
        name: "极光毛玻璃",
        description: "自定义风格主题",
        author: "Tester",
        version: "2.0.0",
        mode: "light",
        layout: "topbar",
        density: "spacious",
        font: "serif",
        surface_style: "glass",
        gallery_layout: "mosaic",
        nav_style: "floating",
        control_shape: "pill",
        variables: { "--bg": "#f1f5f9", "--accent": "#6366f1" },
        config_schema: [
          {
            key: "card_radius",
            label: "卡片圆角",
            type: "range",
            css_var: "--radius",
            unit: "px",
            min: 0,
            max: 24,
            default: 16,
          },
        ],
        config_values: { card_radius: 16 },
        has_assets: true,
      },
    ];
    mockApi(signedInHandlers({ "skins/list": () => success(installed) }));
    const wrapper = await mountApp();

    // Built-in quick layout toggle inside top-right SkinPopover.
    await wrapper.get("button[aria-label='皮肤与外观设置']").trigger("click");
    const popover = wrapper.get("[aria-label='皮肤与外观']");
    await popover.findAll("[aria-label='快捷导航布局'] button")[1].trigger("click");
    expect(document.documentElement.getAttribute("data-layout")).toBe("topbar");
    expect(window.localStorage.getItem("picdock-layout")).toBe("topbar");

    // Navigate to Settings and verify rich theme card + config button.
    await navButton(wrapper, "系统设置").trigger("click");
    await flushPromises();
    expect(wrapper.text()).toContain("极光毛玻璃");
    expect(wrapper.text()).toContain("v2.0.0");
    expect(wrapper.text()).toContain("Tester");
    expect(wrapper.text()).toContain("毛玻璃");
    expect(wrapper.text()).toContain("拼图墙");
    expect(wrapper.text()).toContain("悬浮");
    expect(wrapper.text()).toContain("胶囊");

    // Enable the theme and check all structured data-* attributes.
    const enableBtn = wrapper
      .findAll(".theme-pack-card button")
      .find((b) => b.text().trim() === "启用");
    await enableBtn.trigger("click");
    expect(document.documentElement.getAttribute("data-layout")).toBe("topbar");
    expect(document.documentElement.getAttribute("data-density")).toBe("spacious");
    expect(document.documentElement.getAttribute("data-font")).toBe("serif");
    expect(document.documentElement.getAttribute("data-surface")).toBe("glass");
    expect(document.documentElement.getAttribute("data-gallery-layout")).toBe("mosaic");
    expect(document.documentElement.getAttribute("data-nav-style")).toBe("floating");
    expect(document.documentElement.getAttribute("data-control-shape")).toBe("pill");
    expect(document.documentElement.getAttribute("data-cfg-card_radius")).toBe("16");

    // Open dynamic config tab.
    await wrapper.get("button[aria-label='配置主题 极光毛玻璃']").trigger("click");
    const studio = wrapper.get("[aria-label='自定义皮肤工坊']");
    expect(studio.text()).toContain("主题选项");
    expect(studio.text()).toContain("卡片圆角");

    // Non-blocking drawer supports left/right dock switching and collapse-to-peek.
    expect(wrapper.find(".modal-backdrop").exists()).toBe(false);
    await wrapper.get("button[aria-label='停靠到左侧']").trigger("click");
    expect(wrapper.get(".skin-drawer-layer").classes()).toContain("dock-left");
    await wrapper.get("button[aria-label='收起预览整页']").trigger("click");
    expect(wrapper.find(".skin-drawer").exists()).toBe(false);
    await wrapper.get("button[aria-label='展开皮肤工坊']").trigger("click");
    expect(wrapper.find(".skin-drawer").exists()).toBe(true);
    wrapper.unmount();
  });

  test("applies quick structural overrides from SkinPopover to both built-in and custom skins", async () => {
    const installed = [
      {
        id: "aurora-quick",
        name: "极光快切",
        mode: "light",
        layout: "topbar",
        gallery_layout: "mosaic",
        nav_style: "floating",
        control_shape: "pill",
        variables: { "--bg": "#f1f5f9", "--accent": "#6366f1" },
      },
    ];
    mockApi(signedInHandlers({ "skins/list": () => success(installed) }));
    const wrapper = await mountApp();

    await wrapper.get("button[aria-label='皮肤与外观设置']").trigger("click");
    const popover = wrapper.get("[aria-label='皮肤与外观']");

    // Toggle sidebar <-> topbar directly on built-in soft (default sidebar)
    expect(document.documentElement.getAttribute("data-layout")).toBe("sidebar");
    await popover.findAll("[aria-label='快捷导航布局'] button")[1].trigger("click");
    expect(document.documentElement.getAttribute("data-layout")).toBe("topbar");
    expect(document.documentElement.getAttribute("data-nav-override")).toBe("true");
    await popover.findAll("[aria-label='快捷导航布局'] button")[0].trigger("click");
    expect(document.documentElement.getAttribute("data-layout")).toBe("sidebar");
    expect(document.documentElement.getAttribute("data-nav-override")).toBeNull();

    // Apply overrides on built-in skin (magazine)
    await popover.get("select[aria-label='快捷图库结构']").setValue("mosaic");
    await popover.get("select[aria-label='快捷导航形态']").setValue("slim");
    await popover.get("select[aria-label='快捷控件形态']").setValue("pill");
    expect(document.documentElement.getAttribute("data-gallery-layout")).toBe("mosaic");
    expect(document.documentElement.getAttribute("data-gallery-override")).toBe("true");
    expect(document.documentElement.getAttribute("data-nav-style")).toBe("slim");
    expect(document.documentElement.getAttribute("data-nav-override")).toBe("true");
    expect(document.documentElement.getAttribute("data-layout")).toBe("sidebar");
    expect(document.documentElement.getAttribute("data-control-shape")).toBe("pill");
    expect(document.documentElement.getAttribute("data-shape-override")).toBe("true");
    expect(window.localStorage.getItem("picdock-gallery-layout")).toBe("mosaic");

    // Editorial auto-switches to topbar; clicking sidebar clears editorial override
    await popover.get("select[aria-label='快捷导航形态']").setValue("editorial");
    expect(document.documentElement.getAttribute("data-layout")).toBe("topbar");
    await popover.findAll("[aria-label='快捷导航布局'] button")[0].trigger("click");
    expect(document.documentElement.getAttribute("data-layout")).toBe("sidebar");
    expect(document.documentElement.getAttribute("data-nav-style")).toBeNull();

    // Switch to custom skin: previous skin's sticky overrides are cleared automatically
    await popover.findAll("button").find((b) => b.text().includes("极光快切")).trigger("click");
    expect(document.documentElement.getAttribute("data-skin-custom")).toBe("aurora-quick");
    expect(document.documentElement.getAttribute("data-gallery-override")).toBeNull();
    expect(document.documentElement.getAttribute("data-nav-override")).toBeNull();
    expect(document.documentElement.getAttribute("data-shape-override")).toBeNull();
    expect(document.documentElement.getAttribute("data-gallery-layout")).toBe("mosaic");
    await popover.get("select[aria-label='快捷图库结构']").setValue("rows");
    expect(document.documentElement.getAttribute("data-gallery-layout")).toBe("rows");
    expect(document.documentElement.getAttribute("data-gallery-override")).toBe("true");

    await popover.findAll("button").find((b) => b.text().includes("恢复皮肤默认结构")).trigger("click");
    expect(document.documentElement.getAttribute("data-gallery-override")).toBeNull();
    expect(document.documentElement.getAttribute("data-nav-override")).toBeNull();
    expect(document.documentElement.getAttribute("data-shape-override")).toBeNull();
    expect(document.documentElement.getAttribute("data-gallery-layout")).toBe("mosaic");
    expect(window.localStorage.getItem("picdock-gallery-layout")).toBeNull();
    expect(window.localStorage.getItem("picdock-layout-override")).toBeNull();

    // Clicking Studio from SkinPopover while on an imported custom theme edits it directly
    await popover.findAll("button").find((b) => b.text().includes("自定义 / 导入皮肤")).trigger("click");
    const editStudio = wrapper.get("[aria-label='自定义皮肤工坊']");
    expect(editStudio.text()).toContain("编辑主题：极光快切");
    await editStudio.get("button[aria-label='关闭皮肤工坊']").trigger("click");

    // Switching back to built-in magazine + sidebar and opening Studio remixes it instead of blue preset 0
    await wrapper.get("button[aria-label='皮肤与外观设置']").trigger("click");
    const pop2 = wrapper.get("[aria-label='皮肤与外观']");
    await pop2.findAll("[aria-label='快捷皮肤选择'] button")[0].trigger("click");
    await pop2.findAll("[aria-label='快捷导航布局'] button")[0].trigger("click");
    await pop2.findAll("button").find((b) => b.text().includes("自定义 / 导入皮肤")).trigger("click");
    const remixStudio = wrapper.get("[aria-label='自定义皮肤工坊']");
    expect(remixStudio.text()).toContain("基于「杂志」自定义");
    expect(document.documentElement.getAttribute("data-layout")).toBe("sidebar");
    expect(document.documentElement.getAttribute("data-font")).toBe("serif");
    expect(document.documentElement.getAttribute("data-gallery-layout")).toBe("editorial");
    expect(document.documentElement.getAttribute("data-control-shape")).toBe("sharp");
    expect(document.getElementById("picdock-custom-skin-style").textContent).toContain("#f3efe6");
    wrapper.unmount();
  });

  test("manages pluggable SPA themes and toggles album public visibility", async () => {
    let albumPublic = false;
    const visibilityCalls = [];
    const spaSaveCalls = [];
    mockApi(
      signedInHandlers({
        "albums/list": () =>
          success([{ ...sampleAlbum, is_public: albumPublic }]),
        "albums/visibility": (body) => {
          visibilityCalls.push(body);
          albumPublic = body.is_public;
          return success(body);
        },
        "spa-themes/list": () =>
          success([
            {
              short: "default",
              name: "PicDock 默认画廊",
              description: "内置零依赖画廊",
              version: "1.0.0",
              author: "PicDock",
              builtin: true,
              active: true,
              configuration: {
                type: "managed",
                name: "默认画廊设置",
                data: [
                  { key: "columns", name: "桌面端列数", type: "select", options: "2,3,4,5", default: "4" },
                ],
              },
              config_values: { columns: "4" },
            },
          ]),
        "spa-themes/settings": (body) => {
          spaSaveCalls.push(body);
          return success(body);
        },
      }),
    );
    const wrapper = await mountApp();

    // Toggle album public visibility.
    await navButton(wrapper, "相册管理").trigger("click");
    await flushPromises();
    await wrapper.get("button[aria-label='设为公开 博客配图']").trigger("click");
    await flushPromises();
    expect(visibilityCalls).toEqual([{ id: sampleAlbum.id, is_public: true }]);
    expect(wrapper.text()).toContain("公开");

    // Navigate to Public Gallery & configure default SPA theme.
    await navButton(wrapper, "公开画廊").trigger("click");
    await flushPromises();
    expect(wrapper.text()).toContain("PicDock 默认画廊");
    expect(wrapper.text()).toContain("/admin/");
    const configBtn = wrapper
      .findAll(".theme-pack-card button")
      .find((b) => b.text().includes("配置"));
    await configBtn.trigger("click");
    const modal = wrapper.get("[aria-label='SPA 主题配置']");
    await modal.get("select").setValue("3");
    await modal.findAll("button").find((b) => b.text().includes("保存配置")).trigger("click");
    await flushPromises();
    expect(spaSaveCalls).toEqual([{ short: "default", data: { columns: "3" } }]);
    wrapper.unmount();
  });

  test("offers direct PicGo plugin download and renders embedded theme docs inside GuideView", async () => {
    mockApi(
      signedInHandlers({
        "docs/theme-development?lang=zh": () =>
          success({
            lang: "zh",
            filename: "theme-development.md",
            content: "# PicDock 主题开发文档\n\n> 隔离原则\n\n```json\n{\"short\":\"demo\"}\n```\n",
          }),
        "spa-themes/list": () => success([]),
      }),
    );
    const wrapper = await mountApp();

    await navButton(wrapper, "接入指南").trigger("click");
    await flushPromises();
    const dlLink = wrapper.get("a[href='/api/guide/picgo-plugin']");
    expect(dlLink.text()).toContain("下载 PicGo 插件");

    await wrapper.findAll("[aria-label='指南标签页'] button[role='tab']")[1].trigger("click");
    expect(wrapper.text()).toContain("/api/public/images");

    // Jump straight from Public Gallery into in-app theme docs tab.
    await navButton(wrapper, "公开画廊").trigger("click");
    await flushPromises();
    await wrapper.findAll("button").find((b) => b.text().trim() === "开发文档").trigger("click");
    await flushPromises();
    expect(wrapper.text()).toContain("PicDock 主题开发文档");
    expect(wrapper.text()).toContain('{"short":"demo"}');
    wrapper.unmount();
  });

  test("supports GitHub and Gitee repository storage kinds in StoragesView", async () => {
    const createCalls = [];
    const compactCalls = [];
    mockApi(
      signedInHandlers({
        "storages/list": () =>
          success([
            sampleStorage,
            {
              id: "22222222-2222-4222-8222-222222222222",
              name: "GH 图床",
              kind: "github",
              is_default: false,
              image_count: 3,
              trash_count: 0,
              total_bytes: 4096,
              trash_bytes: 0,
              config: {
                bucket: "alice/pics",
                region: "img-branch",
                prefix: "blog",
                quota_enabled: true,
                max_storage_bytes: 9663676416,
                max_monthly_upload_objects: 900000,
              },
              quota_stored_bytes: 2306867200,
              quota_monthly_objects: 1284,
            },
          ]),
        "storages/create": (body) => {
          createCalls.push(body);
          return success({ id: "33333333-3333-4333-8333-333333333333" }, 201);
        },
        "storages/compact-history": (body) => {
          compactCalls.push(body.id);
          return success({
            branch: "img-branch",
            previous_sha: "old",
            new_sha: "new",
            already_compact: false,
          });
        },
      }),
    );
    const wrapper = await mountApp();
    await navButton(wrapper, "存储空间").trigger("click");
    await flushPromises();
    expect(wrapper.text()).toContain("GitHub 仓库");
    expect(wrapper.text()).toContain("alice/pics");
    expect(wrapper.text()).toContain("img-branch");
    expect(wrapper.text()).toContain("2.15 GB / 9.00 GB");

    const cards = wrapper.findAll("article.storage-card");
    expect(cards).toHaveLength(2);
    for (const card of cards) {
      expect(card.findAll(".storage-kv > div")).toHaveLength(3);
    }
    expect(cards[0].find(".storage-default-btn").exists()).toBe(false);
    expect(cards[1].get(".storage-default-btn").text()).toBe("设为默认");

    const compactBtns = wrapper.findAll("button").filter((b) => b.text().includes("压缩历史"));
    expect(compactBtns).toHaveLength(1);
    await compactBtns[0].trigger("click");
    await wrapper.get("[aria-label='压缩 GitHub 提交历史？'] .btn-danger").trigger("click");
    await flushPromises();
    expect(compactCalls).toEqual(["22222222-2222-4222-8222-222222222222"]);

    await wrapper.findAll("button").find((b) => b.text().includes("添加存储")).trigger("click");
    const modal = wrapper.get("[aria-label='添加存储']");
    const kindSelect = modal.findAll("select")[0];
    await kindSelect.setValue("gitee");
    expect(modal.text()).toContain("仓库（owner/repo）");
    expect(modal.text()).toContain("私人令牌（Access Token）");

    const inputs = modal.findAll("input");
    await inputs[0].setValue("Gitee 图床");
    await inputs[2].setValue("bob/pics");
    await inputs[3].setValue("master");
    await inputs[4].setValue("images");
    await inputs[5].setValue("gitee-secret-token");
    await modal.findAll('input[type="checkbox"]')[0].setValue(true);
    const quotaInputs = modal.findAll('input[type="number"]');
    await quotaInputs[1].setValue(9);
    await quotaInputs[2].setValue(500000);
    await modal.get("form").trigger("submit");
    await flushPromises();
    expect(createCalls[0]).toMatchObject({
      name: "Gitee 图床",
      kind: "gitee",
      config: {
        bucket: "bob/pics",
        region: "master",
        prefix: "images",
        secret_key: "gitee-secret-token",
        quota_enabled: true,
        max_storage_bytes: 9663676416,
        max_monthly_upload_objects: 500000,
      },
    });
    wrapper.unmount();
  });

  test("attaches X-PicDock-CSRF header, saves strip_exif setting, and renders Live Photo badge and player", async () => {
    const savedSettings = [];
    const seenHeaders = {};
    const liveImg = {
      ...sampleImage,
      id: "99999999-9999-4999-8999-999999999999",
      filename: "IMG_LIVE.JPG",
      is_live: true,
      live_video_url: "http://localhost:8080/v/99999999-9999-4999-8999-999999999999.mov",
      live_video_size: 123456,
    };
    const handlers = signedInHandlers({
      session: () =>
        success({
          authenticated: true,
          username: "admin",
          max_upload_mb: 20,
          public_url: "http://localhost:8080",
          csrf_token: "csrf-secret-token-123",
        }),
      "images/list": () => success({ items: [liveImg], total: 1, page: 1, page_size: 24 }),
      settings: (body) => {
        if (Object.keys(body).length > 0) {
          savedSettings.push(body);
          return success({
            trash_retention_days: 30,
            dedupe_mode: "off",
            hotlink_allowlist: "",
            custom_copy_template: "![{alt}]({url})",
            strip_exif: Boolean(body.strip_exif),
          });
        }
        return success({
          trash_retention_days: 30,
          dedupe_mode: "off",
          hotlink_allowlist: "",
          custom_copy_template: "![{alt}]({url})",
          strip_exif: true,
        });
      },
    });
    vi.stubGlobal(
      "fetch",
      vi.fn(async (url, init = {}) => {
        const key = String(url).replace(/^\/api\//, "");
        seenHeaders[key] = init.headers || {};
        const body = init.body && typeof init.body === "string" ? JSON.parse(init.body) : {};
        const fn = handlers[key];
        if (!fn) throw new Error(`unhandled api: ${key}`);
        return fn(body);
      }),
    );

    const wrapper = await mountApp();
    // CSRF token returned by session should be sent on subsequent API calls.
    expect(seenHeaders["images/list"]["X-PicDock-CSRF"]).toBe("csrf-secret-token-123");

    // Ensure grid view and verify Live Photo badge in gallery card & player in detail modal.
    await wrapper.get("button[aria-label='网格视图']").trigger("click");
    await flushPromises();
    expect(wrapper.find(".live-badge").exists()).toBe(true);
    await wrapper.get("button[aria-label='查看 IMG_LIVE.JPG']").trigger("click");
    await flushPromises();
    expect(wrapper.find(".live-stage-pill").exists()).toBe(true);
    expect(wrapper.find("video.live-video-layer").attributes("src")).toBe(liveImg.live_video_url);
    await wrapper.get("button[aria-label='关闭图片详情']").trigger("click");

    // Toggle strip_exif off in Settings and submit.
    await navButton(wrapper, "系统设置").trigger("click");
    await flushPromises();
    expect(wrapper.text()).toContain("上传时自动清除 JPEG EXIF/GPS 隐私元数据");
    const exifCheckbox = wrapper.get("form.settings-card input[type='checkbox']");
    expect(exifCheckbox.element.checked).toBe(true);
    await exifCheckbox.setValue(false);
    await wrapper.get("form.settings-card").trigger("submit");
    await flushPromises();
    expect(savedSettings[0].strip_exif).toBe(false);
    wrapper.unmount();
  });

  test("renders StatsView analytics dashboard and switches periods", async () => {
    const requestedDays = [];
    mockApi(
      signedInHandlers({
        "stats/overview": (body) => {
          requestedDays.push(body.days);
          return success({
            days: body.days || 30,
            summary: {
              total_images: 42,
              total_bytes: 10485760,
              live_photos: 5,
              live_bytes: 2097152,
              trash_images: 2,
              trash_bytes: 512000,
              total_views: 1280,
              today_views: 64,
              period_views: 890,
              period_live_views: 120,
              period_blocked: 17,
            },
            upload_trend: [
              { day: "2026-12-19", count: 3, bytes: 102400 },
              { day: "2026-12-20", count: 5, bytes: 204800 },
            ],
            view_trend: [
              { day: "2026-12-19", views: 40, live_views: 5, blocked: 1 },
              { day: "2026-12-20", views: 64, live_views: 12, blocked: 2 },
            ],
            formats: [
              { format: "JPG", count: 30, bytes: 8000000 },
              { format: "WEBP", count: 12, bytes: 2485760 },
            ],
            storages: [{ id: sampleStorage.id, name: "Local", kind: "local", count: 42, bytes: 12582912 }],
            top_viewed: [
              {
                id: sampleImage.id,
                filename: "hot-banner.jpg",
                extension: "jpg",
                url: sampleImage.url,
                thumbnail_url: sampleImage.thumbnail_url,
                size: 204800,
                width: 1920,
                height: 1080,
                views: 512,
                is_live: true,
                storage_name: "Local",
              },
            ],
            top_largest: [
              {
                id: sampleImage.id,
                filename: "huge-raw.png",
                extension: "png",
                url: sampleImage.url,
                thumbnail_url: sampleImage.thumbnail_url,
                size: 5242880,
                width: 4000,
                height: 3000,
                views: 10,
                storage_name: "Local",
              },
            ],
            top_referers: [
              { host: "blog.example.com", hits: 450, blocked: 0 },
              { host: "bad.scraper.test", hits: 0, blocked: 17 },
            ],
          });
        },
      }),
    );

    const wrapper = await mountApp();
    await navButton(wrapper, "数据统计").trigger("click");
    await flushPromises();

    expect(requestedDays).toEqual([30]);
    expect(wrapper.text()).toContain("数据统计");
    expect(wrapper.text()).toContain("1,280");
    expect(wrapper.text()).toContain("hot-banner.jpg");
    expect(wrapper.text()).toContain("huge-raw.png");
    expect(wrapper.text()).toContain("blog.example.com");
    expect(wrapper.text()).toContain("bad.scraper.test");

    await wrapper.findAll("[aria-label='统计周期'] button")[0].trigger("click");
    await flushPromises();
    expect(requestedDays).toEqual([30, 7]);
    wrapper.unmount();
  });

  test("toggles storage quota failover and submits storage priority", async () => {
    let failoverSaved = null;
    let createdPayload = null;
    const priorityUpdates = [];
    mockApi(
      signedInHandlers({
        settings: (body) => {
          if (typeof body.storage_quota_failover === "boolean") {
            failoverSaved = body.storage_quota_failover;
          }
          return success({
            trash_retention_days: 30,
            dedupe_mode: "off",
            hotlink_allowlist: "",
            custom_copy_template: "![{alt}]({url})",
            storage_quota_failover: Boolean(failoverSaved),
          });
        },
        "storages/create": (body) => {
          createdPayload = body;
          return success({ id: "22222222-2222-4222-8222-222222222222" }, 201);
        },
        "storages/priority": (body) => {
          priorityUpdates.push(body);
          return success({ updated: true, priority: body.priority });
        },
      }),
    );

    const wrapper = await mountApp();
    await navButton(wrapper, "存储空间").trigger("click");
    await flushPromises();

    // Inline stepper on the storage card: - / + / direct input
    await wrapper.get("button[aria-label='降低 Local 优先级数值']").trigger("click");
    await flushPromises();
    await wrapper.get("button[aria-label='提高 Local 优先级数值']").trigger("click");
    await flushPromises();
    await wrapper.get("input[aria-label='Local 优先级']").setValue("25");
    await flushPromises();
    expect(priorityUpdates.map((p) => p.priority)).toEqual([0, 2, 25]);

    const failoverCheck = wrapper
      .findAll("label.inline-check")
      .find((el) => el.text().includes("超额自动顺延至备用存储"))
      .get("input[type='checkbox']");
    await failoverCheck.setValue(true);
    await flushPromises();
    expect(failoverSaved).toBe(true);

    await wrapper.findAll("button").find((b) => b.text().includes("添加存储")).trigger("click");
    const modal = wrapper.get("[aria-label='添加存储']");
    await modal.get("input[placeholder='例如：博客图片']").setValue("R2 Backup");
    await modal.get("select").setValue("local");
    await modal.get("input[placeholder='1']").setValue("2");
    await modal.get("form").trigger("submit");
    await flushPromises();

    expect(createdPayload.priority).toBe(2);
    wrapper.unmount();
  });

  test("stops migrate loop and reports partial failures", async () => {
    const source = {
      ...sampleStorage,
      id: "22222222-2222-4222-8222-222222222222",
      name: "Backup",
      is_default: false,
      image_count: 5,
    };
    let migrateCalls = 0;
    mockApi(
      signedInHandlers({
        "storages/list": () => success([sampleStorage, source]),
        "storages/migrate": () => {
          migrateCalls += 1;
          return success({ migrated: 4, remaining: 1, failed: 1 });
        },
      }),
    );
    const wrapper = await mountApp();
    await navButton(wrapper, "存储空间").trigger("click");
    await flushPromises();
    const migrateBtn = wrapper
      .findAll("button")
      .find((b) => b.text().includes("迁移"));
    await migrateBtn.trigger("click");
    const modal = wrapper.get("[aria-label='迁移图片']");
    expect(modal.text()).toContain("每批最多同时迁移 4 张");
    await modal.get("button.btn-primary").trigger("click");
    await flushPromises();
    expect(migrateCalls).toBe(1);
    expect(wrapper.text()).toContain("已迁移 4 张，1 张失败，请检查后重试");
    wrapper.unmount();
  });

  test("lets the gallery choose page size, persist it, and request that size", async () => {
    const requests = [];
    mockApi(
      signedInHandlers({
        "images/list": (body) => {
          requests.push(body);
          const size = Number(body.page_size) || 24;
          return success({
            items: [sampleImage],
            total: 50,
            page: body.page || 1,
            page_size: size,
          });
        },
      }),
    );
    const wrapper = await mountApp();
    expect(wrapper.get("select[aria-label='每页显示数量']").element.value).toBe("24");
    expect(requests.at(-1).page_size).toBe(24);
    expect(wrapper.text()).toContain("第 1 / 3 页");

    await wrapper.get("select[aria-label='每页显示数量']").setValue("12");
    await flushPromises();
    expect(window.localStorage.getItem("picdock-page-size")).toBe("12");
    expect(requests.at(-1)).toMatchObject({ page: 1, page_size: 12 });
    expect(wrapper.text()).toContain("第 1 / 5 页");

    wrapper.unmount();
    const remounted = await mountApp();
    expect(remounted.get("select[aria-label='每页显示数量']").element.value).toBe("12");
    expect(requests.at(-1).page_size).toBe(12);
    remounted.unmount();
  });
});
