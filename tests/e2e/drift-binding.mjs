// Targeted Playwright verification for the datasource↔Drift binding enhancement.
// Covers the 4 implemented gaps against the live dev stack (real Go backend on
// 8091 + vite on 5174 with VITE_REAL_METADATA_DATA_SOURCES=true, so all binding
// calls hit the real binding service, not MSW).
//
//   缺口1 — create result modal shows Drift registration + bindings detail
//   缺口2 — non MySQL/PostgreSQL type shows the amber "暂未接入 Drift" notice
//   缺口4 — skipDrift toggle short-circuits Drift registration
//   缺口5 — detail drawer shows 「已绑定 Drift 实例」 block with 解绑/补绑
//
// Run:  E2E_BASE_URL=https://127.0.0.1:5174/ node tests/e2e/drift-binding.mjs
import { chromium } from 'playwright';

const baseURL = process.env.E2E_BASE_URL || 'https://127.0.0.1:5174/';
const username = process.env.E2E_USERNAME || 'admin';
const password = process.env.E2E_PASSWORD || 'DataGov@123';
const headless = process.env.E2E_HEADLESS !== 'false';

const browser = await chromium.launch({
  headless,
  args: ['--ignore-certificate-errors'], // vite dev HTTPS uses a self-signed cert
});
const page = await browser.newPage({
  viewport: { width: 1600, height: 1000 },
  ignoreHTTPSErrors: true,
});

const stamp = Date.now().toString().slice(-6);
const results = [];
const expect = (cond, label) => {
  results.push({ label, ok: !!cond });
  console.log(`${cond ? 'ok' : 'FAIL'} - ${label}`);
};

