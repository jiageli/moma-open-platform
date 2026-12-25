<script lang="ts">
  import { apiJson, listOf } from '../lib/api';
  import { role, toast } from '../lib/stores';
  import { isOps, isAdmin, canSysRead, canOperateMcp } from '../lib/permissions';
  import { errText, fmtDate, fmtNum, statusText } from '../lib/format';
  import RoutePreviewPanel from '../components/RoutePreviewPanel.svelte';
  import ProbePanel from '../components/ProbePanel.svelte';
  import RoutePrefEditor from '../components/RoutePrefEditor.svelte';
  import RateLimitPanel from '../components/RateLimitPanel.svelte';
  import RadarChart from '../components/RadarChart.svelte';
  import BarRows from '../components/BarRows.svelte';
  import Modal from '../components/Modal.svelte';
  import StatusTag from '../components/StatusTag.svelte';
  import EmptyState from '../components/EmptyState.svelte';
  import ErrorState from '../components/ErrorState.svelte';
  import LoadingState from '../components/LoadingState.svelte';
  import InputNumber from '../components/InputNumber.svelte';

  let { initialTab = 0 }: { initialTab?: number } = $props();
  const TABS = ['意图识别', '模型探测', '效果监控', '智能路由调度', '性能保障与故障转移', '数据隐私与安全合规', '用户限流管理', '服务架构支撑', '微服务功能规划与服务组件', '微服务调用关系与关键配置'];
  let activeTab = $state(Math.min(Math.max(initialTab, 0), TABS.length - 1));

  // ---------- intents ----------
  let intents = $state<any[]>([]);
  let intentsLoading = $state(true);
  let intentsError = $state('');
  let intentsRequestId = $state('');
  let intentModal = $state(false);
  let intentEditCode = $state('');
  let intentSaving = $state(false);
  let intentError = $state('');
  let intentForm = $state<any>({ code: '', name: '', description: '', targetCapability: '', backupCapability: '', enabled: true });
  let intentBusy = $state('');

  async function loadIntents() {
    intentsLoading = true; intentsError = ''; intentsRequestId = '';
    try { const res = await apiJson<any>('/intents?pageSize=100'); intents = listOf<any>(res.data); }
    catch (e: any) { intentsError = e?.message || '意图分类加载失败'; intentsRequestId = e?.requestId || ''; }
    finally { intentsLoading = false; }
  }
  $effect(() => { if (activeTab === 0) loadIntents(); });
  $effect(() => { $role; if (activeTab === 0) loadIntents(); });

  function openIntentCreate() {
    intentEditCode = '';
    intentForm = { code: '', name: '', description: '', targetCapability: '模型 · 农业大模型 72B', backupCapability: '模型 · 作物长势分析 13B', enabled: true };
    intentError = ''; intentModal = true;
  }
  function openIntentEdit(i: any) {
    intentEditCode = i.code;
    intentForm = { code: i.code, name: i.name || '', description: i.description || i.desc || '', targetCapability: i.targetCapability || i.target || '', backupCapability: i.backupCapability || i.backup || '', enabled: i.enabled !== false };
    intentError = ''; intentModal = true;
  }
  async function saveIntent() {
    intentError = '';
    if (!intentEditCode && !/^[A-Za-z0-9_-]+$/.test(intentForm.code.trim())) { intentError = '分类名称仅允许字母、数字、下划线和连字符'; return; }
    if (!intentForm.name.trim()) { intentError = '请填写分类说明'; return; }
    intentSaving = true;
    try {
      const body = {
        code: intentForm.code.trim(), name: intentForm.name.trim(), description: intentForm.description.trim(),
        targetCapability: intentForm.targetCapability.trim(), backupCapability: intentForm.backupCapability.trim(), enabled: Boolean(intentForm.enabled),
      };
      if (intentEditCode) await apiJson<any>(`/intents/${encodeURIComponent(intentEditCode)}`, 'PATCH', body);
      else await apiJson<any>('/intents', 'POST', body);
      toast(intentEditCode ? '意图分类已更新并生效' : '意图分类已新增并即时生效');
      intentModal = false;
      loadIntents();
    } catch (e: any) { intentError = errText(e); }
    finally { intentSaving = false; }
  }
  async function toggleIntent(i: any) {
    intentBusy = i.code;
    try {
      await apiJson<any>(`/intents/${encodeURIComponent(i.code)}/toggle`, 'POST', {});
      toast(`意图分类已${i.enabled ? '停用' : '启用'}`);
      loadIntents();
    } catch (e: any) { toast(errText(e), 'error'); }
    finally { intentBusy = ''; }
  }

  // ---------- effect monitoring ----------
  let models = $state<any[]>([]);
  let modelsLoading = $state(false);
  let modelsError = $state('');
  async function loadModels() {
    modelsLoading = true; modelsError = '';
    try { const res = await apiJson<any>('/models?pageSize=100'); models = listOf<any>(res.data); } catch (e: any) { modelsError = e?.message || '模型数据加载失败'; }
    finally { modelsLoading = false; }
  }
  $effect(() => { if (activeTab === 2 || activeTab === 4) loadModels(); });
  let avgScore = $derived(models.length ? Math.round(models.reduce((a, m) => a + Number(m.score || 0), 0) / models.length) : 0);
  let avgUptime = $derived(models.length ? (models.reduce((a, m) => a + Number(m.uptime || 0), 0) / models.length).toFixed(2) : '0');
  let lowScoreCount = $derived(models.filter((m) => Number(m.score || 0) < 80).length);
  let topModel = $derived([...models].sort((a, b) => Number(b.score || 0) - Number(a.score || 0))[0] || null);
  let topRadar = $derived(topModel ? {
    tech: Math.max(0, Math.min(100, Math.round(100 - Number(topModel.ttftMs || 120) / 10))),
    effect: Number(topModel.score || 0), safety: topModel.zdr ? 96 : 80, stability: Number(topModel.uptime || 0),
  } : { tech: 0, effect: 0, safety: 0, stability: 0 });

  // ---------- failover ----------
  let suppliers = $state<any[]>([]);
  let suppliersLoading = $state(false);
  let suppliersError = $state('');
  let failoverModel = $state('moma-agri-72b');
  let failoverSupplier = $state('');
  let failoverBusy = $state(false);
  let failoverResult = $state<any>(null);
  let failoverHistory = $state<any[]>([]);
  async function loadSuppliers() {
    suppliersLoading = true; suppliersError = '';
    try { const res = await apiJson<any>('/suppliers?pageSize=100'); suppliers = listOf<any>(res.data); if (!failoverSupplier && suppliers.length) failoverSupplier = suppliers[0].id; }
    catch (e: any) { suppliersError = e?.message || '供应商加载失败'; }
    finally { suppliersLoading = false; }
  }
  $effect(() => { if (activeTab === 4) loadSuppliers(); });
  $effect(() => { if (failoverModel && models.length && !models.some((m) => m.id === failoverModel)) failoverModel = models[0].id; });
  async function simulateFailover() {
    if (!isOps($role)) { toast('当前角色无故障演练权限', 'warning'); return; }
    if (!failoverModel || !failoverSupplier) { toast('请选择演练模型与故障供应商', 'warning'); return; }
    failoverBusy = true; failoverResult = null;
    try {
      const res = await apiJson<any>('/failover/simulate', 'POST', { modelId: failoverModel, failedSupplierId: failoverSupplier, reason: '故障转移演练' });
      failoverResult = res.data;
      failoverHistory = [{ ...res.data, at: new Date().toLocaleTimeString('zh-CN', { hour12: false }) }, ...failoverHistory].slice(0, 6);
      toast('故障转移演练已完成');
    } catch (e: any) { toast(errText(e), 'error'); }
    finally { failoverBusy = false; }
  }

  // ---------- privacy audit ----------
  let privacyAudits = $state<any[]>([]);
  let privacyLoading = $state(false);
  let privacyError = $state('');
  async function loadPrivacyAudits() {
    if (!canSysRead($role)) { privacyAudits = []; return; }
    privacyLoading = true; privacyError = '';
    try { const res = await apiJson<any>('/sys/audit?security=true&pageSize=20'); privacyAudits = listOf<any>(res.data); }
    catch (e: any) { privacyError = e?.message || '合规审计日志加载失败'; }
    finally { privacyLoading = false; }
  }
  $effect(() => { if (activeTab === 5) loadPrivacyAudits(); });

  // ---------- microservices & configs ----------
  let microservices = $state<any[]>([]);
  let msLoading = $state(false);
  let msError = $state('');
  let msPlane = $state('');
  let msQuery = $state('');
  async function loadMicroservices() {
    msLoading = true; msError = '';
    try { const res = await apiJson<any>('/microservices?pageSize=200'); microservices = listOf<any>(res.data); }
    catch (e: any) { msError = e?.message || '微服务清单加载失败'; }
    finally { msLoading = false; }
  }
  $effect(() => { if (activeTab === 7 || activeTab === 8) loadMicroservices(); });
  let filteredMs = $derived(microservices.filter((m) => {
    if (msPlane && m.plane !== msPlane) return false;
    const q = msQuery.trim().toLowerCase();
    if (q && !`${m.service} ${m.duty}`.toLowerCase().includes(q)) return false;
    return true;
  }));
  let controlCount = $derived(microservices.filter((m) => m.plane === '控制面').length);
  let dataCount = $derived(microservices.filter((m) => m.plane === '数据面').length);

  let configs = $state<any[]>([]);
  let configsLoading = $state(false);
  let configsError = $state('');
  let cfgModal = $state(false);
  let cfgRow = $state<any>(null);
  let cfgValue = $state<any>('');
  let cfgReason = $state('');
  let cfgSaving = $state(false);
  let cfgError = $state('');
  async function loadConfigs() {
    configsLoading = true; configsError = '';
    try { const res = await apiJson<any>('/configs'); configs = listOf<any>(res.data); }
    catch (e: any) { configsError = e?.message || '关键配置加载失败'; }
    finally { configsLoading = false; }
  }
  $effect(() => { if (activeTab === 9) loadConfigs(); });
  function openCfg(c: any) {
    if (!isAdmin($role)) { toast('当前角色仅可查看关键配置', 'warning'); return; }
    cfgRow = c; cfgValue = typeof c.value === 'object' ? JSON.stringify(c.value) : String(c.value);
    cfgReason = ''; cfgError = ''; cfgModal = true;
  }
  async function saveCfg() {
    if (!cfgRow) return;
    if (!cfgReason.trim()) { cfgError = '请填写变更原因（将写入审计）'; return; }
    let value: any = cfgValue;
    if (typeof cfgRow.value === 'number') {
      const n = Number(cfgValue); if (!Number.isFinite(n)) { cfgError = '当前配置项需为数字'; return; } value = n;
    } else if (typeof cfgRow.value === 'boolean') {
      value = String(cfgValue).toLowerCase() === 'true';
    } else if (cfgRow.value && typeof cfgRow.value === 'object') {
      try { value = JSON.parse(String(cfgValue)); } catch { cfgError = '配置值需为合法 JSON'; return; }
    }
    cfgSaving = true; cfgError = '';
    try {
      await apiJson<any>(`/configs/${encodeURIComponent(cfgRow.key)}`, 'PUT', { value, reason: cfgReason.trim() });
      toast('关键配置已更新并留痕');
      cfgModal = false;
      loadConfigs();
    } catch (e: any) { cfgError = errText(e); }
    finally { cfgSaving = false; }
  }
