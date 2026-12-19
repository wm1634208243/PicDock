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

const localStorage = {
  id: "870dbafd-6f43-4f22-9b4d-ff4117e1f482",
  name: "Local",
  kind: "local",
  is_default: true,
  image_count: 1,
  config: {},
};

const sampleImage = {
  id: "33992331-dc45-4b01-9c85-fb38b4bf4ef0",
  filename: "photo.png",
  url: "http://localhost/i/33992331-dc45-4b01-9c85-fb38b4bf4ef0.png",
  thumbnail_url: "/t/33992331-dc45-4b01-9c85-fb38b4bf4ef0.png",
  markdown: "![photo.png](http://localhost/i/33992331-dc45-4b01-9c85-fb38b4bf4ef0.png)",
  width: 800,
  height: 600,
  size: 1024,
  extension: "png",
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
      success({ public_url: "http://localhost", max_upload_mb: 20 }),
    "images/list": () => success({ items: [sampleImage], total: 1 }),
    "storages/list": () => success([localStorage]),
    "tokens/list": () => success([]),
    ...overrides,
  };
}

async function mountApp() {
  const wrapper = mount(App, { attachTo: document.body });
  await flushPromises();
  return wrapper;
}

describe("admin UI", () => {
  beforeEach(() => {
    document.body.innerHTML = "";
    window.localStorage.clear();
    document.documentElement.removeAttribute("data-theme");
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  test("shows the login screen when the session is missing", async () => {
    mockApi({
      session: () => failure(401, "unauthorized", "Please sign in"),
    });
    const wrapper = await mountApp();
    expect(wrapper.text()).toContain("欢迎回到你的图坞。");
    expect(wrapper.find("form").exists()).toBe(true);
    wrapper.unmount();
  });

  test("signs in and renders the gallery with thumbnail URLs", async () => {
    let authenticated = false;
    mockApi({
      session: () =>
        authenticated
          ? success({ public_url: "http://localhost", max_upload_mb: 20 })
          : failure(401, "unauthorized", "Please sign in"),
      login: (body) => {
        expect(body).toEqual({ username: "admin", password: "gallery-password" });
        authenticated = true;
        return success({ username: "admin" });
      },
      "images/list": () => success({ items: [sampleImage], total: 1 }),
      "storages/list": () => success([localStorage]),
      "tokens/list": () => success([]),
    });
    const wrapper = await mountApp();
    await wrapper.get("input[autocomplete='username']").setValue("admin");
    await wrapper.get("input[autocomplete='current-password']").setValue("gallery-password");
    await wrapper.get("form").trigger("submit");
    await flushPromises();
    expect(wrapper.text()).toContain("每一张图片，都有归处");
    expect(wrapper.text()).toContain("photo.png");
    expect(wrapper.get("img").attributes("src")).toBe(sampleImage.thumbnail_url);
    wrapper.unmount();
  });

  test("navigates storage, token, and guide screens", async () => {
    mockApi(signedInHandlers());
    const wrapper = await mountApp();
    expect(wrapper.text()).toContain("photo.png");
    await wrapper.get("button[aria-label='查看 photo.png']").trigger("click");
    expect(wrapper.get("[aria-label='图片详情']").text()).toContain("photo.png");
    await wrapper.get("button[aria-label='关闭图片详情']").trigger("click");
    const navButtons = wrapper.findAll("nav button");
    await navButtons[1].trigger("click");
    expect(wrapper.text()).toContain("图片的存储，由你决定。");
    expect(wrapper.text()).toContain("Local");
    await navButtons[2].trigger("click");
    expect(wrapper.text()).toContain("连接你的上传工具。");
    expect(wrapper.text()).toContain("创建第一个上传凭证");
    await navButtons[3].trigger("click");
    expect(wrapper.text()).toContain("从你习惯的地方上传。");
    expect(wrapper.text()).toContain("http://localhost/api/upload");
    wrapper.unmount();
  });

  test("changes the admin password from the sidebar form", async () => {
    const passwordCalls = [];
    mockApi(
      signedInHandlers({
        password: (body) => {
          passwordCalls.push(body);
          return success({ changed: true });
        },
      }),
    );
    const wrapper = await mountApp();
    await wrapper.get(".password-link").trigger("click");
    expect(wrapper.get("[aria-label='修改密码']").exists()).toBe(true);
    const inputs = wrapper.findAll("[aria-label='修改密码'] input");
    await inputs[0].setValue("test-admin-password");
    await inputs[1].setValue("replacement-password");
    await inputs[2].setValue("replacement-password");
    await wrapper.get("[aria-label='修改密码'] form").trigger("submit");
    await flushPromises();
    expect(passwordCalls).toEqual([
      {
        current_password: "test-admin-password",
        new_password: "replacement-password",
      },
    ]);
    expect(wrapper.find("[aria-label='修改密码']").exists()).toBe(false);
    expect(wrapper.text()).toContain("密码已更新");
    wrapper.unmount();
  });

  test("keeps the session when the current password is wrong", async () => {
    mockApi(
      signedInHandlers({
        password: () =>
          failure(401, "invalid_credentials", "Invalid username or password"),
      }),
    );
    const wrapper = await mountApp();
    await wrapper.get(".password-link").trigger("click");
    const inputs = wrapper.findAll("[aria-label='修改密码'] input");
    await inputs[0].setValue("wrong-password");
    await inputs[1].setValue("replacement-password");
    await inputs[2].setValue("replacement-password");
    await wrapper.get("[aria-label='修改密码'] form").trigger("submit");
    await flushPromises();
    expect(wrapper.text()).toContain("Invalid username or password");
    expect(wrapper.text()).toContain("每一张图片，都有归处");
    expect(wrapper.text()).not.toContain("欢迎回到你的图坞。");
    wrapper.unmount();
  });

  test("defaults to the magazine theme and persists a style switch", async () => {
    mockApi({
      session: () => failure(401, "unauthorized", "Please sign in"),
    });
    const wrapper = await mountApp();
    expect(document.documentElement.dataset.theme).toBe("magazine");
    const labels = wrapper.get("[aria-label='界面风格']").text();
    expect(labels).toContain("杂志风");
    expect(labels).toContain("浅色产品");
    expect(labels).toContain("深色工作台");
    expect(labels).toContain("紧凑后台");
    expect(labels).toContain("照片优先");
    await wrapper
      .get("button[role='radio'][aria-checked='false']")
      .trigger("click");
    expect(document.documentElement.dataset.theme).toBe("soft");
    expect(window.localStorage.getItem("picdock-admin-theme")).toBe("soft");
    wrapper.unmount();

    const restored = await mountApp();
    expect(document.documentElement.dataset.theme).toBe("soft");
    expect(restored.get("button[role='radio'][aria-checked='true']").text()).toBe(
      "浅色产品",
    );
    restored.unmount();
  });

  test("switches among all five admin themes", async () => {
    mockApi({
      session: () => failure(401, "unauthorized", "Please sign in"),
    });
    const wrapper = await mountApp();
    const radios = wrapper.findAll("[aria-label='界面风格'] button[role='radio']");
    expect(radios.map((radio) => radio.text())).toEqual([
      "杂志风",
      "浅色产品",
      "深色工作台",
      "紧凑后台",
      "照片优先",
    ]);
    await radios[2].trigger("click");
    expect(document.documentElement.dataset.theme).toBe("dark");
    await radios[3].trigger("click");
    expect(document.documentElement.dataset.theme).toBe("dense");
    await radios[4].trigger("click");
    expect(document.documentElement.dataset.theme).toBe("photo");
    expect(window.localStorage.getItem("picdock-admin-theme")).toBe("photo");
    wrapper.unmount();
  });

  test("keeps the chosen theme after sign-in", async () => {
    window.localStorage.setItem("picdock-admin-theme", "soft");
    mockApi(signedInHandlers());
    const wrapper = await mountApp();
    expect(document.documentElement.dataset.theme).toBe("soft");
    const switches = wrapper.findAll("[aria-label='界面风格']");
    expect(switches.length).toBeGreaterThan(0);
    const magazine = wrapper
      .findAll(".topbar-theme-switch button")
      .find((button) => button.text() === "杂志风");
    await magazine.trigger("click");
    expect(document.documentElement.dataset.theme).toBe("magazine");
    expect(window.localStorage.getItem("picdock-admin-theme")).toBe("magazine");
    wrapper.unmount();
  });

  test("uses stacked photo icons for each admin theme", async () => {
    mockApi(signedInHandlers());
    for (const theme of ["magazine", "soft", "dark", "dense", "photo"]) {
      window.localStorage.setItem("picdock-admin-theme", theme);
      const wrapper = await mountApp();
      expect(document.documentElement.dataset.theme).toBe(theme);
      const icons = wrapper.findAll("[data-icon-set]");
      expect(icons.length).toBeGreaterThan(8);
      expect(icons.every((icon) => icon.attributes("data-icon-set") === "stack")).toBe(
        true,
      );
      for (const name of [
        "logo",
        "gallery",
        "storage",
        "token",
        "guide",
        "password",
        "upload",
        "search",
        "style",
      ]) {
        const icon = wrapper.get(`[data-icon="${name}"]`);
        expect(icon.findAll(".stack-back").length).toBe(1);
        expect(icon.findAll(".stack-front").length).toBe(1);
        expect(icon.find(".stack-mark").exists()).toBe(true);
      }
      const logo = wrapper.get('[data-icon="logo"]');
      expect(logo.html()).not.toContain("M12 5.6v14.2");
      expect(logo.find("circle").exists()).toBe(true);
      wrapper.unmount();
    }
  });

  test("renders gallery, storage, tokens, and guide in the new themes", async () => {
    mockApi(signedInHandlers());
    for (const theme of ["dark", "dense", "photo"]) {
      window.localStorage.setItem("picdock-admin-theme", theme);
      const wrapper = await mountApp();
      expect(document.documentElement.dataset.theme).toBe(theme);
      expect(wrapper.text()).toContain("PicDock");
      expect(wrapper.text()).toContain("photo.png");
      const navButtons = wrapper.findAll("nav button");
      await navButtons[1].trigger("click");
      expect(wrapper.text()).toContain("图片的存储，由你决定。");
      await navButtons[2].trigger("click");
      expect(wrapper.text()).toContain("连接你的上传工具。");
      await navButtons[3].trigger("click");
      expect(wrapper.text()).toContain("从你习惯的地方上传。");
      await wrapper.get(".password-link").trigger("click");
      expect(wrapper.get("[aria-label='修改密码']").exists()).toBe(true);
      wrapper.unmount();
    }
  });
});
