<script lang="ts">
  import { apiJson, listOf } from '../lib/api';
  import { role, toast } from '../lib/stores';
  import { canOperateMcp, isOps } from '../lib/permissions';
  import { errText, fmtDate } from '../lib/format';
  import Modal from '../components/Modal.svelte';
  import ConfirmDialog from '../components/ConfirmDialog.svelte';
  import StatusTag from '../components/StatusTag.svelte';
  import EmptyState from '../components/EmptyState.svelte';
  import ErrorState from '../components/ErrorState.svelte';
  import LoadingState from '../components/LoadingState.svelte';
  import InputNumber from '../components/InputNumber.svelte';

  let { initialTab = 0 }: { initialTab?: number } = $props();
  const TABS = ['服务模板与定制', '服务部署与启动', '服务扩展与升级'];
  let activeTab = $state(Math.min(Math.max(initialTab, 0), TABS.length - 1));
  let canMcp = $derived(canOperateMcp($role));
  let canOperateServices = $derived(isOps($role));
  function canOperateTemplate(t: any) { return canMcp && (isOps($role) || (t.owner === '应用开发者' && t.kind !== 'preset')); }

  // templates
  let templates = $state<any[]>([]);
  let templatesLoading = $state(true);
  let templatesError = $state('');
  let templatesRequestId = $state('');
  let scenario = $state('种植监测');
  let tplModal = $state(false);
  let tplSaving = $state(false);
  let tplError = $state('');
  let tplForm = $state<any>({ name: '', scenario: '种植监测', kind: 'custom', description: '', sensorEndpoints: '', tempC: 26, humidity: 75, soilMoisture: '22%~28%', collectInterval: '5m', alertRule: '连续2次越限触发分级告警' });
  let rollbackTpl = $state<any>(null);
  let rollbackLoading = $state(false);

  async function loadTemplates() {
    templatesLoading = true; templatesError = ''; templatesRequestId = '';
    try { const res = await apiJson<any>('/mcp/templates?pageSize=100'); templates = listOf<any>(res.data); }
    catch (e: any) { templatesError = e?.message || '服务模板加载失败'; templatesRequestId = e?.requestId || ''; }
    finally { templatesLoading = false; }
  }
  $effect(() => { $role; loadTemplates(); });

  const SCENARIOS = ['种植监测', '水肥管理', '病虫害防治', '气象预警'];
  let shownTemplates = $derived(templates.filter((t) => !scenario || t.scenario === scenario));

  function openTplModal() {
    if (!canMcp) return;
    tplForm = { name: '', scenario, kind: 'custom', description: '', sensorEndpoints: '', tempC: 26, humidity: 75, soilMoisture: '22%~28%', collectInterval: '5m', alertRule: '连续2次越限触发分级告警' };
    tplError = ''; tplModal = true;
  }
  async function submitTemplate() {
    if (!tplForm.name.trim()) { tplError = '请填写模板名称'; return; }
    tplSaving = true; tplError = '';
    try {
      await apiJson<any>('/mcp/templates', 'POST', {
        name: tplForm.name.trim(), scenario: tplForm.scenario, kind: tplForm.kind, description: tplForm.description.trim(),
        sensorEndpoints: String(tplForm.sensorEndpoints || '').split(/[,，]/).map((s) => s.trim()).filter(Boolean),
        thresholds: { tempC: Number(tplForm.tempC), humidity: Number(tplForm.humidity), soilMoisture: tplForm.soilMoisture },
        collectInterval: tplForm.collectInterval, alertRule: tplForm.alertRule.trim(),
      });
      toast('服务模板已保存，可复用部署');
      tplModal = false;
      loadTemplates();
    } catch (e: any) { tplError = errText(e); }
    finally { tplSaving = false; }
  }
  async function doRollbackTemplate() {
    if (!rollbackTpl) return;
    rollbackLoading = true;
    try {
      await apiJson<any>(`/mcp/templates/${encodeURIComponent(rollbackTpl.id)}/rollback`, 'POST', { value: rollbackTpl.version, reason: '回退至历史稳定版本' });
      toast('模板已回退至上一历史版本');
      rollbackTpl = null;
      loadTemplates();
    } catch (e: any) { toast(errText(e), 'error'); }
    finally { rollbackLoading = false; }
  }

  // deployments
  let deployments = $state<any[]>([]);
  let depLoading = $state(true);
  let depError = $state('');
  let depRequestId = $state('');
  let depModal = $state(false);
  let depSaving = $state(false);
  let depErrorMsg = $state('');
  let depForm = $state<any>({ name: '', templateId: '', mode: 'batch', order: 'concurrent' });
  let depDetail = $state<any>(null);
  let depDetailLoading = $state(false);
  let depCancel = $state<{ open: boolean; row: any; loading: boolean }>({ open: false, row: null, loading: false });

  async function loadDeployments() {
    depLoading = true; depError = ''; depRequestId = '';
    try { const res = await apiJson<any>('/mcp/deployments?pageSize=100'); deployments = listOf<any>(res.data); }
    catch (e: any) { depError = e?.message || '部署任务加载失败'; depRequestId = e?.requestId || ''; }
    finally { depLoading = false; }
  }
  $effect(() => { $role; loadDeployments(); });

  function openDeploy(tplId = '', name = '') {
    if (!canMcp) return;
    depForm = { name, templateId: tplId || '', mode: 'batch', order: 'concurrent' };
    depErrorMsg = ''; depModal = true;
  }
  async function submitDeploy() {
    depErrorMsg = '';
    if (!depForm.templateId) { depErrorMsg = '资源校验未通过：请先选择服务模板（缺失模板/服务资源禁止启动）'; return; }
    if (!depForm.name.trim()) { depErrorMsg = '请填写部署任务名称'; return; }
    depSaving = true;
    try {
      await apiJson<any>('/mcp/deployments', 'POST', {
        name: depForm.name.trim(), templateId: depForm.templateId, mode: depForm.mode, order: depForm.order,
        serviceIds: [], initConfig: {},
      });
      toast('部署任务已创建');
      depModal = false;
      loadDeployments();
    } catch (e: any) { depErrorMsg = errText(e); }
    finally { depSaving = false; }
  }
  async function viewDeployment(row: any) {
    depDetail = row; depDetailLoading = true;
    try {
      const res = await apiJson<any>(`/mcp/deployments/${encodeURIComponent(row.id)}`);
      depDetail = { ...row, ...(res.data || {}) };
    } catch { depDetail = row; }
    finally { depDetailLoading = false; }
  }
  async function doCancelDeployment() {
    if (!depCancel.row) return;
    depCancel = { ...depCancel, loading: true };
    try {
      await apiJson<any>(`/mcp/deployments/${encodeURIComponent(depCancel.row.id)}/cancel`, 'POST', {});
      toast('部署任务已取消');
      depCancel = { open: false, row: null, loading: false };
      loadDeployments();
    } catch (e: any) {
      toast(errText(e), 'error');
      depCancel = { ...depCancel, loading: false };
    }
  }

  // scale
  let serviceId = $state('svc-miaoqing');
  let instances = $state(50);
  let cpuCores = $state(16);
  let autoScale = $state(true);
  let scaleType = $state<'horizontal' | 'vertical'>('horizontal');
  let scaleBusy = $state(false);
  let upgradeVersion = $state('v2.4');
  let upgradeStrategy = $state('灰度试点');
  let grayRatio = $state(10);
  let upgradeBusy = $state(false);
  let rollbackBusy = $state(false);
  let confirmRollback = $state(false);
  let scaleResult = $state<any>(null);
  let serviceOptions = $derived([...new Set(deployments.map((d) => d.serviceId).filter(Boolean))]);
  $effect(() => { if (serviceOptions.length && !serviceOptions.includes(serviceId)) serviceId = serviceOptions[0]; });

  async function doScale() {
    scaleBusy = true; scaleResult = null;
    try {
      const res = await apiJson<any>(`/mcp/services/${encodeURIComponent(serviceId)}/scale`, 'POST', {
        type: scaleType, instances: Number(instances), cpuCores: Number(cpuCores), autoScale,
      });
      scaleResult = res.data;
      toast('扩展任务已提交，低峰时段执行');
      loadDeployments();
    } catch (e: any) { toast(errText(e), 'error'); }
    finally { scaleBusy = false; }
  }
  async function doUpgrade() {
    if (!upgradeVersion.trim()) { toast('请填写升级目标版本', 'warning'); return; }
    upgradeBusy = true; scaleResult = null;
    try {
      const res = await apiJson<any>(`/mcp/services/${encodeURIComponent(serviceId)}/upgrade`, 'POST', {
        version: upgradeVersion.trim(), strategy: upgradeStrategy, grayRatio: Number(grayRatio) / 100,
      });
      scaleResult = res.data;
      toast('版本升级任务已提交');
      loadDeployments();
    } catch (e: any) { toast(errText(e), 'error'); }
    finally { upgradeBusy = false; }
  }
  async function doRollbackService() {
    rollbackBusy = true; scaleResult = null;
    try {
      const res = await apiJson<any>(`/mcp/services/${encodeURIComponent(serviceId)}/rollback`, 'POST', { value: 'previous', reason: '回滚至上一稳定版本' });
      scaleResult = res.data;
      toast('服务版本已回滚至上一稳定版本');
      confirmRollback = false;
      loadDeployments();
    } catch (e: any) { toast(errText(e), 'error'); confirmRollback = false; }
    finally { rollbackBusy = false; }
  }
