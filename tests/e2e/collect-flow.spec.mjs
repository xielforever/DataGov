// 元数据采集真实化 E2E：新建向导（真实数据源）→ 创建 → 立即运行 → 状态流转
// → 采集历史出现新记录；采集规则新增/停用。
// 前置：backend :8091（新二进制）、vite :5174、stub Drift + 冒烟数据源已就绪
//（由 scripts/e2e-collect.sh 负责编排；数据源名固定为「采集冒烟数据源」）。
import { chromium } from "playwright";
import { mkdirSync } from "fs";

const EVIDENCE_DIR = ".omo/evidence/collect-flow";
mkdirSync(EVIDENCE_DIR, { recursive: true });

const baseURL = process.env.E2E_BASE_URL || "http://127.0.0.1:5174/";
const username = process.env.E2E_USERNAME || "admin";
const password = process.env.E2E_PASSWORD || "DataGov@123";
const dsName = process.env.E2E_COLLECT_DS_NAME || "采集冒烟数据源";
const headless = process.env.E2E_HEADLESS !== "false";
const stamp = Date.now().toString(36);
const taskName = `E2E采集任务-${stamp}`;
const ruleName = `E2E排除规则-${stamp}`;

let step = 0;
async function shot(page, label) {
  step++;
  await page.screenshot({
    path: `${EVIDENCE_DIR}/${String(step).padStart(2, "0")}-${label}.png`,
    fullPage: true,
  });
  console.log(`[${String(step).padStart(2, "0")}] ${label}`);
}

const browser = await chromium.launch({ headless });
const context = await browser.newContext({ viewport: { width: 1440, height: 960 } });
const page = await context.newPage();
const errs = [];
page.on("console", (m) => {
  if (m.type() === "error") errs.push(m.text());
});

try {
  // 1. 登录
  await page.goto(baseURL, { waitUntil: "networkidle" });
  await page.getByLabel("工号、域账号或邮箱").fill(username);
  await page.getByLabel("安全密码").fill(password);
  await page.getByRole("button", { name: /登录|进入|提交/ }).click();
  await page.getByText("DataGov", { exact: true }).waitFor({ timeout: 15000 });
  await shot(page, "login");

  // 2. 进入元数据采集页
  await page.goto(`${baseURL}?view=metadata-collect`, { waitUntil: "networkidle" });
  await page.locator('h1:has-text("元数据采集")').first().waitFor({ timeout: 15000 });
  await page.waitForTimeout(1500);
  await shot(page, "collect-page");

  // 3. 新建向导：step1 名称 + 真实数据源卡片
  await page.getByRole("button", { name: "新建采集任务" }).click();
  await page.getByText("步骤 1 / 3").waitFor({ timeout: 5000 });
  await page.getByPlaceholder("如：交易库全量元数据采集").fill(taskName);
  const dsCard = page.locator("button", { hasText: dsName }).first();
  await dsCard.waitFor({ timeout: 5000 });
  await dsCard.click();
  await shot(page, "wizard-step1");
  await page.getByRole("button", { name: "下一步" }).click();

  // 4. step2 采集范围（默认全库）→ step3 调度（改为手动可省时，但默认 daily 也可）
  await page.getByText("步骤 2 / 3").waitFor({ timeout: 5000 });
  await page.getByRole("button", { name: "下一步" }).click();
  await page.getByText("步骤 3 / 3").waitFor({ timeout: 5000 });
  await shot(page, "wizard-step3");

  // 5. 立即创建 → 弹窗关闭 + 新任务卡片出现
  await page.getByRole("button", { name: "立即创建" }).click();
  await page.getByText(`采集任务「${taskName}」已创建`).waitFor({ timeout: 10000 });
  await page.getByText(taskName).first().waitFor({ timeout: 10000 });
  await shot(page, "task-created");

  // 6. 立即运行 → 状态流转 running → success（stub Drift 约 3-5s 完成）
  const taskCard = page
    .locator("div.group", { hasText: taskName })
    .first();
  await taskCard.hover();
  await taskCard.getByRole("button", { name: "立即运行" }).click();
  await page.getByText(`已触发「${taskName}」`).waitFor({ timeout: 10000 });
  await shot(page, "task-running");
  await page
    .getByText(`「${taskName}」采集完成：2 表 / 5 字段`)
    .waitFor({ timeout: 60000 });
  await shot(page, "task-success");

  // 7. 采集历史 tab 出现新记录
  await page.getByRole("button", { name: /采集历史/ }).click();
  await page.waitForTimeout(1000);
  const recordRow = page.locator("tr", { hasText: taskName }).first();
  await recordRow.waitFor({ timeout: 10000 });
  if ((await recordRow.textContent())?.includes("失败")) {
    throw new Error("采集记录状态为失败，期望成功");
  }
  await shot(page, "record-appears");

  // 8. 采集规则：新增
  await page.getByRole("button", { name: /采集规则/ }).click();
  await page.getByRole("button", { name: "新增规则" }).click();
  await page.getByText(/新建采集规则|编辑采集规则/).waitFor({ timeout: 5000 });
  await page.getByPlaceholder("如：排除临时表").fill(ruleName);
  await page.getByPlaceholder(/tmp_\*, temp_\*/).fill("e2e_tmp_*");
  await shot(page, "rule-dialog");
  await page.getByRole("button", { name: "保存", exact: true }).click();
  await page.getByText(ruleName).first().waitFor({ timeout: 10000 });
  await shot(page, "rule-created");

  // 9. 停用规则（toggle）
  const ruleCard = page
    .locator("div.rounded-xl", { hasText: ruleName })
    .first();
  await ruleCard.locator("div.cursor-pointer.rounded-full").click();
  await page.waitForTimeout(1000);
  const toggleClass = await ruleCard
    .locator("div.cursor-pointer.rounded-full")
    .getAttribute("class");
  if (!toggleClass?.includes("bg-slate-600")) {
    throw new Error("规则停用后 toggle 未变为禁用态");
  }
  await shot(page, "rule-disabled");

  // 10. 清理：删除 E2E 规则（页面行为验证的一部分）
  await ruleCard.hover();
  page.once("dialog", (d) => d.accept());
  await ruleCard.getByRole("button", { name: "删除" }).click();
  await page.getByText("规则已删除").waitFor({ timeout: 10000 });
  await shot(page, "rule-deleted");

  const realErrs = errs.filter(
    (e) => !e.includes("favicon") && !e.includes("net::ERR_")
  );
  if (realErrs.length > 0) {
    console.log("console errors:", realErrs);
    throw new Error(`发现 ${realErrs.length} 条 console error`);
  }

  console.log("PASS ✅ collect-flow E2E 全部通过");
} catch (err) {
  await shot(page, "FAILURE");
  console.error("FAIL ❌", err);
  process.exitCode = 1;
} finally {
  await browser.close();
}
