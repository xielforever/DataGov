import { test, expect } from "@playwright/test";

const baseURL = process.env.E2E_BASE_URL || "http://127.0.0.1:5174";
const username =
  process.env.E2E_USERNAME ||
  process.env.DATAGOV_BOOTSTRAP_ADMIN_USERNAME ||
  "admin";
const password =
  process.env.E2E_PASSWORD ||
  process.env.DATAGOV_BOOTSTRAP_ADMIN_PASSWORD ||
  "DataGov@123";

/**
 * Log in through the UI.
 * Assumes the frontend dev server and backend API are both running.
 */
async function login(page) {
  await page.goto(baseURL, { waitUntil: "networkidle" });
  await page.getByLabel("工号、域账号或邮箱").fill(username);
  await page.getByLabel("安全密码").fill(password);
  await page.getByRole("button", { name: /登录|进入|提交/ }).click();
  await page.getByText("DataGov", { exact: true }).waitFor({ timeout: 15000 });
}

/** Record every /api/v1/* response (status + parsed body) keyed by pathname. */
function trackApi(page) {
  const hits = new Map();
  page.on("response", async (res) => {
    let url;
    try {
      url = new URL(res.url());
    } catch {
      return;
    }
    if (!url.pathname.startsWith("/api/v1/")) return;
    let body = null;
    try {
      body = await res.json();
    } catch {
      body = null;
    }
    hits.set(url.pathname, { status: res.status(), body });
  });
  return hits;
}

/** Assert a tracked API path returned 200 with envelope code === 0 (polls to avoid races). */
async function expectApiOk(hits, path, { nonEmptyArray = false } = {}) {
  const deadline = Date.now() + 10000;
  while (!hits.has(path) && Date.now() < deadline) {
    await new Promise((r) => setTimeout(r, 200));
  }
  const hit = hits.get(path);
  expect(hit, `expected a response for ${path}`).toBeTruthy();
  expect(hit.status, `${path} status`).toBe(200);
  expect(hit.body?.code, `${path} envelope code`).toBe(0);
  if (nonEmptyArray) {
    expect(Array.isArray(hit.body?.data), `${path} data is array`).toBe(true);
    expect(hit.body.data.length, `${path} data non-empty`).toBeGreaterThan(0);
  }
}

function collectJsErrors(page) {
  const jsErrors = [];
  page.on("console", (msg) => {
    if (msg.type() === "error") jsErrors.push(msg.text());
  });
  return jsErrors;
}

function unexpectedErrors(jsErrors) {
  return jsErrors.filter(
    (e) =>
      !e.includes("favicon") &&
      // 登录落地页（home）在快速跳转时 in-flight 请求被中断的已知噪音，与被测路由无关
      !e.includes("governance overview"),
  );
}

async function gotoView(page, viewId) {
  await page.goto(`${baseURL}/?view=${viewId}`, { waitUntil: "networkidle" });
}