</script>

<div class="tabs">
  {#each TABS as t, i}
    <button class="tab {activeTab === i ? 'active' : ''}" type="button" onclick={() => (activeTab = i)}>{t}</button>
  {/each}
</div>

{#if activeTab === 0}
  <div class="card">
    <div class="steps">
      {#each [['请求接收', '消息 + 路由配置标识'], ['语义解析', '提取任务领域与复杂度'], ['一级路由', '判别智能体/模型/工具'], ['二级路由', '成本/效果/均衡选模型'], ['结果输出', '分类结果 + 置信度']] as [t, d], i}
        <div class="step-item {i < 3 ? 'done' : ''}"><div class="s-num">{i + 1}</div><div class="s-t">{t}</div><div class="s-d">{d}</div></div>
      {/each}
    </div>
  </div>
  <RoutePreviewPanel />
  <div class="card">
    <div class="card-head">
      <div><div class="card-title">意图识别分类配置</div><div class="card-sub">支持自定义添加、编辑与启停控制；分类 code 仅允许字母、数字、下划线、连字符</div></div>
      {#if isOps($role)}<button class="btn primary" type="button" onclick={openIntentCreate}>+ 自定义意图分类</button>{:else}<span class="tag">只读</span>{/if}
    </div>
    {#if intentsLoading}
      <LoadingState text="正在加载意图分类…" />
    {:else if intentsError}
      <ErrorState message={intentsError} requestId={intentsRequestId} onretry={loadIntents} />
    {:else if !intents.length}
      <EmptyState title="暂无意图分类" desc="新增自定义意图分类，配置目标能力与备选能力。" actionLabel={isOps($role) ? '自定义意图分类' : '刷新'} onaction={() => { if (isOps($role)) openIntentCreate(); else loadIntents(); }} />
    {:else}
      <div class="table-wrap"><table class="data-table" style="min-width:960px">
        <thead><tr><th>分类名称</th><th>分类说明</th><th>分类描述</th><th>目标能力</th><th>备选能力</th><th>启用</th><th>操作</th></tr></thead>
        <tbody>
          {#each intents as i}
            <tr>
              <td class="mono bold">{i.code}</td>
              <td>{i.name || '-'}</td>
              <td>{i.description || i.desc || '-'}</td>
              <td>{i.targetCapability || i.target || '-'}</td>
              <td>{i.backupCapability || i.backup || '-'}</td>
              <td><button class="switch {i.enabled !== false ? 'on' : ''}" type="button" role="switch" aria-checked={i.enabled !== false} aria-label={`启用意图分类 ${i.code}`} disabled={!isOps($role) || intentBusy === i.code} onclick={() => toggleIntent(i)}></button></td>
              <td class="actions">{#if isOps($role)}<button class="link-btn" type="button" onclick={() => openIntentEdit(i)}>编辑</button>{:else}<span class="small muted">只读</span>{/if}</td>
            </tr>
          {/each}
        </tbody>
      </table></div>
    {/if}
  </div>
{:else if activeTab === 1}
  <ProbePanel />
{:else if activeTab === 2}
  <div class="card">
    <div class="card-head"><div><div class="card-title">模型推理效果与服务质量</div><div class="card-sub">基于已纳管模型指标与评分的演示数据 · 2026-12；动态调整路由策略并持续验证，形成反馈闭环</div></div><button class="btn sm" type="button" onclick={loadModels} disabled={modelsLoading}>刷新</button></div>
    {#if modelsLoading}
      <LoadingState text="正在加载效果监控数据…" />
    {:else if modelsError}
      <ErrorState message={modelsError} onretry={loadModels} />
    {:else if !models.length}
      <EmptyState title="暂无模型效果数据" desc="模型资源池纳管模型后，将在此展示推理效果与服务质量。" />
    {:else}
      <div class="grid g4">
        <div class="stat"><div class="k">模型性能统计</div><div class="v">{models.length}<small>个模型</small></div><div class="d">稳定性 / 场景适配度 / 成本预判</div></div>
        <div class="stat"><div class="k">平均综合评分</div><div class="v">{avgScore}</div><div class="d">演示数据 · 2026-12</div></div>
        <div class="stat"><div class="k">平均可用性</div><div class="v">{avgUptime}<small>%</small></div><div class="d">30 秒内无重大中断</div></div>
        <div class="stat"><div class="k">低于 80 分模型</div><div class="v">{lowScoreCount}<small>个</small></div><div class="d">建议复评或下架评审</div></div>
      </div>
      <div class="grid g2">
        <div class="card" style="margin-top:0">
          <div class="card-title" style="font-size:15px">模型综合评分排行（演示数据）</div>
          <BarRows data={models.map((m) => ({ label: m.name, value: Number(m.score || 0) }))} unit="分" />
        </div>
        <div class="card" style="margin-top:0">
          <div class="card-head"><div class="card-title" style="font-size:15px">效果雷达 · {topModel?.name || '-'}</div><span class="tag orange">演示推导</span></div>
          <RadarChart scores={topRadar} />
        </div>
      </div>
      <div class="grid g3 tight">
        <div class="feature-card"><span class="feature-icon">▤</span><h4>模型性能统计</h4><p>稳定性 / 场景适配度 / 成本预判，用于动态调整路由策略。</p></div>
        <div class="feature-card"><span class="feature-icon">▣</span><h4>调用明细</h4><p>单请求追溯扣费、排查报错与密钥安全；可在使用统计中导出 CSV。</p></div>
        <div class="feature-card"><span class="feature-icon">⛨</span><h4>质量告警闭环</h4><p>阈值触发 / 处置留痕，持续验证调整效果，形成闭环优化迭代。</p></div>
      </div>
      <div class="alert warn" style="margin-bottom:0">反馈闭环：依托效果监控数据实时感知模型实际运行效果，动态调整路由策略与模型选择，持续验证调整效果，形成闭环优化迭代。以上指标为演示数据 · 2026-12。</div>
    {/if}
  </div>
{:else if activeTab === 3}
  <div class="card">
    <div class="grid g4 tight">
      <div class="feature-card"><span class="feature-icon">¥</span><h4>成本优先</h4><p>满足质量要求前提下优先选择成本最低的模型。</p></div>
      <div class="feature-card"><span class="feature-icon">✦</span><h4>效果优先</h4><p>优先保证生成效果与输出质量。</p></div>
      <div class="feature-card"><span class="feature-icon">⚖</span><h4>均衡模式</h4><p>在成本与效果之间动态权衡（默认）。</p></div>
      <div class="feature-card"><span class="feature-icon">⌖</span><h4>指定模型</h4><p>调用方直接指定特定模型，满足确定性场景。</p></div>
    </div>
    <div class="alert">供应商排序与筛选策略通过路由偏好保存并即时生效：延迟优先 / 价格优先 / 吞吐优先 / 平衡；支持白名单、黑名单与强制执行白名单。</div>
  </div>
  <RoutePrefEditor canEdit={isOps($role)} />
{:else if activeTab === 4}
  <div class="card">
    <div class="card-head"><div><div class="card-title">实时供应商健康度与故障转移演练</div><div class="card-sub">故障判定依据滑动时间窗口探测结果与真实调用成功率；支持供应商故障毫秒级切换备用供应商、主模型全部宕机时切换备用模型</div></div></div>
    {#if suppliersLoading}
      <LoadingState text="正在加载供应商健康度…" />
    {:else if suppliersError}
      <ErrorState message={suppliersError} onretry={loadSuppliers} />
    {:else if !suppliers.length}
      <EmptyState title="暂无供应商健康度数据" desc="纳管供应商后，将在此展示健康度与故障转移演练。" actionLabel="刷新" onaction={loadSuppliers} />
    {:else}
      <div class="row" style="align-items:flex-end;margin-bottom:12px">
        <div class="field" style="margin-bottom:0;min-width:220px"><label>演练模型</label><div class="select-wrap"><select class="select" aria-label="演练模型" bind:value={failoverModel}>{#each models as m}<option value={m.id}>{m.name}（{m.id}）</option>{/each}{#if !models.length}<option value={failoverModel}>{failoverModel}</option>{/if}</select></div></div>
        <div class="field" style="margin-bottom:0;min-width:200px"><label>模拟故障供应商</label><div class="select-wrap"><select class="select" aria-label="故障供应商" bind:value={failoverSupplier}>{#each suppliers as s}<option value={s.id}>{s.name}</option>{/each}</select></div></div>
        <button class="btn danger" type="button" onclick={simulateFailover} disabled={failoverBusy || !isOps($role)} title={!isOps($role) ? '当前角色仅只读查看故障转移' : '发起故障演练'}>
          {#if failoverBusy}<span class="spinner"></span>{/if}模拟主供应商故障
        </button>
        {#if !isOps($role)}<span class="small muted" style="padding-bottom:10px">当前角色只读，无法触发演练</span>{/if}
      </div>
      <div class="table-wrap">
        <table class="data-table" style="min-width:820px">
          <thead><tr><th>供应商</th><th>近 3 天可用性</th><th>TTFT</th><th>吞吐</th><th>当前角色</th><th>状态</th></tr></thead>
          <tbody>
            {#each suppliers as s, i}
              <tr>
                <td class="bold">{s.name}</td>
                <td>{s.uptime ?? '-'}%</td>
                <td class="cell-num">{s.ttftMs ?? s.ttft ?? '-'} ms</td>
                <td class="cell-num">{s.tps ?? '-'} t/s</td>
                <td>{#if i === 0}<span class="tag green">主供应商</span>{:else if i === 1}<span class="tag blue">备用供应商</span>{:else}<span class="tag">候选</span>{/if}</td>
                <td><StatusTag status={s.status} /></td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
      {#if failoverResult}
        <div class="alert ok" style="margin-top:12px">
          <div>
            <div><b>故障切换成功：</b>{failoverResult.fromSupplier || failoverSupplier} → {failoverResult.toSupplier || '-'} · 切换耗时 <b>{failoverResult.failoverMs ?? '-'} ms</b> · 客户端无感知：{failoverResult.clientAware === false || failoverResult.clientAware === '否' ? '是' : '否'} · 成功率 {failoverResult.successRate ?? '-'}%</div>
            <div class="small">记录 ID：{failoverResult.recordId || '-'} · 告警 ID：{failoverResult.alertId || '-'}（故障演练结果写入切换记录与告警）</div>
          </div>
        </div>
      {/if}
      {#if failoverHistory.length}
        <div class="divider"></div>
        <div class="small bold" style="margin-bottom:6px">本次会话切换记录</div>
        <div class="table-wrap"><table class="data-table compact"><thead><tr><th>时间</th><th>故障供应商</th><th>接管供应商</th><th>切换耗时</th><th>记录 ID</th></tr></thead><tbody>{#each failoverHistory as h}<tr><td>{h.at}</td><td>{h.fromSupplier || failoverSupplier}</td><td>{h.toSupplier || '-'}</td><td>{h.failoverMs ?? '-'} ms</td><td class="mono">{h.recordId || '-'}</td></tr>{/each}</tbody></table></div>
      {/if}
      <div class="grid g3 tight" style="margin-top:14px;margin-bottom:0">
        <div class="stat"><div class="k">故障转移时延</div><div class="v">&lt; 200<small>ms</small></div><div class="d">客户端零感知</div></div>
        <div class="stat"><div class="k">就近接入网点</div><div class="v">12<small>个</small></div><div class="d">分布式边缘数据面 · 演示数据</div></div>
        <div class="stat"><div class="k">实时可用性</div><div class="v">99.97<small>%</small></div><div class="d">过去 30 秒无重大中断 · 演示数据</div></div>
      </div>
      <div class="hint" style="margin-top:8px">故障转移时延与网点指标为演示数据 · 2026-12；上方演练结果来自后端故障转移接口真实记录。</div>
    {/if}
  </div>
{:else if activeTab === 5}
  <RoutePrefEditor mode="privacy" canEdit={isOps($role)} />
  <div class="card">
    <div class="card-head"><div><div class="card-title">合规审计日志</div><div class="card-sub">调用日志 / 密钥操作 / 权限变更 / 配置变更 · 安全日志检索</div></div><button class="btn sm" type="button" onclick={loadPrivacyAudits} disabled={privacyLoading || !canSysRead($role)}>{privacyLoading ? '刷新中…' : '刷新'}</button></div>
    {#if !canSysRead($role)}
      <div class="alert warn">当前角色无系统审计日志视图；合规设置以上方路由硬约束为主。</div>
    {:else if privacyLoading}
      <LoadingState text="正在加载合规审计日志…" />
    {:else if privacyError}
      <ErrorState message={privacyError} onretry={loadPrivacyAudits} />
    {:else if !privacyAudits.length}
      <EmptyState title="暂无安全审计记录" desc="发生密钥操作、权限变更、内容安全拦截或配置变更后，将在此留痕。" />
    {:else}
      <div class="table-wrap"><table class="data-table" style="min-width:860px" data-testid="privacy-audit-table">
        <thead><tr><th>时间</th><th>操作人</th><th>角色</th><th>模块</th><th>操作内容</th><th>结果</th><th>requestId</th></tr></thead>
        <tbody>{#each privacyAudits as a}<tr><td class="small">{fmtDate(a.occurredAt)}</td><td>{a.actor || '-'}</td><td>{a.role || '-'}</td><td>{a.module || '-'}</td><td>{a.content || a.action || '-'}</td><td><StatusTag status={a.result} /></td><td class="mono small">{a.requestId || '-'}</td></tr>{/each}</tbody>
      </table></div>
    {/if}
  </div>
{:else if activeTab === 6}
  <RateLimitPanel canEditOverride={isOps($role)} />
{:else if activeTab === 7}
  <div class="card">
    <div class="card-head"><div><div class="card-title">服务架构支撑</div><div class="card-sub">数控分离架构：控制面集中部署于中心云池，数据面部署于分布式边缘节点，业务主链路零阻塞</div></div><span class="tag orange">演示数据 · 2026-12</span></div>
    <div class="grid g2">
      <div class="card" style="margin-top:0;background:var(--color-bg-surface)">
        <div class="card-title" style="font-size:15px">控制面</div>
        <p class="small muted" style="margin-top:6px">集中部署于中心云池，负责路由策略计算、账号与密钥管理、计量计费与全局监控；通过异步同步下发模型权重表与密钥校验规则。</p>
        <div class="tag-row" style="margin-top:8px">{#each microservices.filter((m) => m.plane === '控制面').slice(0, 5) as m}<span class="tag blue">{m.service}</span>{/each}</div>
      </div>
      <div class="card" style="margin-top:0;background:var(--color-bg-surface)">
        <div class="card-title" style="font-size:15px">数据面</div>
        <p class="small muted" style="margin-top:6px">部署于分布式边缘节点，就近完成鉴权、智能路由、协议转换与流式传输，实现业务主链路零阻塞。</p>
        <div class="tag-row" style="margin-top:8px">{#each microservices.filter((m) => m.plane === '数据面').slice(0, 5) as m}<span class="tag cyan">{m.service}</span>{/each}</div>
      </div>
    </div>
    <div class="grid g3 tight">
      <div class="feature-card"><span class="feature-icon">▣</span><h4>接入网关</h4><p>请求接入、身份认证、协议适配、限流控制、路由转发与计量记录六项职责。</p></div>
      <div class="feature-card"><span class="feature-icon">⇄</span><h4>服务发现与配置管理</h4><p>微服务实例自动注册与动态寻址，集中化配置支持灰度发布与快速回滚。</p></div>
      <div class="feature-card"><span class="feature-icon">⇡</span><h4>弹性伸缩与运行监测</h4><p>按实时负载自动扩缩容，监测实例数 / 请求量 / 时延 / 错误率 / 资源占用率。</p></div>
    </div>
    <div class="grid g3 tight" style="margin-bottom:0">
      <div class="stat"><div class="k">控制面微服务</div><div class="v">{controlCount}<small>个</small></div><div class="d">来自微服务清单接口</div></div>
      <div class="stat"><div class="k">数据面微服务</div><div class="v">{dataCount}<small>个</small></div><div class="d">来自微服务清单接口</div></div>
      <div class="stat"><div class="k">统一通信底座</div><div class="v" style="font-size:18px">HTTP / SSE</div><div class="d">统一封装与计量</div></div>
    </div>
  </div>
{:else if activeTab === 8}
  <div class="card">
    <div class="card-head"><div><div class="card-title">微服务功能规划与服务组件</div><div class="card-sub">按控制面与数据面两个功能平面规划微服务，职责清晰、故障域隔离</div></div><button class="btn sm" type="button" onclick={loadMicroservices} disabled={msLoading}>刷新</button></div>
    <div class="toolbar">
      <div class="filters">
        <input class="input sm wide" type="search" placeholder="搜索微服务名称或职责" aria-label="搜索微服务" bind:value={msQuery} />
        <div class="select-wrap"><select class="select sm" aria-label="功能平面筛选" bind:value={msPlane}><option value="">全部平面</option><option>控制面</option><option>数据面</option></select></div>
      </div>
      <span class="small muted">共 {filteredMs.length} / {microservices.length} 个组件</span>
    </div>
    {#if msLoading}
      <LoadingState text="正在加载微服务组件…" />
    {:else if msError}
      <ErrorState message={msError} onretry={loadMicroservices} />
    {:else if !filteredMs.length}
      <EmptyState title="暂无匹配的微服务组件" desc="调整功能平面筛选或搜索关键词。" actionLabel="清除筛选" onaction={() => { msQuery = ''; msPlane = ''; }} />
    {:else}
      <div class="table-wrap"><table class="data-table" style="min-width:780px">
        <thead><tr><th>功能平面</th><th>微服务</th><th>职责</th></tr></thead>
        <tbody>{#each filteredMs as m}<tr><td><span class="tag {m.plane === '控制面' ? 'blue' : 'cyan'}">{m.plane}</span></td><td class="mono bold">{m.service}</td><td>{m.duty}</td></tr>{/each}</tbody>
      </table></div>
    {/if}
  </div>
{:else if activeTab === 9}
  <div class="card">
    <div class="steps">
      {#each [['服务网关', '统一入口'], ['llm-api-service', '一级/二级路由'], ['调度中介', '并发控制与兜底'], ['安全审核', 'GAF 多模态审核'], ['协议适配', '供应商报文转换'], ['模型集群', '推理执行'], ['异步上报', '计量与数据同步']] as [t, d], i}
        <div class="step-item {i < 4 ? 'done' : ''}"><div class="s-num">{i + 1}</div><div class="s-t">{t}</div><div class="s-d">{d}</div></div>
      {/each}
    </div>
    <div class="card-head">
      <div><div class="card-title">关键配置项与超时重试策略</div><div class="card-sub">配置变更即时生效或审核后生效，全部变更留痕；写操作需运营人员或平台管理员权限</div></div>
      <button class="btn sm" type="button" onclick={loadConfigs} disabled={configsLoading}>刷新</button>
    </div>
    {#if configsLoading}
      <LoadingState text="正在加载关键配置…" />
    {:else if configsError}
      <ErrorState message={configsError} onretry={loadConfigs} />
    {:else if !configs.length}
      <EmptyState title="暂无关键配置项" desc="初始化系统配置后将在此展示超时、重试、容量与阈值配置。" actionLabel="刷新" onaction={loadConfigs} />
    {:else}
      <div class="table-wrap"><table class="data-table" style="min-width:900px" data-testid="config-table">
        <thead><tr><th>配置项</th><th>当前值</th><th>类别</th><th>说明</th><th>变更策略</th><th>更新人 / 时间</th><th>操作</th></tr></thead>
        <tbody>
          {#each configs as c}
            <tr>
              <td><div class="mono bold">{c.key}</div></td>
              <td class="bold">{typeof c.value === 'object' ? JSON.stringify(c.value) : String(c.value)}</td>
              <td><span class="tag blue">{c.category || '-'}</span></td>
              <td>{c.description || '-'}</td>
              <td class="small">{c.changePolicy || '-'}</td>
              <td class="small">{c.updatedBy || '-'}{#if c.updatedAt}<br />{fmtDate(c.updatedAt)}{/if}</td>
              <td class="actions"><button class="link-btn" type="button" disabled={!isAdmin($role)} title={!isAdmin($role) ? '当前角色只读' : '编辑配置'} onclick={() => openCfg(c)}>编辑</button></td>
            </tr>
          {/each}
        </tbody>
      </table></div>
      <div class="hint">推理类调用超时默认 30s，管理类调用超时默认 5s，重试 2 次 / 指数退避；探测频率按公开上线与灰度模型差异化配置。</div>
    {/if}
  </div>
{/if}

<Modal open={intentModal} title={intentEditCode ? '编辑意图识别分类' : '自定义意图识别分类'} onclose={() => { if (!intentSaving) intentModal = false; }} size="sm">
  <div class="field"><label>分类名称（code）<span class="req">*</span></label><input class="input" aria-label="分类名称" placeholder="如：yield_forecast" bind:value={intentForm.code} disabled={intentSaving || !!intentEditCode} /></div>
  <div class="field"><label>分类说明<span class="req">*</span></label><input class="input" aria-label="分类说明" placeholder="如：农业知识问答" bind:value={intentForm.name} disabled={intentSaving} /></div>
  <div class="field"><label>分类描述</label><input class="input" aria-label="分类描述" placeholder="辅助识别模型理解边界" bind:value={intentForm.description} disabled={intentSaving} /></div>
  <div class="field"><label>目标能力</label><input class="input" aria-label="目标能力" placeholder="模型 · 农业大模型 72B" bind:value={intentForm.targetCapability} disabled={intentSaving} /></div>
  <div class="field"><label>备选能力</label><input class="input" aria-label="备选能力" placeholder="模型 · 作物长势分析 13B" bind:value={intentForm.backupCapability} disabled={intentSaving} /></div>
  <div class="switch-row"><div><div class="st">启用该分类</div><div class="sd">停用后不参与意图识别路由规则</div></div><button class="switch {intentForm.enabled ? 'on' : ''}" type="button" role="switch" aria-checked={intentForm.enabled} aria-label="启用意图分类" disabled={intentSaving} onclick={() => (intentForm.enabled = !intentForm.enabled)}></button></div>
  {#if intentError}<div class="alert err">{intentError}</div>{/if}
  {#snippet footer()}
    <button class="btn" type="button" onclick={() => (intentModal = false)} disabled={intentSaving}>取消</button>
    <button class="btn primary" type="button" onclick={saveIntent} disabled={intentSaving}>{#if intentSaving}<span class="spinner"></span>{/if}保存分类</button>
  {/snippet}
</Modal>

<Modal open={cfgModal} title={cfgRow ? `编辑关键配置 · ${cfgRow.key}` : '编辑关键配置'} onclose={() => { if (!cfgSaving) cfgModal = false; }} size="sm">
  {#if cfgRow}
    <div class="kv" style="margin-bottom:10px"><span class="k">配置项</span><span class="v mono">{cfgRow.key}</span><span class="k">说明</span><span class="v">{cfgRow.description || '-'}</span><span class="k">变更策略</span><span class="v">{cfgRow.changePolicy || '-'}</span><span class="k">当前值</span><span class="v bold">{typeof cfgRow.value === 'object' ? JSON.stringify(cfgRow.value) : String(cfgRow.value)}</span></div>
  {/if}
  <div class="field"><label>新值<span class="req">*</span></label>
    {#if cfgRow && typeof cfgRow.value === 'boolean'}
      <div class="select-wrap"><select class="select" aria-label="新值" bind:value={cfgValue}><option value="true">true</option><option value="false">false</option></select></div>
    {:else}
      <input class="input" aria-label="新值" bind:value={cfgValue} disabled={cfgSaving} />
    {/if}
    <div class="hint">{#if cfgRow && typeof cfgRow.value === 'number'}该配置项为数值类型，请输入合法数字。{:else if cfgRow && typeof cfgRow.value === 'object'}请输入合法 JSON。{/if}</div>
  </div>
  <div class="field"><label>变更原因<span class="req">*</span></label><textarea class="textarea" rows="2" aria-label="变更原因" placeholder="填写变更原因（将写入审计）" bind:value={cfgReason}></textarea></div>
  {#if cfgError}<div class="alert err">{cfgError}</div>{/if}
  {#snippet footer()}
    <button class="btn" type="button" onclick={() => (cfgModal = false)} disabled={cfgSaving}>取消</button>
    <button class="btn primary" type="button" onclick={saveCfg} disabled={cfgSaving}>{#if cfgSaving}<span class="spinner"></span>{/if}保存配置</button>
  {/snippet}
</Modal>