</script>

<div class="tabs">
  {#each TABS as t, i}
    <button class="tab {activeTab === i ? 'active' : ''}" type="button" onclick={() => (activeTab = i)}>{t}</button>
  {/each}
</div>

{#if activeTab === 0}
  <div class="card">
    <div class="card-head">
      <div><div class="card-title">服务模板库与定制</div><div class="card-sub">预设标准化服务模板与自定义参数配置，适配农业场景；模板版本化管理，支持回退；预设模板须经审核发布，自定义模板仅创建者可见</div></div>
      {#if canMcp}<button class="btn primary" type="button" onclick={openTplModal}>+ 定制专属模板</button>{:else}<span class="tag">只读</span>{/if}
    </div>
    <div class="subtabs">
      {#each SCENARIOS as s}
        <button class="subtab {scenario === s ? 'active' : ''}" type="button" onclick={() => (scenario = s)}>{s}</button>
      {/each}
    </div>
    {#if templatesLoading}
      <LoadingState text="正在加载服务模板…" />
    {:else if templatesError}
      <ErrorState message={templatesError} requestId={templatesRequestId} onretry={loadTemplates} />
    {:else if !shownTemplates.length}
      <EmptyState title="该场景暂无模板" desc="可定制专属模板，保存后用于服务部署。" actionLabel={canMcp ? '定制专属模板' : '刷新'} onaction={() => { if (canMcp) openTplModal(); else loadTemplates(); }} />
    {:else}
      <div class="grid g3 tight">
        {#each shownTemplates as t (t.id)}
          <div class="feature-card">
            <div class="row between"><span class="feature-icon">✦</span><StatusTag status={t.status || '已发布'} /></div>
            <h4>{t.name}</h4>
            <p>{t.description || '-'}</p>
            <div class="tag-row"><span class="tag blue">{t.scenario}</span><span class="tag cyan">{t.kind === 'preset' ? '预设模板' : '自定义'}</span><span class="tag">{t.version || 'v1.0'}</span></div>
            <div class="btn-row">
              {#if canMcp}<button class="btn sm primary" type="button" onclick={() => openDeploy(t.id, `部署 · ${t.name}`)}>用于部署</button>{/if}
              {#if canOperateTemplate(t)}<button class="btn sm" type="button" onclick={() => (rollbackTpl = t)}>回退历史版本</button>{/if}
            </div>
          </div>
        {/each}
      </div>
      <div class="alert" style="margin-top:12px">模板版本化管理：模板更新保留旧版本供历史查询，支持回退至任意历史版本，确保已上线智能体服务连续性；预设模板须经平台审核后发布，自定义模板仅创建者可见。</div>
    {/if}
  </div>

  <div class="card">
    <div class="card-head"><div><div class="card-title" style="font-size:15px">模板版本记录</div><div class="card-sub">{templates.length} 个模板 · 演示数据 · 2026-12</div></div><button class="btn sm" type="button" onclick={loadTemplates} disabled={templatesLoading}>刷新</button></div>
    {#if !templatesLoading && !templatesError && templates.length}
      <div class="table-wrap"><table class="data-table compact" style="min-width:760px">
        <thead><tr><th>模板 ID</th><th>名称</th><th>场景</th><th>类型</th><th>版本</th><th>状态</th><th>描述</th></tr></thead>
        <tbody>{#each templates as t}<tr><td class="mono">{t.id}</td><td class="bold">{t.name}</td><td>{t.scenario}</td><td>{t.kind === 'preset' ? '预设' : '自定义'}</td><td>{t.version || '-'}</td><td><StatusTag status={t.status || '-'} /></td><td>{t.description || '-'}</td></tr>{/each}</tbody>
      </table></div>
    {/if}
  </div>
{:else if activeTab === 1}
  <div class="card">
    <div class="steps">
      {#each [['资源与依赖校验', '不通过禁止启动'], ['部署编排', '顺序/并发执行'], ['一键/批量部署', '进度实时反馈'], ['自动初始化', '环境/依赖/参数/健康检查'], ['状态同步', '同步智能体管理视图']] as [t, d], i}
        <div class="step-item {i < 3 ? 'done' : ''}"><div class="s-num">{i + 1}</div><div class="s-t">{t}</div><div class="s-d">{d}</div></div>
      {/each}
    </div>
    <div class="toolbar">
      <div><div class="card-title">部署任务与进度</div><div class="card-sub">部署前自动完成资源与依赖校验，部署后执行环境准备、依赖配置、参数注入与健康检查</div></div>
      {#if canMcp}<button class="btn primary" type="button" onclick={() => openDeploy()} data-testid="mcp-deploy-create">+ 批量部署智能体</button>{:else}<span class="tag">只读</span>{/if}
    </div>
    {#if depLoading}
      <LoadingState text="正在加载部署任务…" />
    {:else if depError}
      <ErrorState message={depError} requestId={depRequestId} onretry={loadDeployments} />
    {:else if !deployments.length}
      <EmptyState title="暂无部署任务" desc="选择模板并创建一键/批量部署任务，实时查看进度与初始化报告。" actionLabel={canMcp ? '批量部署智能体' : '刷新'} onaction={() => { if (canMcp) openDeploy(); else loadDeployments(); }} />
    {:else}
      <div class="table-wrap" data-testid="mcp-deploy-list">
        <table class="data-table" style="min-width:860px">
          <thead><tr><th>部署清单</th><th>部署方式</th><th>编排策略</th><th>初始化</th><th>状态</th><th>进度</th><th>创建时间</th><th>操作</th></tr></thead>
          <tbody>
            {#each deployments as d (d.id)}
              <tr>
                <td class="bold">{d.name}<div class="small muted mono">{d.id}</div></td>
                <td>{d.mode === 'batch' ? '批量部署' : '一键部署'}</td>
                <td>{d.order === 'concurrent' ? '并发执行' : '顺序执行'}</td>
                <td class="small">{d.init || '环境/依赖/参数/健康检查'}</td>
                <td><StatusTag status={d.status} /></td>
                <td><div class="row" style="gap:6px"><div class="progress {d.status === '部署失败' ? 'error' : d.status === '部署成功' ? 'success' : ''}" style="min-width:66px"><i style="width:{Math.min(100, Number(d.progress || 0))}%"></i></div><span class="small">{d.progress ?? 0}%</span></div></td>
                <td class="small">{fmtDate(d.createdAt)}</td>
                <td class="actions">
                  <button class="link-btn" type="button" onclick={() => viewDeployment(d)}>查看报告</button>
                  {#if canMcp && ['待部署', '部署中'].includes(d.status)}<button class="link-btn danger" type="button" onclick={() => (depCancel = { open: true, row: d, loading: false })}>取消</button>{/if}
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    {/if}
  </div>
{:else if activeTab === 2}
  <div class="card">
    <div class="grid g3 tight">
      <div class="feature-card"><span class="feature-icon">⇥</span><h4>水平扩展</h4><p>增加智能体节点实现能力扩容（如新增 20 个作物长势分析节点），支持手动与按负载阈值自动扩展。</p></div>
      <div class="feature-card"><span class="feature-icon">⇡</span><h4>垂直扩展</h4><p>提升单节点算力，在灌浆期等关键生长期优化产量预估精度。</p></div>
      <div class="feature-card"><span class="feature-icon">⇄</span><h4>版本平滑升级</h4><p>为病虫害识别智能体新增识别能力，支持版本发布/切换/回滚与兼容性校验，灰度发布保障服务连续性。</p></div>
    </div>
    <div class="alert">异常处置：扩展失败自动释放已分配资源；升级中断自动恢复至升级前版本；版本回滚失败触发告警并人工介入。建议在低峰时段执行扩展与升级。</div>
    <div class="grid g2">
      <div class="card" style="margin-top:0">
        <div class="card-head"><div class="card-title" style="font-size:15px">当前实例规模与扩展</div></div>
        <div class="field"><label>目标服务 / 实例</label><div class="select-wrap"><select class="select" aria-label="目标服务" bind:value={serviceId}>
          {#each serviceOptions.length ? serviceOptions : ['svc-miaoqing'] as s}<option value={s}>{s}</option>{/each}
        </select></div></div>
        <div class="field"><label>扩展类型</label><div class="select-wrap"><select class="select" aria-label="扩展类型" bind:value={scaleType}><option value="horizontal">水平扩展（增加节点）</option><option value="vertical">垂直扩展（提升单节点算力）</option></select></div></div>
        {#if scaleType === 'horizontal'}
          <div class="field"><label>目标实例数（10–120）</label><InputNumber bind:value={instances} min={10} max={120} step={1} unit="个节点" label="目标实例数" /></div>
        {:else}
          <div class="field"><label>单节点 CPU 核数（4–128）</label><InputNumber bind:value={cpuCores} min={4} max={128} step={4} unit="核" label="CPU 核数" /></div>
        {/if}
        <div class="switch-row"><div><div class="st">按负载阈值自动扩展</div><div class="sd">负载上升自动增加供给，负载回落释放闲置资源</div></div><button class="switch {autoScale ? 'on' : ''}" type="button" role="switch" aria-checked={autoScale} aria-label="自动扩展" disabled={!canOperateServices} onclick={() => (autoScale = !autoScale)}></button></div>
        {#if canOperateServices}<button class="btn primary" type="button" onclick={doScale} disabled={scaleBusy}>{#if scaleBusy}<span class="spinner"></span>{/if}执行扩展</button>{:else}<span class="readonly-note">当前角色无扩展操作权限</span>{/if}
      </div>
      <div class="card" style="margin-top:0">
        <div class="card-head"><div class="card-title" style="font-size:15px">版本平滑升级与回滚</div></div>
        <div class="field"><label>目标版本<span class="req">*</span></label><input class="input" aria-label="目标版本" placeholder="如：v2.4" bind:value={upgradeVersion} disabled={!canOperateServices} /></div>
        <div class="field"><label>升级策略</label><div class="select-wrap"><select class="select" aria-label="升级策略" bind:value={upgradeStrategy} disabled={!canOperateServices}><option>灰度试点</option><option>放量</option><option>全量</option></select></div></div>
        <div class="field"><label>灰度比例（0–100%）</label><InputNumber bind:value={grayRatio} min={0} max={100} step={5} unit="%" label="灰度比例" disabled={!canOperateServices} /></div>
        <div class="steps">
          {#each ['v2.3 稳定运行', 'v2.4 灰度试点', 'v2.4 放量', 'v2.4 全量发布'] as t, i}
            <div class="step-item {i < 2 ? 'done' : ''}"><div class="s-num">{i + 1}</div><div class="s-t">{t}</div></div>
          {/each}
        </div>
        {#if canOperateServices}
          <div class="btn-row">
            <button class="btn primary" type="button" onclick={doUpgrade} disabled={upgradeBusy}>{#if upgradeBusy}<span class="spinner"></span>{/if}执行升级</button>
            <button class="btn" type="button" onclick={() => (confirmRollback = true)} disabled={rollbackBusy}>版本回滚</button>
          </div>
        {:else}<span class="readonly-note">当前角色无升级/回滚操作权限</span>{/if}
      </div>
    </div>
    {#if scaleResult}<div class="alert ok" style="margin-top:12px">操作结果：{scaleResult.status || scaleResult.message || '任务已提交'} {#if scaleResult.version}· 版本 {scaleResult.version}{/if} {#if scaleResult.instances}· 实例 {scaleResult.instances}{/if}</div>{/if}
  </div>
{/if}

<Modal open={tplModal} title="定制专属服务模板" onclose={() => { if (!tplSaving) tplModal = false; }} size="lg">
  <div class="form-grid">
    <div class="field"><label>模板名称<span class="req">*</span></label><input class="input" aria-label="模板名称" placeholder="如：特色作物专属监测模板" bind:value={tplForm.name} disabled={tplSaving} /></div>
    <div class="field"><label>应用场景</label><div class="select-wrap"><select class="select" aria-label="应用场景" bind:value={tplForm.scenario} disabled={tplSaving}>{#each SCENARIOS as s}<option>{s}</option>{/each}</select></div></div>
    <div class="field"><label>模板类型</label><div class="select-wrap"><select class="select" aria-label="模板类型" bind:value={tplForm.kind} disabled={tplSaving || !isOps($role)}><option value="custom">自定义模板</option>{#if isOps($role)}<option value="preset">预设模板</option>{/if}</select></div></div>
    <div class="field"><label>采集频率</label><div class="select-wrap"><select class="select" aria-label="采集频率" bind:value={tplForm.collectInterval} disabled={tplSaving}><option>5m</option><option>15m</option><option>1h</option></select></div></div>
    <div class="field" style="grid-column:1/-1"><label>模板描述</label><input class="input" aria-label="模板描述" bind:value={tplForm.description} disabled={tplSaving} /></div>
    <div class="field" style="grid-column:1/-1"><label>传感器数据接口（逗号分隔）</label><input class="input" aria-label="传感器数据接口" placeholder="mcp://agri.soil/sse, mcp://agri.weather/sse" bind:value={tplForm.sensorEndpoints} disabled={tplSaving} /></div>
    <div class="field"><label>温度阈值（℃）</label><InputNumber bind:value={tplForm.tempC} min={-40} max={80} step={1} unit="℃" label="温度阈值" disabled={tplSaving} /></div>
    <div class="field"><label>湿度阈值（%RH）</label><InputNumber bind:value={tplForm.humidity} min={0} max={100} step={1} unit="%RH" label="湿度阈值" disabled={tplSaving} /></div>
    <div class="field"><label>土壤墒情范围</label><input class="input" aria-label="土壤墒情范围" bind:value={tplForm.soilMoisture} disabled={tplSaving} /></div>
    <div class="field"><label>告警规则</label><input class="input" aria-label="告警规则" bind:value={tplForm.alertRule} disabled={tplSaving} /></div>
  </div>
  {#if tplError}<div class="alert err">{tplError}</div>{/if}
  {#snippet footer()}
    <button class="btn" type="button" onclick={() => (tplModal = false)} disabled={tplSaving}>取消</button>
    <button class="btn primary" type="button" onclick={submitTemplate} disabled={tplSaving}>{#if tplSaving}<span class="spinner"></span>{/if}保存为专属模板</button>
  {/snippet}
</Modal>

<Modal open={depModal} title="批量部署与启动" onclose={() => { if (!depSaving) depModal = false; }}>
  <div class="alert">部署前自动完成资源与依赖校验；缺少服务模板或服务资源时禁止启动。部署后执行环境准备、依赖配置、参数注入与健康检查。</div>
  <div class="form-grid">
    <div class="field"><label>部署任务名称<span class="req">*</span></label><input class="input" aria-label="部署任务名称" placeholder="如：批量部署 · 50 个地块苗情监测智能体" bind:value={depForm.name} disabled={depSaving} /></div>
    <div class="field"><label>服务模板<span class="req">*</span></label><div class="select-wrap"><select class="select" aria-label="服务模板" bind:value={depForm.templateId} disabled={depSaving}>
      <option value="">请选择模板（必选）</option>
      {#each templates as t}<option value={t.id}>{t.name}（{t.version}）</option>{/each}
    </select></div></div>
    <div class="field"><label>部署方式</label><div class="select-wrap"><select class="select" aria-label="部署方式" bind:value={depForm.mode} disabled={depSaving}><option value="batch">批量部署</option><option value="one">一键部署</option></select></div></div>
    <div class="field"><label>编排策略</label><div class="select-wrap"><select class="select" aria-label="编排策略" bind:value={depForm.order} disabled={depSaving}><option value="concurrent">并发执行（失败项可单独重试）</option><option value="sequential">顺序执行</option></select></div></div>
  </div>
  {#if !depForm.templateId}<div class="alert warn">资源校验：尚未选择服务模板，启动按钮已禁用。</div>{/if}
  {#if depErrorMsg}<div class="alert err">{depErrorMsg}</div>{/if}
  {#snippet footer()}
    <button class="btn" type="button" onclick={() => (depModal = false)} disabled={depSaving}>取消</button>
    <button class="btn primary" type="button" onclick={submitDeploy} disabled={depSaving || !depForm.templateId || !depForm.name.trim()}>{#if depSaving}<span class="spinner"></span>{/if}启动部署</button>
  {/snippet}
</Modal>

<Modal open={!!depDetail} title={depDetail ? `部署详情 · ${depDetail.name}` : '部署详情'} onclose={() => (depDetail = null)}>
  {#if depDetail}
    {#if depDetailLoading}<LoadingState text="正在读取部署详情…" />{/if}
    <div class="kv" style="margin-bottom:10px">
      <span class="k">任务 ID</span><span class="v mono">{depDetail.id}</span>
      <span class="k">服务 ID</span><span class="v mono">{depDetail.serviceId || '-'}</span>
      <span class="k">状态</span><span class="v"><StatusTag status={depDetail.status} /></span>
      <span class="k">进度</span><span class="v">{depDetail.progress ?? 0}%</span>
      <span class="k">创建时间</span><span class="v">{fmtDate(depDetail.createdAt)}</span>
      <span class="k">完成时间</span><span class="v">{depDetail.finishedAt ? fmtDate(depDetail.finishedAt) : '-'}</span>
    </div>
    <div class="progress" style="margin-bottom:10px"><i style="width:{Math.min(100, Number(depDetail.progress || 0))}%"></i></div>
    <div class="card" style="background:var(--color-bg-surface)">
      <div class="small bold" style="margin-bottom:6px">部署报告</div>
      {#if depDetail.report && Object.keys(depDetail.report).length}
        <div class="kv">{#each Object.entries(depDetail.report) as [k, v]}<span class="k">{k}</span><span class="v">{typeof v === 'object' ? JSON.stringify(v) : String(v)}</span>{/each}</div>
      {:else}
        <div class="small muted">暂无报告内容；初始化完成后将展示环境准备、依赖配置、参数注入与健康检查结果。</div>
      {/if}
    </div>
  {/if}
  {#snippet footer()}<button class="btn primary" type="button" onclick={() => (depDetail = null)}>关闭</button>{/snippet}
</Modal>

<ConfirmDialog open={depCancel.open} title="取消部署任务" danger confirmText={depCancel.loading ? '取消中…' : '确认取消'} loading={depCancel.loading}
  message={`确认取消部署任务「${depCancel.row?.name || ''}」？仅未开始或执行中的任务可取消。`}
  onconfirm={doCancelDeployment} oncancel={() => { if (!depCancel.loading) depCancel = { open: false, row: null, loading: false }; }} />

<ConfirmDialog open={confirmRollback} title="服务版本回滚" danger confirmText={rollbackBusy ? '回滚中…' : '确认回滚'} loading={rollbackBusy}
  message={`确认将服务 ${serviceId} 回滚至上一稳定版本？回滚失败将触发告警并转人工处理。`}
  onconfirm={doRollbackService} oncancel={() => { if (!rollbackBusy) confirmRollback = false; }} />

<ConfirmDialog open={!!rollbackTpl} title="模板版本回退" confirmText={rollbackLoading ? '回退中…' : '确认回退'} loading={rollbackLoading}
  message={`确认将模板「${rollbackTpl?.name || ''}」回退至上一历史版本？`}
  onconfirm={doRollbackTemplate} oncancel={() => { if (!rollbackLoading) rollbackTpl = null; }} />