test.describe("FE_NO_BE 批次1 — Metadata + FilterOptions", () => {
  test("元数据维护页从真实后端渲染", async ({ page }) => {
    test.setTimeout(45000);
    await login(page);
    // login 后再开始收集，避免登录落地页（home）的无关偶发噪音
    const jsErrors = collectJsErrors(page);
    const hits = trackApi(page);
    await gotoView(page, "metadata-manage");
    await expect(page.getByText("元数据维护").first()).toBeVisible();
    await expectApiOk(hits, "/api/v1/metadata/maintain");
    expect(unexpectedErrors(jsErrors)).toEqual([]);
  });

  test("元数据模型页列表渲染非空", async ({ page }) => {
    test.setTimeout(45000);
    await login(page);
    // login 后再开始收集，避免登录落地页（home）的无关偶发噪音
    const jsErrors = collectJsErrors(page);
    const hits = trackApi(page);
    await gotoView(page, "metadata-model");
    await expect(page.getByText("元数据模型").first()).toBeVisible();
    await expectApiOk(hits, "/api/v1/metadata/models", { nonEmptyArray: true });
    expect(unexpectedErrors(jsErrors)).toEqual([]);
  });

  test("元数据采集页列表渲染非空且任务状态切换生效", async ({ page }) => {
    test.setTimeout(60000);
    await login(page);
    // login 后再开始收集，避免登录落地页（home）的无关偶发噪音
    const jsErrors = collectJsErrors(page);
    const hits = trackApi(page);
    await gotoView(page, "metadata-collect");
    await expect(page.getByText("元数据采集").first()).toBeVisible();
    await expectApiOk(hits, "/api/v1/metadata/collect-tasks", { nonEmptyArray: true });
    await expectApiOk(hits, "/api/v1/metadata/collect-records", {
      nonEmptyArray: true,
    });
    await expectApiOk(hits, "/api/v1/metadata/collect-rules", { nonEmptyArray: true });

    // 后端任务状态切换：取一个非 running 任务，切换为 paused 再恢复原状态
    const tasks = hits.get("/api/v1/metadata/collect-tasks").body.data;
    const target = tasks.find((t) => t.status !== "running");
    expect(target, "存在可切换状态的采集任务").toBeTruthy();
    const original = target.status;
    const toPaused = await page.request.post(
      `${baseURL}/api/v1/metadata/collect-tasks/${target.id}/status`,
      { data: { status: "paused" } },
    );
    expect(toPaused.status()).toBe(200);
    const afterPause = await page.request.get(
      `${baseURL}/api/v1/metadata/collect-tasks`,
    );
    const pausedList = (await afterPause.json()).data;
    expect(pausedList.find((t) => t.id === target.id)?.status).toBe("paused");
    // 恢复原状态，保证测试可重复执行
    const restore = await page.request.post(
      `${baseURL}/api/v1/metadata/collect-tasks/${target.id}/status`,
      { data: { status: original } },
    );
    expect(restore.status()).toBe(200);
    expect(unexpectedErrors(jsErrors)).toEqual([]);
  });

  test("filter-options 8 类筛选项均返回非空", async ({ page }) => {
    const categories = [
      "data-layers",
      "sensitivities",
      "tag-options",
      "source-types",
      "data-source-categories",
      "quality-domains",
      "standard-domains",
      "standard-databases",
    ];
    for (const cat of categories) {
      const res = await page.request.get(
        `${baseURL}/api/v1/filter-options/${cat}`,
      );
      expect(res.status(), `filter-options/${cat} status`).toBe(200);
      const json = await res.json();
      expect(json.code, `filter-options/${cat} code`).toBe(0);
      expect(json.data.length, `filter-options/${cat} non-empty`).toBeGreaterThan(
        0,
      );
    }
  });
});