try {
  page.on('console', (m) => {
    if (m.type() === 'error') console.log(`[browser:error] ${m.text()}`);
  });
  page.on('pageerror', (e) => console.log(`[browser:pageerror] ${e.message}`));

  // ---- login ---------------------------------------------------------------
  await page.goto(baseURL, { waitUntil: 'networkidle' });
  await page.getByLabel('工号、域账号或邮箱').fill(username);
  await page.getByLabel('安全密码').fill(password);
  await page.getByRole('button', { name: /登录|进入|提交/ }).click();
  await page.getByText('DataGov', { exact: true }).waitFor({ timeout: 15000 });

  // capture an auth token for direct API calls (seeding bindings for 缺口5)
  const loginResp = await page.request.post(`${baseURL.replace(/\/$/, '')}/api/v1/auth/login`, {
    data: { username, password },
    failOnStatusCode: false,
  });
  const loginBody = await loginResp.json();
  const token = loginBody?.data?.token || '';
  if (!token) console.log('WARN: could not capture auth token for API seeding');

  // ---- navigate to 数据源管理 ---------------------------------------------
  // 「数据源管理」是「数据资产」分组下的子项，先展开再点击叶子。
  await page.getByRole('button', { name: '数据资产', exact: true }).click();
  await page.getByRole('button', { name: '数据源管理', exact: true }).click();
  await page.getByRole('heading', { name: '数据源管理' }).waitFor({ timeout: 15000 });

  // ========================================================================
  // 缺口2 — non MySQL/PostgreSQL (Hive) shows amber "暂未接入 Drift" notice,
  //         and does NOT show the skipDrift checkbox nor instance picker.
  // ========================================================================
  await page.getByRole('button', { name: '新建数据源', exact: true }).click();
  await page.getByText('选择要接入的数据源类型').waitFor({ timeout: 10000 });
  // select Hive type card then advance via「继续配置」button
  await page.getByText('Hive', { exact: true }).first().click();
  await page.getByRole('button', { name: '继续配置', exact: true }).click();
  await page.getByText('已选类型').waitFor({ timeout: 10000 });

  const hiveHasAmber = await page
    .getByText('该类型暂未接入 Drift 数据面')
    .isVisible()
    .catch(() => false);
  expect(hiveHasAmber, '缺口2: Hive 显示「该类型暂未接入 Drift 数据面」amber 提示');
  const hiveNoSkip = !(await page
    .getByText('暂不注册到 Drift 数据面')
    .isVisible()
    .catch(() => false));
  expect(hiveNoSkip, '缺口2: Hive 不显示 skipDrift 开关');

  // close modal — click the header X button (aria-label="关闭"), not the
  // backdrop (aria-label="关闭弹窗") which intercepts pointer events.
  await page.getByRole('button', { name: '关闭', exact: true }).first().click();
  await page.waitForTimeout(400);
  // ensure modal fully closed before reopening
  await page.getByText('选择要接入的数据源类型').waitFor({ state: 'hidden', timeout: 5000 });

  // ========================================================================
  // 缺口4 + 缺口1 — create a MySQL source with skipDrift=true, then the result
  //   modal should show "已跳过 Drift 注册" + the data source name.
  // ========================================================================
  await page.getByRole('button', { name: '新建数据源', exact: true }).click();
  await page.getByText('选择要接入的数据源类型').waitFor({ timeout: 10000 });
  await page.getByText('MySQL', { exact: true }).first().click();
  await page.getByRole('button', { name: '继续配置', exact: true }).click();
  await page.getByText('已选类型').waitFor({ timeout: 10000 });

  const skipDsName = `e2e-skip-${stamp}`;
  await page.getByPlaceholder('如 prod-mysql-trade').fill(skipDsName);
  await page.getByPlaceholder('10.20.30.101').fill('10.0.0.99');
  await page.getByPlaceholder('3306').fill('3306');
  await page.getByPlaceholder(/数据库名|database|schema/i).first().fill('e2edb');
  await page.getByPlaceholder('root').fill('root');
  await page.getByPlaceholder('••••••').fill('pw');

  // MySQL shows the skipDrift checkbox (缺口4 present)
  const mysqlHasSkip = await page
    .getByText('暂不注册到 Drift 数据面')
    .isVisible()
    .catch(() => false);
  expect(mysqlHasSkip, '缺口4: MySQL 显示「暂不注册到 Drift 数据面」开关');

  // toggle skipDrift ON
  await page.getByText('暂不注册到 Drift 数据面').click();
  await page.waitForTimeout(200);
  // after toggling, the instance picker should be hidden (showDriftSection false)
  const pickerHidden = !(await page
    .getByText('Drift 实例', { exact: false })
    .first()
    .isVisible()
    .catch(() => false));
  expect(pickerHidden, '缺口4: 勾选 skipDrift 后实例多选区隐藏');

  // submit
  await page.getByRole('button', { name: '创建数据源', exact: true }).click();
  // result modal (缺口1)
  await page.getByRole('heading', { name: '数据源已创建' }).waitFor({ timeout: 15000 });
  const resultShowsName = await page.getByText(skipDsName).isVisible().catch(() => false);
  expect(resultShowsName, `缺口1: 结果弹窗显示数据源名 ${skipDsName}`);
  const resultSkipMsg = await page
    .getByText(/已跳过 Drift 注册|跳过 Drift/)
    .first()
    .isVisible()
    .catch(() => false);
  expect(resultSkipMsg, '缺口1/4: 结果弹窗显示「已跳过 Drift 注册」');
  // close result modal
  await page.getByRole('button', { name: '完成', exact: true }).click();
  await page.waitForTimeout(400);

  // ========================================================================
  // 缺口1 (registration summary) — create a MySQL source WITHOUT skipDrift.
  //   registerWithDrift runs (auto-routing, fails 401 against the dev Drift
  //   which has no valid token). The result modal must show the Drift
  //   registration block. We capture the created source id via the page's
  //   network response so we can seed a binding via API for 缺口5 below.
  // ========================================================================
  // capture the create response to learn the new data source id
  const createRespPromise = page.waitForResponse(
    (r) => r.url().includes('/api/v1/metadata/data-sources') && r.request().method() === 'POST',
    { timeout: 15000 },
  );
  await page.getByRole('button', { name: '新建数据源', exact: true }).click();
  await page.getByText('选择要接入的数据源类型').waitFor({ timeout: 10000 });
  await page.getByText('MySQL', { exact: true }).first().click();
  await page.getByRole('button', { name: '继续配置', exact: true }).click();
  await page.getByText('已选类型').waitFor({ timeout: 10000 });

  const bindDsName = `e2e-bind-${stamp}`;
  await page.getByPlaceholder('如 prod-mysql-trade').fill(bindDsName);
  await page.getByPlaceholder('10.20.30.101').fill('10.0.0.98');
  await page.getByPlaceholder('3306').fill('3306');
  await page.getByPlaceholder(/数据库名|database|schema/i).first().fill('e2edb');
  await page.getByPlaceholder('root').fill('root');
  await page.getByPlaceholder('••••••').fill('pw');
  // skipDrift OFF (default) so registerWithDrift runs
  await page.getByRole('button', { name: '创建数据源', exact: true }).click();
  const createResp = await createRespPromise;
  const createBody = await createResp.json();
  const newDsId = createBody?.data?.dataSource?.id;
  console.log(`created bind-test source: id=${newDsId} name=${bindDsName}`);

  await page.getByRole('heading', { name: '数据源已创建' }).waitFor({ timeout: 15000 });
  const resultShowsName2 = await page.getByText(bindDsName).isVisible().catch(() => false);
  expect(resultShowsName2, `缺口1: 结果弹窗显示数据源名 ${bindDsName}`);
  // result modal shows the Drift registration block (registered:false + message)
  const resultHasDriftBlock = await page
    .getByText(/Drift 注册|已跳过 Drift 注册|已注册到/)
    .first()
    .isVisible()
    .catch(() => false);
  expect(resultHasDriftBlock, '缺口1: 结果弹窗展示 Drift 注册状态区块');
  await page.getByRole('button', { name: '完成', exact: true }).click();
  await page.waitForTimeout(400);

  // ========================================================================
  // 缺口1 (per-instance bindings detail) — seed a binding via the real API
  //   (POST register), which runs registerWithDrift and inserts a binding row
  //   with registerStatus. Then re-open the drawer to verify the per-instance
  //   detail row renders (same ✓/✗ pattern as the create-result modal).
  // ========================================================================
  if (newDsId) {
    const regRes = await page.request.post(
      `${baseURL.replace(/\/$/, '')}/api/v1/metadata/data-sources/${newDsId}/drift-bindings/drift-local`,
      { headers: { Authorization: `Bearer ${token}` }, failOnStatusCode: false },
    );
    const regBody = await regRes.json();
    console.log(`seeded binding for ${newDsId}: registered=${regBody?.data?.registered}`);
    const seedHasBinding =
      Array.isArray(regBody?.data?.bindings) && regBody.data.bindings.length > 0;
    expect(seedHasBinding, '缺口1: 补绑 API 返回 bindings 明细数组');
    if (seedHasBinding) {
      const b = regBody.data.bindings[0];
      expect(!!b.instanceId && typeof b.registered === 'boolean' && 'message' in b,
        '缺口1: binding 明细含 instanceId/registered/message 字段');
    }
  }

  // ========================================================================
  // 缺口5 — detail drawer of the MySQL source shows 「已绑定 Drift 实例」 block
  //   with the seeded binding row + 解绑 button + 补绑 panel toggle.
  // ========================================================================
  // find the card with our bindDsName and click it to open the drawer
  await page.getByText(bindDsName, { exact: true }).first().click();
  await page.getByText('已绑定 Drift 实例').waitFor({ timeout: 15000 });
  expect(true, '缺口5: 详情抽屉显示「已绑定 Drift 实例」区块');

  // the seeded binding row (drift-local) with a 解绑 button
  const bindingRowVisible = await page.getByText('本地drift', { exact: false }).first().isVisible().catch(() => false);
  expect(bindingRowVisible, '缺口5: 已绑定实例行显示（本地drift）');
  // binding status badge (已注册/注册失败/注册中)
  const statusBadge = await page.getByText(/已注册|注册失败|注册中/, { exact: true }).first().isVisible().catch(() => false);
  expect(statusBadge, '缺口5: 绑定行显示注册状态徽章');

  const unbindBtn = page.getByRole('button', { name: '解绑', exact: true });
  const hasUnbind = await unbindBtn.first().isVisible().catch(() => false);
  expect(hasUnbind, '缺口5: 已绑定实例行显示「解绑」按钮');

  // 补绑 panel toggle button present
  const addBindBtn = page.getByRole('button', { name: /\+ 补绑 Drift 实例/ });
  const hasAddBind = await addBindBtn.isVisible().catch(() => false);
  expect(hasAddBind, '缺口5: 显示「+ 补绑 Drift 实例」按钮');

  // expand the 补绑 panel (verifies the toggle works)
  if (hasAddBind) {
    await addBindBtn.click();
    await page.waitForTimeout(300);
    const panelOpen = await page.getByText('选择要补绑的 Drift 实例').isVisible().catch(() => false);
    expect(panelOpen, '缺口5: 点击「+ 补绑」展开补绑选择面板');
  }

  // test 解绑: click it, expect the binding row to disappear
  if (hasUnbind) {
    const bindingCountBefore = await page.getByText('本地drift', { exact: false }).count();
    await unbindBtn.first().click();
    await page.waitForTimeout(1500);
    const bindingCountAfter = await page.getByText('本地drift', { exact: false }).count();
    expect(
      bindingCountAfter < bindingCountBefore,
      `缺口5: 解绑后绑定行减少 (${bindingCountBefore} → ${bindingCountAfter})`,
    );
  }

  // close drawer
  await page.keyboard.press('Escape');
  await page.waitForTimeout(300);

  const failed = results.filter((r) => !r.ok);
  console.log(`\n--- drift-binding summary: ${results.length - failed.length}/${results.length} passed ---`);
  if (failed.length) {
    console.log('FAILED:', failed.map((f) => f.label).join(' | '));
    process.exitCode = 1;
  } else {
    console.log('ok - all drift-binding UI checks passed');
  }
} catch (err) {
  console.error('drift-binding test crashed:', err);
  await page.screenshot({ path: 'output/drift-binding-failure.png' }).catch(() => {});
  process.exitCode = 1;
} finally {
  await browser.close();
}
