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
  // Wait for the main app shell to appear after successful login
  await page.getByText("DataGov", { exact: true }).waitFor({ timeout: 15000 });
}

test.describe("Edge Cases", () => {
  test("Auth guard: unauthenticated user cannot access protected pages", async ({
    page,
  }) => {
    // Clean browser context — no localStorage token exists
    await page.goto(`${baseURL}/?view=dashboard`, { waitUntil: "networkidle" });

    // The login form should be visible, not the dashboard
    await expect(page.getByText("数据治理平台登录")).toBeVisible();

    // The URL should keep the ?view parameter (SPA does not redirect)
    expect(page.url()).toContain("view=dashboard");

    // The sidebar/header should NOT be visible when logged out
    await expect(page.locator("header")).toHaveCount(0);
  });

  test("Empty state: page renders gracefully without crashing", async ({
    page,
  }) => {
    const jsErrors = [];
    page.on("console", (msg) => {
      if (msg.type() === "error") jsErrors.push(msg.text());
    });

    test.setTimeout(30000);
    await login(page);

    // Navigate to quality rules.
    // MSW does NOT intercept /api/v1/quality/rules, so the request hits the real backend.
    // With a fresh DB the backend returns an empty array — the page should still render.
    await page.goto(`${baseURL}/?view=quality-rules`, {
      waitUntil: "networkidle",
    });

    // The breadcrumb / heading should be present
    await expect(page.getByText("质量规则").first()).toBeVisible();

    // The main content area should render (table, empty state, or loading skeleton)
    const main = page.locator("main");
    await expect(main).toBeVisible();

    // Verify no unexpected JS errors occurred during render
    expect(jsErrors.filter((e) => !e.includes("favicon"))).toEqual([]);
  });

  test("Navigation: sequential page navigation via sidebar works correctly", async ({
    page,
  }) => {
    const jsErrors = [];
    page.on("console", (msg) => {
      if (msg.type() === "error") jsErrors.push(msg.text());
    });

    test.setTimeout(45000);
    await login(page);

    // Helper: click a sidebar parent to expand, then click the child item
    async function sidebarNavigate(parentLabel, childLabel, expectedViewId) {
      const child = page.getByRole("button", { name: childLabel, exact: true });
      const childVisible = await child.isVisible().catch(() => false);
      if (!childVisible) {
        await page.getByRole("button", { name: parentLabel }).click();
        await page.waitForTimeout(300);
      }
      await child.click();
      await page.waitForTimeout(500);

      expect(page.url()).toContain(`view=${expectedViewId}`);
    }

    // 1. Navigate to 资产总览 (asset overview)
    await sidebarNavigate("数据资产", "资产总览", "asset-overview");
    await expect(page.getByText("资产总览").first()).toBeVisible();

    // 2. Navigate to 标准定义 (standard definitions)
    await sidebarNavigate("数据标准", "标准定义", "standard-def");
    await expect(page.getByText("标准定义").first()).toBeVisible();

    // 3. Navigate to 访问控制 (access control)
    await sidebarNavigate("数据安全", "访问控制", "access-control");
    await expect(page.getByText("访问控制").first()).toBeVisible();

    // No unexpected JS errors during navigation sequence
    expect(jsErrors.filter((e) => !e.includes("favicon"))).toEqual([]);
  });
});