test.describe("FE_NO_BE 批次2 — Development + Dashboard", () => {
  test("数据建模页模型列表渲染非空", async ({ page }) => {
    test.setTimeout(45000);
    await login(page);
    // login 后再开始收集，避免登录落地页（home）的无关偶发噪音
    const jsErrors = collectJsErrors(page);
    const hits = trackApi(page);
    await gotoView(page, "data-modeling");
    await expect(page.getByText("数据建模").first()).toBeVisible();
    await expectApiOk(hits, "/api/v1/development/models", { nonEmptyArray: true });
    expect(unexpectedErrors(jsErrors)).toEqual([]);
  });

  test("数据同步页概览卡片有数", async ({ page }) => {
    test.setTimeout(45000);
    await login(page);
    // login 后再开始收集，避免登录落地页（home）的无关偶发噪音
    const jsErrors = collectJsErrors(page);
    const hits = trackApi(page);
    await gotoView(page, "data-sync");
    await expect(page.getByText("数据同步").first()).toBeVisible();
    await expectApiOk(hits, "/api/v1/development/sync-overview");
    await expectApiOk(hits, "/api/v1/development/sync-tasks", {
      nonEmptyArray: true,
    });
    // sync-logs 在打开任务详情抽屉时才加载
    await page
      .locator("main")
      .getByText(hits.get("/api/v1/development/sync-tasks").body.data[0].name)
      .first()
      .click();
    await expectApiOk(hits, "/api/v1/development/sync-logs", {
      nonEmptyArray: true,
    });
    const overview = hits.get("/api/v1/development/sync-overview").body.data;
    expect(overview.totalTasks).toBeGreaterThan(0);
    expect(unexpectedErrors(jsErrors)).toEqual([]);
  });

  test("实时计算页概览卡片有数", async ({ page }) => {
    test.setTimeout(45000);
    await login(page);
    // login 后再开始收集，避免登录落地页（home）的无关偶发噪音
    const jsErrors = collectJsErrors(page);
    const hits = trackApi(page);
    await gotoView(page, "realtime-compute");
    await expect(page.getByText("实时计算").first()).toBeVisible();
    await expectApiOk(hits, "/api/v1/development/flink-overview");
    await expectApiOk(hits, "/api/v1/development/flink-tasks", {
      nonEmptyArray: true,
    });
    const overview = hits.get("/api/v1/development/flink-overview").body.data;
    expect(overview.totalJobs).toBeGreaterThan(0);
    expect(unexpectedErrors(jsErrors)).toEqual([]);
  });

  test("Dashboard 四项数据接口均正常", async ({ page }) => {
    test.setTimeout(45000);
    await login(page);
    // login 后再开始收集，避免登录落地页（home）的无关偶发噪音
    const jsErrors = collectJsErrors(page);
    const hits = trackApi(page);
    await gotoView(page, "dashboard");
    await expect(page.getByText("个人工作台").first()).toBeVisible();
    await expectApiOk(hits, "/api/v1/dashboard/stats");
    await expectApiOk(hits, "/api/v1/dashboard/recent-tables", {
      nonEmptyArray: true,
    });
    await expectApiOk(hits, "/api/v1/dashboard/quality-trends", {
      nonEmptyArray: true,
    });
    await expectApiOk(hits, "/api/v1/dashboard/tasks", { nonEmptyArray: true });
    expect(unexpectedErrors(jsErrors)).toEqual([]);
  });

  test("任务编排无 id 回退接口不再 404", async ({ page }) => {
    for (const path of [
      "/api/v1/development/orchestrations/dag-nodes",
      "/api/v1/development/orchestrations/dag-run-history",
    ]) {
      const res = await page.request.get(`${baseURL}${path}`);
      expect(res.status(), `${path} status`).toBe(200);
      const json = await res.json();
      expect(json.code, `${path} code`).toBe(0);
    }
  });
});

