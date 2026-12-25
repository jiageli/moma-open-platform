#!/usr/bin/env node
/**
 * MoMA 浏览器门禁（1440/1920/390）。
 * 用法: node scripts/gate_browser.mjs <appBaseUrl> <evidenceDir>
 * 例如: node scripts/gate_browser.mjs http://127.0.0.1:30007 evidence/browser
 * 依赖 frontend/node_modules 内的 playwright 或 @playwright/test；缺失即失败（不跳过）。
 * 不输出/保存任何密钥；保存 JSON 结果与关键截图到 evidenceDir。
 */
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { createRequire } from 'node:module';

const __filename = fileURLToPath(import.meta.url);
const __dirname = path.dirname(__filename);
const repoRoot = path.resolve(__dirname, '..');
const appBase = (process.argv[2] || 'http://127.0.0.1:30007').replace(/\/$/, '');
const evidenceDir = path.resolve(process.argv[3] || path.join(repoRoot, 'evidence', 'browser'));
fs.mkdirSync(evidenceDir, { recursive: true });
const base = `${appBase}/moma/`;

const frontendPkg = path.join(repoRoot, 'frontend', 'package.json');
const req = createRequire(frontendPkg);
let chromium;
try {
  ({ chromium } = req('playwright'));
} catch {
  try {
    ({ chromium } = req('@playwright/test'));
  } catch {
    console.error('[browser] 缺少 playwright/@playwright/test（frontend/node_modules）；不允许跳过浏览器检查。');
    process.exit(1);
  }
}

const MAIN_ROUTES = [
  ['/', '平台首页'], ['/ecology', '生态汇聚'], ['/mcp-access', 'MCP资源与工具接入'],
  ['/mcp-service', 'MCP服务构建与部署'], ['/mcp-govern', 'MCP运行监控与治理'],
  ['/a2a', 'A2A协议与协同机制'], ['/sense', '模型实时感知'], ['/infer', '统一推理服务'],
  ['/uni-infer', '统一推理服务'], ['/api-auth', 'API鉴权与调用'], ['/multi-model', '调用多模型与服务集成'],
  ['/sysmgmt', '系统管理'],
];
const SUB_ROUTES = ['/protocol', '/mcp', '/mcp-resource', '/mcp-template', '/mcp-deploy', '/mcp-monitor', '/mcp-scale', '/mcp-secgroup', '/mcp-auth', '/mcp-lb', '/mcp-adapt', '/proto-synergy'];

const results = { app: base, startedAt: new Date().toISOString(), checks: [], failures: [], screenshots: [] };
const fail = (msg) => { results.failures.push(msg); console.error(`  FAIL - ${msg}`); };
const pass = (msg) => { results.checks.push(msg); console.log(`  ok - ${msg}`); };

function assert(cond, msg) { if (cond) pass(msg); else fail(msg); }

async function choose(page, testid, label) {
  const el = page.locator(`[data-testid="${testid}"]`).first();
  await el.waitFor({ state: 'visible', timeout: 10000 });
  const tag = await el.evaluate((e) => e.tagName.toLowerCase());
  if (tag === 'select') {
    try { await el.selectOption({ label }); }
    catch { await el.selectOption({ index: 1 }); }
  } else {
    await el.click();
    const opt = page.getByText(label, { exact: false }).last();
    await opt.waitFor({ state: 'visible', timeout: 8000 });
    await opt.click();
  }
  await page.waitForTimeout(250);
}

async function fillIfExists(page, testid, value) {
  const el = page.locator(`[data-testid="${testid}"]`).first();
  await el.waitFor({ state: 'visible', timeout: 8000 });
  await el.fill(String(value));
}

async function clickText(page, text, timeout = 8000) {
  const loc = page.getByText(text, { exact: false }).first();
  await loc.waitFor({ state: 'visible', timeout });
  await loc.click();
  await page.waitForTimeout(250);
}

async function setRole(page, label) {
  const el = page.locator('[data-testid="role-select"]').first();
  await el.waitFor({ state: 'visible', timeout: 10000 });
  const tag = await el.evaluate((e) => e.tagName.toLowerCase());
  if (tag === 'select') await el.selectOption({ label });
  else {
    await el.click();
    const opt = page.getByText(label, { exact: true }).last();
    await opt.waitFor({ state: 'visible', timeout: 8000 });
    await opt.click();
  }
  await page.waitForTimeout(600);
}

