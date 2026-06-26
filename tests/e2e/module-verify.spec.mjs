import { chromium } from "playwright";
import { mkdirSync } from "fs";

const EVIDENCE_DIR = ".omo/evidence/module-verify";
mkdirSync(EVIDENCE_DIR, { recursive: true });

const baseURL = process.env.E2E_BASE_URL || "http://127.0.0.1:5174/";
const username =
  process.env.E2E_USERNAME ||
  process.env.DATAGOV_BOOTSTRAP_ADMIN_USERNAME ||
  "admin";
const password =
  process.env.E2E_PASSWORD ||
  process.env.DATAGOV_BOOTSTRAP_ADMIN_PASSWORD ||
  "DataGov@123";
const headless = process.env.E2E_HEADLESS !== "false";

let step = 0;
async function shot(page, label) {
  step++;
  const f = `${EVIDENCE_DIR}/${String(step).padStart(2, "0")}-${label}.png`;
  await page.screenshot({ path: f, fullPage: true });
  console.log(`[${String(step).padStart(2, "0")}] ${label}`);
}

async function navSidebar(page, parent, child) {
  const btn = page.locator(`button:has-text("${child}")`).first();
  let vis = false;
  try {
    vis = await btn.isVisible({ timeout: 500 });
  } catch {}
  if (!vis) {
    await page.getByRole("button", { name: parent }).click();
    await page.waitForTimeout(500);
    try {
      if (!(await btn.isVisible({ timeout: 500 }))) {
        await page.getByRole("button", { name: parent }).click();
        await page.waitForTimeout(500);
      }
    } catch {
      await page.getByRole("button", { name: parent }).click();
      await page.waitForTimeout(500);
    }
  }
  await btn.click();
  await page.waitForTimeout(600);
}

const browser = await chromium.launch({ headless });
const context = await browser.newContext({
  viewport: { width: 1440, height: 960 },
});
const page = await context.newPage();

const errs = [];
page.on("console", (m) => {
  if (m.type() === "error") errs.push(m.text());
});