test.describe("FE_NO_BE 批次3 — Quality 指标 + Service + Ops", () => {
  test("指标管理页数据来自 quality 域", async ({ page }) => {
    test.setTimeout(45000);
    await login(page);
    // login 后再开始收集，避免登录落地页（home）的无关偶发噪音
    const jsErrors = collectJsErrors(page);
    const hits = trackApi(page);
    await gotoView(page, "metric-manage");
    await expect(page.getByText("指标管理").first()).toBeVisible();
    await expectApiOk(hits, "/api/v1/quality/metric-overview");
    await expectApiOk(hits, "/api/v1/quality/metrics", { nonEmptyArray: true });
    await expectApiOk(hits, "/api/v1/quality/metric-categories", {
      nonEmptyArray: true,
    });
    // 回归防护：不允许再请求旧的 /service/metric* 路径
    for (const path of hits.keys()) {
      expect(path).not.toContain("/service/metric");
    }
    expect(unexpectedErrors(jsErrors)).toEqual([]);
  });

  test("数据服务 API 页概览与列表正常", async ({ page }) => {
    test.setTimeout(45000);
    await login(page);
    // login 后再开始收集，避免登录落地页（home）的无关偶发噪音
    const jsErrors = collectJsErrors(page);
    const hits = trackApi(page);
    await gotoView(page, "data-service-api");
    await expect(page.getByText("数据服务").first()).toBeVisible();
    await expectApiOk(hits, "/api/v1/service/api-overview");
    await expectApiOk(hits, "/api/v1/service/apis", { nonEmptyArray: true });
    expect(unexpectedErrors(jsErrors)).toEqual([]);
  });

  test("数据共享页申请流转生效", async ({ page }) => {
    test.setTimeout(60000);
    await login(page);
    // login 后再开始收集，避免登录落地页（home）的无关偶发噪音
    const jsErrors = collectJsErrors(page);
    const hits = trackApi(page);
    await gotoView(page, "data-sharing");
    await expect(page.getByText("数据共享").first()).toBeVisible();
    await expectApiOk(hits, "/api/v1/service/sharing-overview");
    await expectApiOk(hits, "/api/v1/service/shares", { nonEmptyArray: true });

    // UI 点击「申请使用」→ 后端流转为 applied → 列表刷新出现「已申请」
    const shares = hits.get("/api/v1/service/shares").body.data;
    const approved = shares.find((s) => s.status === "approved");
    if (approved) {
      const appliedBefore = shares.filter((s) => s.status === "applied").length;
      const applyBtn = page.getByRole("button", { name: "申请使用" }).first();
      await expect(applyBtn).toBeVisible();
      const [applyRes] = await Promise.all([
        page.waitForResponse(
          (res) =>
            res.url().includes("/apply") && res.request().method() === "POST",
        ),
        applyBtn.click(),
      ]);
      expect(applyRes.status()).toBe(200);
      // 列表刷新后 applied 数量 +1
      const refreshed = await page.request.get(
        `${baseURL}/api/v1/service/shares`,
      );
      const refreshedList = (await refreshed.json()).data;
      expect(
        refreshedList.filter((s) => s.status === "applied").length,
      ).toBe(appliedBefore + 1);
      // 流转约束：已申请资产重复申请应被拒绝（400）
      const reapply = await page.request.post(
        `${baseURL}/api/v1/service/shares/${approved.id}/apply`,
      );
      expect(reapply.status()).toBe(400);
    } else {
      // 种子已全部流转时退化验证流转约束：非 approved 资产申请返回 400
      const applied = shares.find((s) => s.status !== "approved");
      const res = await page.request.post(
        `${baseURL}/api/v1/service/shares/${applied.id}/apply`,
      );
      expect(res.status()).toBe(400);
    }
    expect(unexpectedErrors(jsErrors)).toEqual([]);
  });

  test("运维监控接口：services / alerts / resolve 幂等", async ({ page }) => {
    const services = await page.request.get(`${baseURL}/api/v1/ops/services`);
    expect(services.status()).toBe(200);
    const servicesJson = await services.json();
    expect(servicesJson.code).toBe(0);
    expect(servicesJson.data.length).toBeGreaterThan(0);

    const alerts = await page.request.get(`${baseURL}/api/v1/ops/alerts`);
    expect(alerts.status()).toBe(200);
    const alertsJson = await alerts.json();
    expect(alertsJson.code).toBe(0);
    expect(alertsJson.data.length).toBeGreaterThan(0);

    const unresolved = await page.request.get(
      `${baseURL}/api/v1/ops/alerts?resolved=false`,
    );
    expect(unresolved.status()).toBe(200);
    for (const alert of (await unresolved.json()).data) {
      expect(alert.resolved).toBe(false);
    }

    // resolve 幂等：对已处理告警重复 resolve 仍返回 200 且状态不变
    const resolvedAlert = alertsJson.data.find((a) => a.resolved);
    expect(resolvedAlert, "存在已处理告警").toBeTruthy();
    for (let i = 0; i < 2; i++) {
      const res = await page.request.post(
        `${baseURL}/api/v1/ops/alerts/${resolvedAlert.id}/resolve`,
      );
      expect(res.status()).toBe(200);
      expect((await res.json()).code).toBe(0);
    }
    // 不存在的告警返回 404
    const missing = await page.request.post(
      `${baseURL}/api/v1/ops/alerts/opal-missing/resolve`,
    );
    expect(missing.status()).toBe(404);
  });
});