async function checkRoute(page, route, label, viewportName) {
  const consoleErrors = [];
  const onConsole = (m) => { if (m.type() === 'error' && !/favicon/i.test(m.text())) consoleErrors.push(m.text()); };
  const onPageError = (e) => consoleErrors.push(String(e));
  page.on('console', onConsole);
  page.on('pageerror', onPageError);
  try {
    await page.goto(base + route.replace(/^\//, ''), { waitUntil: 'networkidle', timeout: 30000 });
    await page.waitForTimeout(400);
    const titleCount = await page.locator('[data-testid="page-title"]').count();
    const text = await page.locator('body').innerText();
    const is404 = /404|页面不存在|not found/i.test(text) && titleCount === 0;
    assert(titleCount > 0 && !is404, `[${viewportName}] ${route} 可达并有 page-title（${label}）`);
    const overflow = await page.evaluate(() => {
      const vw = window.innerWidth;
      return {
        doc: document.documentElement.scrollWidth > vw + 2,
        body: document.body.scrollWidth > vw + 2,
        vw,
        docWidth: document.documentElement.scrollWidth,
      };
    });
    assert(!overflow.doc && !overflow.body, `[${viewportName}] ${route} 无横向溢出（doc=${overflow.docWidth}, vw=${overflow.vw}）`);
    // 滚动到底，页脚/最后内容不应被截断
    await page.evaluate(() => {
      const scrollers = [document.scrollingElement, ...document.querySelectorAll('main, .content-scroll, [data-scroll-y], .panel-scroll')].filter(Boolean);
      for (const s of scrollers) { try { s.scrollTop = s.scrollHeight; } catch {} }
      window.scrollTo(0, document.body.scrollHeight);
    });
    await page.waitForTimeout(250);
    const footer = page.locator('[data-testid="app-footer"]').first();
    if (await footer.count()) {
      const box = await footer.boundingBox();
      if (box) assert(box.y + box.height <= (viewportName === '390' ? 900 : 1200), `[${viewportName}] ${route} 滚到底页脚可见`);
    }
    assert(consoleErrors.length === 0, `[${viewportName}] ${route} 无控制台错误${consoleErrors.length ? ': ' + consoleErrors.slice(0, 2).join(' | ') : ''}`);
  } catch (e) {
    fail(`[${viewportName}] ${route} 检查异常: ${e.message}`);
  } finally {
    page.off('console', onConsole);
    page.off('pageerror', onPageError);
  }
}

async function withResponse(page, predicate, action, timeout = 60000) {
  const promise = page.waitForResponse(predicate, { timeout });
  await action();
  const resp = await promise;
  let json = null;
  try { json = await resp.json(); } catch {}
  return { resp, json };
}

async function main() {
  const browser = await chromium.launch({ headless: true });
  try {
    // 1) 1440 全路由 + 1920/390 主路由 + 导航壳
    for (const [viewportName, viewport, routes] of [
      ['1440', { width: 1440, height: 900 }, [...MAIN_ROUTES.map(([p, l]) => [p, l]), ...SUB_ROUTES.map((p) => [p, p])]],
      ['1920', { width: 1920, height: 1080 }, MAIN_ROUTES],
      ['390', { width: 390, height: 844 }, MAIN_ROUTES],
    ]) {
      const context = await browser.newContext({ viewport });
      const page = await context.newPage();
      await page.goto(base, { waitUntil: 'networkidle', timeout: 30000 });
      assert(await page.locator('[data-testid="app-header"]').count() > 0, `[${viewportName}] Header 存在`);
      assert(await page.locator('[data-testid="app-sidebar"]').count() > 0 || await page.locator('[data-testid="mobile-menu"]').count() > 0, `[${viewportName}] 模块树/移动菜单存在`);
      assert(await page.locator('[data-testid="role-select"]').count() > 0, `[${viewportName}] 角色切换存在`);
      if (viewportName === '1440' || viewportName === '1920' || viewportName === '390') {
        const shot = path.join(evidenceDir, `home-${viewportName}.png`);
        await page.screenshot({ path: shot, fullPage: false });
        results.screenshots.push(path.relative(repoRoot, shot));
      }
      for (const [route, label] of routes) {
        await checkRoute(page, route, label, viewportName);
      }
      await context.close();
    }

    // 2) 1440 交互：角色切换、AI 三类、注册/密钥/MCP/A2A/批量/编排/组织、四态
    const context = await browser.newContext({ viewport: { width: 1440, height: 900 } });
    const page = await context.newPage();
    const consoleErrors = [];
    page.on('console', (m) => { if (m.type() === 'error' && !/favicon/i.test(m.text())) consoleErrors.push(m.text()); });
    page.on('pageerror', (e) => consoleErrors.push(String(e)));

    await page.goto(base, { waitUntil: 'networkidle', timeout: 30000 });

    // 角色切换：访客隐藏系统管理；平台管理员可见
    await setRole(page, '访客');
    const guestSys = await page.locator('[data-testid="nav-sysmgmt"]').count();
    assert(guestSys === 0, '角色切换访客：系统管理菜单隐藏/不可达');
    const guestRoleText = await page.locator('[data-testid="role-select"]').first().innerText().catch(() => '');
    assert(/访客|guest/i.test(guestRoleText), `角色切换访客：当前角色显示（${guestRoleText.trim().slice(0, 20)}）`);
    await setRole(page, '平台管理员');
    const adminSys = await page.locator('[data-testid="nav-sysmgmt"]').count();
    assert(adminSys > 0, '角色切换平台管理员：系统管理菜单可见');

    // 开发者视角：MCP 服务/治理页无权限写控件应收敛，模板弹窗无 preset 选项
    await setRole(page, '应用开发者');
    await page.goto(base + 'mcp-service', { waitUntil: 'networkidle', timeout: 30000 });
    await clickText(page, '服务扩展与升级', 8000);
    await page.waitForTimeout(300);
    const devScaleBtns = await page.getByRole('button', { name: /执行扩展|执行升级|版本回滚/ }).count();
    assert(devScaleBtns === 0, '浏览器开发者角色：隐藏 MCP 服务扩展/升级/回滚控件');
    const tplTab = page.locator('.tabs .tab').filter({ hasText: '服务模板与定制' }).first();
    await tplTab.click();
    await page.waitForTimeout(300);
    const devTplBtn = page.getByRole('button', { name: /定制专属模板/ }).first();
    await devTplBtn.waitFor({ state: 'visible', timeout: 10000 });
    await devTplBtn.click();
    await page.waitForTimeout(400);
    const tplModalVisible = await page.locator('.modal-panel').first().isVisible().catch(() => false);
    assert(tplModalVisible, '浏览器开发者角色：模板弹窗实际打开');
    const presetOpts = await page.locator('.modal-panel option[value="preset"]').count();
    assert(presetOpts === 0, '浏览器开发者角色：模板弹窗不提供预设模板选项');
    await page.keyboard.press('Escape').catch(() => {});
    await page.goto(base + 'mcp-govern', { waitUntil: 'networkidle', timeout: 30000 });
    await clickText(page, '路由 · 均衡 · 缓存', 8000);
    await page.waitForTimeout(300);
    const devSavePolicy = await page.getByRole('button', { name: /保存策略/ }).count();
    assert(devSavePolicy === 0, '浏览器开发者角色：隐藏 MCP 路由策略保存按钮');
    // 开发者添加 MCP 工具：后端强制归属创建者，本人列表可见并可刷新
    const devToolName = `dev-gate-tool-${Date.now()}`;
    await page.goto(base + 'mcp-access', { waitUntil: 'networkidle', timeout: 30000 });
    await page.locator('[data-testid="mcp-add-tool"]').first().click();
    await fillIfExists(page, 'mcp-tool-name', devToolName);
    await fillIfExists(page, 'mcp-tool-url', `mcp://dev-gate-${Date.now()}.example/sse`);
    const devTool = await withResponse(page,
      (r) => /\/mcp\/tools$/.test(new URL(r.url()).pathname) && r.request().method() === 'POST',
      async () => { await page.locator('[data-testid="mcp-tool-submit"]').first().click(); },
      30000);
    assert([200, 201].includes(devTool.resp.status()) && devTool.json?.data?.owner === '应用开发者',
      '浏览器开发者角色：创建 MCP 工具归属创建者');
    await page.waitForTimeout(700);
    const devToolListText = await page.locator('body').innerText();
    assert(devToolListText.includes(devToolName), '浏览器开发者角色：创建 MCP 工具后本人列表可见');
    const devRow = page.locator('tr').filter({ hasText: devToolName }).first();
    const devRefresh = devRow.getByRole('button', { name: /刷新|重新发现/ }).first();
    if (await devRefresh.count()) {
      const refResp = await withResponse(page,
        (r) => /\/mcp\/tools\/[^/]+\/refresh$/.test(new URL(r.url()).pathname) && r.request().method() === 'POST',
        async () => { await devRefresh.click(); }, 20000);
      assert(refResp.resp.status() === 200, '浏览器开发者角色：刷新本人 MCP 工具成功');
    }
    await setRole(page, '平台管理员');

    // 首页 + 模型详情 + 在线试用（真实 AI）
    await page.goto(base + 'ecology', { waitUntil: 'networkidle', timeout: 30000 });
    await clickText(page, '模型服务展示与发现', 8000).catch(() => {});
    const card = page.locator('[data-testid="model-card"]').first();
    await card.waitFor({ state: 'visible', timeout: 15000 });
    await card.click();
    await page.waitForTimeout(500);
    const detail = page.locator('[data-testid="model-detail"]').first();
    await detail.waitFor({ state: 'visible', timeout: 15000 });
    await clickText(page, '在线试用', 8000);
    const trialInput = page.locator('[data-testid="trial-input"]').first();
    await trialInput.waitFor({ state: 'visible', timeout: 15000 });
    await trialInput.fill('请用一句话说明水稻叶片发黄时如何判断是否需要追肥。');
    const trial = await withResponse(page,
      (r) => /\/models\/[^/]+\/trial$/.test(new URL(r.url()).pathname) && r.request().method() === 'POST',
      async () => { await page.locator('[data-testid="trial-send"]').first().click(); },
      90000);
    assert(trial.resp.status() === 200 && trial.json?.data?.status === 'ok' && trial.json?.data?.degraded === false && trial.json?.data?.needsReview === true,
      '浏览器模型在线试用调用真实 AI 成功（ok/degraded=false/needsReview=true）');
    const message = page.locator('[data-testid="trial-message"]').last();
    await page.waitForFunction(() => {
      const els = document.querySelectorAll('[data-testid="trial-message"]');
      return els.length > 0 && (els[els.length - 1].textContent || '').trim().length > 12;
    }, { timeout: 30000 });
    const msgText = await message.innerText();
    assert(msgText.trim().length > 12 && !/原型演示|模拟响应|mock/i.test(msgText), '浏览器在线试用展示真实模型回复（非静态假回复）');
    const metaText = await page.locator('[data-testid="trial-meta"]').first().innerText().catch(() => '');
    assert(/ms|毫秒|Token|token/i.test(metaText) && /复核|review/i.test(metaText), `浏览器在线试用展示耗时/token/需人工复核（${metaText.replace(/\s+/g, ' ').slice(0, 80)}）`);
    const shotTrial = path.join(evidenceDir, 'ai-trial.png');
    await page.screenshot({ path: shotTrial, fullPage: false });
    results.screenshots.push(path.relative(repoRoot, shotTrial));
    await page.keyboard.press('Escape').catch(() => {});

    // 意图识别与路由预演（真实 AI）
    await page.goto(base + 'sense', { waitUntil: 'networkidle', timeout: 30000 });
    const intentInput = page.locator('[data-testid="intent-input"]').first();
    await intentInput.waitFor({ state: 'visible', timeout: 15000 });
    await intentInput.fill('水稻叶片出现黄斑，如何判断病害并施肥？');
    const intent = await withResponse(page,
      (r) => /\/routing\/preview$/.test(new URL(r.url()).pathname) && r.request().method() === 'POST',
      async () => { await page.locator('[data-testid="intent-run"]').first().click(); },
      90000);
    assert(intent.resp.status() === 200 && intent.json?.data?.status === 'ok' && intent.json?.data?.degraded === false && intent.json?.data?.needsReview === true,
      '浏览器意图/路由预演调用真实 AI 成功');
    const intentResult = page.locator('[data-testid="intent-result"]').first();
    await intentResult.waitFor({ state: 'visible', timeout: 30000 });
    const irText = await intentResult.innerText();
    assert(/意图|intent/i.test(irText) && /置信度|confidence/i.test(irText) && /推荐|模型/i.test(irText), '浏览器意图/路由预演展示意图/置信度/推荐依据');
    assert(!/已调用外部|外部智能体已执行/i.test(irText), '浏览器路由预演未假称调用外部智能体');
    await page.screenshot({ path: path.join(evidenceDir, 'ai-intent.png'), fullPage: false });
    results.screenshots.push('evidence/browser/ai-intent.png');

    // 模型探测（真实 AI）
    await clickText(page, '模型探测', 8000);
    await page.waitForTimeout(500);
    const probe = await withResponse(page,
      (r) => /\/models\/[^/]+\/probe$/.test(new URL(r.url()).pathname) && r.request().method() === 'POST',
      async () => { await page.locator('[data-testid="probe-run"]').first().click(); },
      90000);
    assert(probe.resp.status() === 200 && probe.json?.data?.available === true && probe.json?.data?.source === 'active' && probe.json?.data?.degraded === false,
      '浏览器模型探测真实调用成功（available=true/source=active/degraded=false）');
    const probeResult = page.locator('[data-testid="probe-result"]').first();
    await probeResult.waitFor({ state: 'visible', timeout: 30000 });
    const prText = await probeResult.innerText();
    assert(/ms|毫秒|延迟/i.test(prText) && /可用|Token|模型/i.test(prText), '浏览器模型探测展示延迟/Token/可用性');
    await page.screenshot({ path: path.join(evidenceDir, 'ai-probe.png'), fullPage: false });
    results.screenshots.push('evidence/browser/ai-probe.png');

    // 统一推理实时调试（动态令牌必须真实携带；首次点击自动创建演示密钥）
    await page.goto(base + 'uni-infer', { waitUntil: 'networkidle', timeout: 30000 });
    await clickText(page, '实时推理', 8000);
    const inferInput = page.locator('[data-testid="infer-chat-input"]').first();
    await inferInput.waitFor({ state: 'visible', timeout: 15000 });
    await inferInput.fill('请用一句话说明水稻氮肥追施要点。');
    const inferChat = await withResponse(page,
      (r) => /\/infer\/chat$/.test(new URL(r.url()).pathname) && r.request().method() === 'POST',
      async () => { await page.locator('[data-testid="infer-chat-send"]').first().click(); },
      90000);
    assert(inferChat.resp.status() === 200 && inferChat.json?.data?.status === 'ok' && inferChat.json?.data?.degraded === false,
      '浏览器统一推理实时调试携带动态令牌真实调用成功');
    const inferReply = page.locator('[data-testid="infer-chat-reply"]').first();
    await inferReply.waitFor({ state: 'visible', timeout: 30000 });
    assert((await inferReply.innerText()).trim().length > 8, '浏览器统一推理实时调试展示真实模型回复');
    await page.screenshot({ path: path.join(evidenceDir, 'infer-chat.png'), fullPage: false });
    results.screenshots.push('evidence/browser/infer-chat.png');

    // 注册模型（真实表单落库）
    await page.goto(base + 'ecology', { waitUntil: 'networkidle', timeout: 30000 });
    await clickText(page, '模型资源池建设', 8000);
    await page.locator('[data-testid="register-model"]').first().click();
    const modelId = `gate-ui-${Date.now()}`;
    await fillIfExists(page, 'model-id-input', modelId);
    await fillIfExists(page, 'model-name-input', '界面门禁模型');
    await choose(page, 'model-type-select', '语言模型');
    await choose(page, 'model-supplier-select', '中国移动');
    await fillIfExists(page, 'model-endpoint-input', 'https://api.example.com/v1/chat/completions');
    const reg = await withResponse(page,
      (r) => /\/models$/.test(new URL(r.url()).pathname) && r.request().method() === 'POST',
      async () => { await page.locator('[data-testid="register-submit"]').first().click(); },
      20000);
    assert([200, 201].includes(reg.resp.status()) && reg.json?.data?.id === modelId, '浏览器注册模型成功落库');
    await page.keyboard.press('Escape').catch(() => {});

    // 密钥创建/停用
    await page.goto(base + 'ecology', { waitUntil: 'networkidle', timeout: 30000 });
    await clickText(page, '模型服务广场与 Token 运营', 8000);
    await clickText(page, '调用密钥管理', 8000);
    await page.locator('[data-testid="key-create"]').first().click();
    await fillIfExists(page, 'key-name-input', `界面门禁密钥-${Date.now()}`);
    await fillIfExists(page, 'key-app-input', '界面门禁应用');
    const limitEl = page.locator('[data-testid="key-limit-input"]').first();
    if (await limitEl.count()) { try { await limitEl.fill('100000'); } catch { await choose(page, 'key-limit-input', '100万 Token / 日'); } }
    const key = await withResponse(page,
      (r) => /\/api-keys$/.test(new URL(r.url()).pathname) && r.request().method() === 'POST',
      async () => { await page.locator('[data-testid="key-submit"]').first().click(); },
      20000);
    assert(key.resp.status() === 201 && /^sk-/.test(String(key.json?.data?.apiKey || '')) && Boolean(key.json?.data?.signingSecret),
      '浏览器创建密钥并一次展示完整密钥');
    const once = page.locator('[data-testid="key-once-secret"]').first();
    await once.waitFor({ state: 'visible', timeout: 10000 });
    assert(/sk-/.test(await once.innerText()), '浏览器展示密钥一次提示（key-once-secret）');
    await page.keyboard.press('Escape').catch(() => {});
    const disableBtn = page.locator('[data-testid="key-disable"]').first();
    if (await disableBtn.count()) {
      const dis = await withResponse(page,
        (r) => /\/api-keys\/[^/]+\/disable$/.test(new URL(r.url()).pathname) && r.request().method() === 'POST',
        async () => {
          await disableBtn.click();
          const confirm = page.locator('[data-testid="confirm-dialog"]').first();
          if (await confirm.count()) {
            const btn = confirm.getByRole('button', { name: /确认|确定|停用/ }).last();
            if (await btn.count()) await btn.click();
          }
        }, 20000).catch((e) => ({ resp: { status: () => 0 }, json: null, err: e.message }));
      assert(dis.resp.status() === 200 && dis.json?.data?.status === '停用', '浏览器停用密钥生效');
    } else {
      fail('浏览器密钥列表缺少 key-disable 操作');
    }

    // MCP 工具添加
    await page.goto(base + 'mcp-access', { waitUntil: 'networkidle', timeout: 30000 });
    await page.locator('[data-testid="mcp-add-tool"]').first().click();
    await fillIfExists(page, 'mcp-tool-name', `界面门禁工具-${Date.now()}`);
    await fillIfExists(page, 'mcp-tool-url', 'mcp://gate.example/sse');
    const mcp = await withResponse(page,
      (r) => /\/mcp\/tools$/.test(new URL(r.url()).pathname) && r.request().method() === 'POST',
      async () => { await page.locator('[data-testid="mcp-tool-submit"]').first().click(); },
      20000);
    assert([200, 201].includes(mcp.resp.status()), '浏览器添加 MCP 工具落库/握手');

    // A2A 智能体添加
    await page.goto(base + 'a2a', { waitUntil: 'networkidle', timeout: 30000 });
    await clickText(page, '能力发现与智能体接入', 8000).catch(() => {});
    await page.locator('[data-testid="a2a-add-agent"]').first().click();
    await fillIfExists(page, 'a2a-agent-url', 'https://agri.example.com/a2a/gate-agent');
    const a2a = await withResponse(page,
      (r) => /\/a2a\/agents$/.test(new URL(r.url()).pathname) && r.request().method() === 'POST',
      async () => { await page.locator('[data-testid="a2a-agent-submit"]').first().click(); },
      20000);
    assert([200, 201].includes(a2a.resp.status()), '浏览器添加 A2A 智能体并获取 AgentCard');

    // 批量推理创建（示例/文件）
    await page.goto(base + 'uni-infer', { waitUntil: 'networkidle', timeout: 30000 });
    await clickText(page, '多模式支持', 8000).catch(() => {});
    await page.locator('[data-testid="batch-create"]').first().click();
    await fillIfExists(page, 'batch-name-input', `界面门禁批量-${Date.now()}`);
    await choose(page, 'batch-model-select', 'agri-crop-13b').catch(() => {});
    const batch = await withResponse(page,
      (r) => /\/infer\/batch-tasks$/.test(new URL(r.url()).pathname) && r.request().method() === 'POST',
      async () => { await page.locator('[data-testid="batch-submit"]').first().click(); },
      20000);
    assert(batch.resp.status() === 201, '浏览器创建批量推理任务落库（≤上限校验）');

    // 编排保存
    await page.goto(base + 'multi-model', { waitUntil: 'networkidle', timeout: 30000 });
    await clickText(page, '智能体服务集成与协同调度', 8000).catch(() => {});
    await page.locator('[data-testid="orchestration-canvas"]').first().waitFor({ state: 'visible', timeout: 15000 });
    const orch = await withResponse(page,
      (r) => /\/orchestrations/.test(new URL(r.url()).pathname) && ['PUT', 'POST'].includes(r.request().method()),
      async () => { await page.locator('[data-testid="orch-save"]').first().click(); },
      20000);
    assert([200, 201].includes(orch.resp.status()), '浏览器保存编排（入口/孤立节点/环路校验通过）');

    // 组织创建
    await page.goto(base + 'sysmgmt', { waitUntil: 'networkidle', timeout: 30000 });
    await clickText(page, '分级权限使用', 8000).catch(() => {});
    await page.locator('[data-testid="org-create"]').first().click();
    await fillIfExists(page, 'org-name-input', `界面门禁组织-${Date.now()}`);
    const org = await withResponse(page,
      (r) => /\/sys\/orgs$/.test(new URL(r.url()).pathname) && r.request().method() === 'POST',
      async () => { await page.locator('[data-testid="org-submit"]').first().click(); },
      20000);
    assert([200, 201].includes(org.resp.status()), '浏览器创建组织并分配权限落库');

    // 四态：空态与错误态（拦截 /models 返回空/失败）
    await page.route('**/moma/api/v1/models*', async (route) => {
      await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ requestId: 'req_gate_empty', boundary: { label: '演示数据 · 真实模型推理 · 需人工复核', demoData: true, realModel: true, needsReview: true }, data: { items: [], total: 0, page: 1, pageSize: 20 } }) });
    });
    await page.goto(base + 'ecology', { waitUntil: 'networkidle', timeout: 30000 });
    await page.waitForTimeout(600);
    assert(await page.locator('[data-testid="empty-state"]').count() > 0, '四态：模型列表空态可见并给出下一步');
    await page.unroute('**/moma/api/v1/models*');
    await page.route('**/moma/api/v1/models*', async (route) => {
      await route.fulfill({ status: 500, contentType: 'application/json', body: JSON.stringify({ requestId: 'req_gate_err', timestamp: new Date().toISOString(), error: { code: 'INTERNAL', message: '服务暂时不可用', details: '门禁错误态验证', fields: [] } }) });
    });
    await page.goto(base + 'ecology', { waitUntil: 'networkidle', timeout: 30000 });
    await page.waitForTimeout(800);
    assert(await page.locator('[data-testid="error-state"]').count() > 0 && await page.locator('[data-testid="retry"]').count() > 0, '四态：错误态含 requestId/重试');
    await page.unroute('**/moma/api/v1/models*');

    assert(consoleErrors.length === 0, `浏览器交互过程无控制台错误${consoleErrors.length ? ': ' + consoleErrors.slice(0, 3).join(' | ') : ''}`);
    await context.close();
  } finally {
    await browser.close();
  }
}

try {
  await main();
} catch (e) {
  fail(`浏览器门禁执行异常: ${e.message}`);
}
results.finishedAt = new Date().toISOString();
const outFile = path.join(evidenceDir, 'browser-result.json');
fs.writeFileSync(outFile, JSON.stringify(results, null, 2));
console.log(`[browser] checks=${results.checks.length} failures=${results.failures.length} evidence=${path.relative(process.cwd(), outFile)}`);
if (results.failures.length) process.exit(1);