try {
  // 1. LOGIN
  await page.goto(baseURL, { waitUntil: "networkidle" });
  await page.getByLabel("工号、域账号或邮箱").fill(username);
  await page.getByLabel("安全密码").fill(password);
  await page.getByRole("button", { name: /登录|进入|提交/ }).click();
  await page.getByText("DataGov", { exact: true }).waitFor({ timeout: 15000 });
  console.log("[1] login ok");
  await shot(page, "login-dashboard");

  // === HOME ===
  // 2. Governance Home
  await page.goto(`${baseURL}?view=home`, { waitUntil: "networkidle" });
  await page.waitForTimeout(3000);
  await page
    .locator('h1:has-text("治理战略总览")')
    .first()
    .waitFor({ timeout: 15000 });
  await page.getByText("数据治理平台首页").first().waitFor({ timeout: 5000 });
  console.log("[2] home — governance overview rendered");
  await shot(page, "home-governance");

  // === QUALITY (5 sub-pages) ===
  // 3. Quality Rules
  await page.goto(`${baseURL}?view=quality-rules`, {
    waitUntil: "networkidle",
  });
  await page.waitForTimeout(3000);
  await page
    .locator('h1:has-text("质量规则")')
    .first()
    .waitFor({ timeout: 15000 });
  console.log("[3] quality-rules — page rendered");
  await shot(page, "quality-rules");

  // 4. Quality Check
  await page.goto(`${baseURL}?view=quality-check`, {
    waitUntil: "networkidle",
  });
  await page.waitForTimeout(3000);
  await page
    .locator('h1:has-text("质量核查")')
    .first()
    .waitFor({ timeout: 15000 });
  console.log("[4] quality-check — page rendered");
  await shot(page, "quality-check");

  // 5. Quality Monitor
  await page.goto(`${baseURL}?view=quality-monitor`, {
    waitUntil: "networkidle",
  });
  await page.waitForTimeout(3000);
  await page
    .locator('h1:has-text("质量监控")')
    .first()
    .waitFor({ timeout: 15000 });
  console.log("[5] quality-monitor — page rendered");
  await shot(page, "quality-monitor");

  // 6. Quality Report
  await page.goto(`${baseURL}?view=quality-report`, {
    waitUntil: "networkidle",
  });
  await page.waitForTimeout(3000);
  await page
    .locator('h1:has-text("质量报告")')
    .first()
    .waitFor({ timeout: 15000 });
  console.log("[6] quality-report — page rendered");
  await shot(page, "quality-report");

  // 7. Metric Manage
  await page.goto(`${baseURL}?view=metric-manage`, {
    waitUntil: "networkidle",
  });
  await page.waitForTimeout(3000);
  await page
    .locator('h1:has-text("指标管理")')
    .first()
    .waitFor({ timeout: 15000 });
  console.log("[7] metric-manage — page rendered");
  await shot(page, "metric-manage");

  // === SECURITY (5 sub-pages) ===
  // 8. Security Level
  await page.goto(`${baseURL}?view=security-level`, {
    waitUntil: "networkidle",
  });
  await page.waitForTimeout(3000);
  await page
    .locator('h1:has-text("安全分级")')
    .first()
    .waitFor({ timeout: 15000 });
  console.log("[8] security-level — page rendered");
  await shot(page, "security-level");

  // 9. Sensitive Scan
  await page.goto(`${baseURL}?view=sensitive-scan`, {
    waitUntil: "networkidle",
  });
  await page.waitForTimeout(3000);
  await page
    .locator('h1:has-text("敏感数据识别")')
    .first()
    .waitFor({ timeout: 15000 });
  console.log("[9] sensitive-scan — page rendered");
  await shot(page, "sensitive-scan");

  // 10. Data Mask
  await page.goto(`${baseURL}?view=data-mask`, { waitUntil: "networkidle" });
  await page.waitForTimeout(3000);
  await page
    .locator('h1:has-text("数据脱敏")')
    .first()
    .waitFor({ timeout: 15000 });
  console.log("[10] data-mask — page rendered");
  await shot(page, "data-mask");

  // 11. Access Control
  await page.goto(`${baseURL}?view=access-control`, {
    waitUntil: "networkidle",
  });
  await page.waitForTimeout(3000);
  await page
    .locator('h1:has-text("访问控制")')
    .first()
    .waitFor({ timeout: 15000 });
  console.log("[11] access-control — page rendered");
  await shot(page, "access-control");

  // 12. Audit Log
  await page.goto(`${baseURL}?view=audit-log`, { waitUntil: "networkidle" });
  await page.waitForTimeout(3000);
  await page
    .locator('h1:has-text("数据安全审计")')
    .first()
    .waitFor({ timeout: 15000 });
  console.log("[12] audit-log — page rendered");
  await shot(page, "audit-log");

  // === STANDARD (4 sub-pages) ===
  // 13. Standard Definition
  await page.goto(`${baseURL}?view=standard-def`, { waitUntil: "networkidle" });
  await page.waitForTimeout(3000);
  await page
    .locator('h1:has-text("标准定义")')
    .first()
    .waitFor({ timeout: 15000 });
  console.log("[13] standard-def — page rendered");
  await shot(page, "standard-def");

  // 14. Standard Mapping
  await page.goto(`${baseURL}?view=standard-map`, { waitUntil: "networkidle" });
  await page.waitForTimeout(3000);
  await page
    .locator('h1:has-text("标准映射")')
    .first()
    .waitFor({ timeout: 15000 });
  console.log("[14] standard-map — page rendered");
  await shot(page, "standard-map");

  // 15. Standard Evaluation
  await page.goto(`${baseURL}?view=standard-eval`, {
    waitUntil: "networkidle",
  });
  await page.waitForTimeout(3000);
  await page
    .locator('h1:has-text("落标评估")')
    .first()
    .waitFor({ timeout: 15000 });
  console.log("[15] standard-eval — page rendered");
  await shot(page, "standard-eval");

  // 16. Code Management
  await page.goto(`${baseURL}?view=code-manage`, { waitUntil: "networkidle" });
  await page.waitForTimeout(3000);
  await page
    .locator('h1:has-text("码值与字典管理")')
    .first()
    .waitFor({ timeout: 15000 });
  console.log("[16] code-manage — page rendered");
  await shot(page, "code-manage");

  // Final error report
  if (errs.length > 0) {
    console.log(`\n⚠️  CONSOLE ERRORS (${errs.length}):`);
    errs.forEach((e, i) => console.log(`  [${i + 1}] ${e.slice(0, 120)}`));
  } else {
    console.log("\n✅ NO CONSOLE ERRORS");
  }

  console.log("\n=== ALL 16 STEPS COMPLETE ===");
  console.log(`Evidence: ${EVIDENCE_DIR}/`);
} catch (e) {
  console.error(`\n[FAIL] ${e.message}`);
  try {
    await page.screenshot({
      path: `${EVIDENCE_DIR}/FAILURE.png`,
      fullPage: true,
    });
  } catch {}
  process.exit(1);
} finally {
  await browser.close();
}
