<script lang="ts">
  import { apiJson, listOf } from '../lib/api';
  import { role, toast } from '../lib/stores';
  import { isOps, canOperateMulti } from '../lib/permissions';
  import { errText, fmtNum } from '../lib/format';
  import ModelDetailDrawer from '../components/ModelDetailDrawer.svelte';
  import OrchestrationCanvas from '../components/OrchestrationCanvas.svelte';
  import SupplierWizard from '../components/SupplierWizard.svelte';
  import ConfirmDialog from '../components/ConfirmDialog.svelte';
  import StatusTag from '../components/StatusTag.svelte';
  import EmptyState from '../components/EmptyState.svelte';
  import ErrorState from '../components/ErrorState.svelte';
  import LoadingState from '../components/LoadingState.svelte';

  let { initialTab = 0 }: { initialTab?: number } = $props();
  const TABS = ['模型多样性及模态丰富性', '多推理框架适配', '多厂商模型集成', '智能体服务集成与协同调度'];
  let activeTab = $state(Math.min(Math.max(initialTab, 0), TABS.length - 1));

  let overview = $state<any>(null);
  let overviewLoading = $state(true);
  let overviewError = $state('');
  let models = $state<any[]>([]);
  let modelsLoading = $state(true);
  let modelsError = $state('');
  let suppliers = $state<any[]>([]);
  let suppliersLoading = $state(true);
  let suppliersError = $state('');

  async function loadOverview() {
    overviewLoading = true; overviewError = '';
    try { const res = await apiJson<any>('/multi-model/overview'); overview = res.data; }
    catch (e: any) { overviewError = e?.message || '多模型总览加载失败'; }
    finally { overviewLoading = false; }
  }
  async function loadModels() {
    modelsLoading = true; modelsError = '';
    try { const res = await apiJson<any>('/models?pageSize=100'); models = listOf<any>(res.data); }
    catch (e: any) { modelsError = e?.message || '模型列表加载失败'; }
    finally { modelsLoading = false; }
  }
  async function loadSuppliers() {
    suppliersLoading = true; suppliersError = '';
    try { const res = await apiJson<any>('/suppliers?pageSize=100'); suppliers = listOf<any>(res.data); }
    catch (e: any) { suppliersError = e?.message || '供应商列表加载失败'; }
    finally { suppliersLoading = false; }
  }
  $effect(() => { $role; loadOverview(); loadModels(); loadSuppliers(); });

  // tab0
  let mfQuery = $state('');
  let mfType = $state('');
  let mfVendor = $state('');
  let filteredModels = $derived(models.filter((m) => {
    if (mfType && (m.capabilityType || m.type) !== mfType) return false;
    if (mfVendor && (m.vendor || m.supplierId) !== mfVendor) return false;
    const q = mfQuery.trim().toLowerCase();
    if (q && !`${m.id} ${m.name} ${(m.tags || []).join(' ')}`.toLowerCase().includes(q)) return false;
    return true;
  }));
  let modelTypes = $derived([...new Set(models.map((m) => m.capabilityType || m.type).filter(Boolean))]);
  let modelVendors = $derived([...new Set(models.map((m) => m.vendor || m.supplierId).filter(Boolean))]);
  let detailOpen = $state(false);
  let detailModel = $state<any>(null);
  function openDetail(m: any) { detailModel = m; detailOpen = true; }

  // tab1
  const FRAMEWORK_CARDS = [
    { name: 'MindIE', desc: '适配插件封装请求转换、响应解析与异常映射' },
    { name: 'MindSpore', desc: '参数体系映射与流式协议统一封装' },
    { name: 'PaddlePaddle', desc: '兼容主流框架训练产出的模型服务' },
    { name: '开放标准接入', desc: '插件化扩展，新增框架不影响既有通道，转换附加耗时低毫秒级' },
  ];
  let frameworks = $derived(overview?.frameworks || []);

  // tab2
  let vendorQuery = $state('');
  let vendors = $derived((overview?.vendors?.length ? overview.vendors : suppliers).filter((v: any) => {
    const q = vendorQuery.trim().toLowerCase();
    if (!q) return true;
    return `${v.name} ${v.id} ${v.protocolTemplate || ''}`.toLowerCase().includes(q);
  }));
  let vendorConfirm = $state<{ open: boolean; sup: any; loading: boolean; error: string }>({ open: false, sup: null, loading: false, error: '' });
  let busyVendor = $state('');
  function askToggleVendor(s: any) {
    if (!isOps($role)) { toast('当前角色无厂商启停权限', 'warning'); return; }
    vendorConfirm = { open: true, sup: s, loading: false, error: '' };
  }
  async function toggleVendor() {
    if (!vendorConfirm.sup) return;
    vendorConfirm = { ...vendorConfirm, loading: true, error: '' };
    try {
      const target = vendorConfirm.sup.status === '启用' ? '停用' : '启用';
      const s = vendorConfirm.sup;
      await apiJson<any>(`/suppliers/${encodeURIComponent(s.id)}`, 'PATCH', {
        id: s.id, name: s.name, contact: s.contact, protocolTemplate: s.protocolTemplate, policy: s.policy,
        zdr: s.zdr, endpoint: s.endpoint, status: target,
      });
      toast(target === '停用' ? '供应商已停用，不参与路由，历史数据保留' : '供应商已启用');
      vendorConfirm = { open: false, sup: null, loading: false, error: '' };
      loadSuppliers(); loadOverview();
    } catch (e: any) { vendorConfirm = { ...vendorConfirm, loading: false, error: errText(e) }; }
  }

  // tab3
  let ranking = $derived(overview?.agentRanking || []);
</script>

<div class="tabs">
  {#each TABS as t, i}
    <button class="tab {activeTab === i ? 'active' : ''}" type="button" onclick={() => (activeTab = i)}>{t}</button>
  {/each}
</div>

{#if activeTab === 0}
  <div class="card">
    <div class="grid g4 tight">
      <div class="feature-card"><span class="feature-icon">⌘</span><h4>语言模型</h4><p>文本生成与理解，支撑农业知识问答与方案生成。</p></div>
      <div class="feature-card"><span class="feature-icon">◈</span><h4>图像模型</h4><p>图像理解与生成，支撑作物病虫害识别与图谱制作。</p></div>
      <div class="feature-card"><span class="feature-icon">▣</span><h4>视频 / 语音模型</h4><p>视频理解与生成、语音识别与合成，支撑田间影像分析与农户语音交互。</p></div>
      <div class="feature-card"><span class="feature-icon">⇄</span><h4>嵌入 / 重排序</h4><p>文本向量化与检索结果优化，提升知识应用准确性。</p></div>
    </div>
    <div class="card-head">
      <div><div class="card-title">模型与模态覆盖</div><div class="card-sub">公开上线/灰度等模型清单 · 演示数据 · 2026-12</div></div>
      <span class="tag orange">演示数据 · 2026-12</span>
    </div>
    <div class="filters" data-testid="model-vendor-filter" style="margin-bottom:12px">
      <input class="input sm wide" type="search" placeholder="搜索模型 ID / 名称 / 标签" aria-label="搜索模型" bind:value={mfQuery} />
      <div class="select-wrap"><select class="select sm" aria-label="按模型类型筛选" bind:value={mfType}><option value="">全部类型</option>{#each modelTypes as t}<option value={t}>{t}</option>{/each}</select></div>
      <div class="select-wrap"><select class="select sm" aria-label="按厂商筛选" bind:value={mfVendor}><option value="">全部厂商</option>{#each modelVendors as v}<option value={v}>{v}</option>{/each}</select></div>
      <span class="small muted">共 {filteredModels.length} 个模型</span>
    </div>
    {#if modelsLoading}
      <LoadingState text="正在加载模型清单…" />
    {:else if modelsError}
      <ErrorState message={modelsError} onretry={loadModels} />
    {:else if !filteredModels.length}
      <EmptyState title="没有匹配的模型" desc="调整类型、厂商或搜索关键词，或前往生态汇聚查看模型资源池。" actionLabel="清除筛选" onaction={() => { mfQuery = ''; mfType = ''; mfVendor = ''; }} />
    {:else}
      <div class="grid g3 tight" style="margin-bottom:0">
        {#each filteredModels as m (m.id)}
          <button class="feature-card" type="button" data-testid="model-card" onclick={() => openDetail(m)} style="text-align:left">
            <div class="row between"><div style="min-width:0"><div class="bold">{m.name}</div><div class="mono muted">{m.id}</div></div><StatusTag status={m.status} /></div>
            <div class="tag-row"><span class="tag blue">{m.capabilityType || m.type || '-'}</span><span class="tag cyan">{m.inputModality || '-'} → {m.outputModality || '-'}</span><span class="tag">{m.vendor || m.supplierId || '-'}</span></div>
            <p>{m.description || '-'}</p>
            <div class="row between small"><span>TTFT {m.ttftMs ?? '-'}ms</span><span>吞吐 {m.tps ?? '-'} t/s</span><span>评分 {m.score ?? '-'}</span></div>
          </button>
        {/each}
      </div>
    {/if}
  </div>
{:else if activeTab === 1}
  <div class="card">
    <div class="alert">不绑定特定推理实现：无论推理厂商、云服务商、开源推理平台或自有资源池，只要实现开放兼容标准接口，即可通过「注册供应商 → 管理模型 → 注册/绑定模型」三步完成接入。</div>
    <div class="grid g4 tight">
      {#each FRAMEWORK_CARDS as c}<div class="feature-card"><span class="feature-icon">▣</span><h4>{c.name}</h4><p>{c.desc}</p></div>{/each}
    </div>
    <div class="card" style="background:var(--color-bg-surface)">
      <div class="card-title" style="font-size:15px;margin-bottom:8px">四层框架差异屏蔽</div>
      <div class="kv">
        <span class="k">请求格式</span><span class="v">不同框架请求报文结构由适配层统一转换</span>
        <span class="k">参数体系</span><span class="v">采样参数映射至各框架对应参数，特有参数扩展透传</span>
        <span class="k">输出结构</span><span class="v">各框架推理输出统一转换为标准响应</span>
        <span class="k">流式协议</span><span class="v">各框架流式输出统一封装为标准流式格式</span>
      </div>
    </div>
    <div class="card-head" style="margin-top:12px"><div><div class="card-title" style="font-size:15px">多推理框架适配清单</div><div class="card-sub">框架适配状态来自后端口径</div></div><button class="btn sm" type="button" onclick={loadOverview} disabled={overviewLoading}>刷新</button></div>
    {#if overviewLoading}
      <LoadingState text="正在加载框架适配清单…" />
    {:else if overviewError}
      <ErrorState message={overviewError} onretry={loadOverview} />
    {:else if !frameworks.length}
      <EmptyState title="暂无框架适配数据" desc="初始化或刷新后展示框架适配状态。" actionLabel="刷新" onaction={loadOverview} />
    {:else}
      <div class="table-wrap"><table class="data-table" style="min-width:720px">
        <thead><tr><th>框架编码</th><th>名称</th><th>屏蔽层</th><th>状态</th></tr></thead>
        <tbody>{#each frameworks as f}<tr><td class="mono">{f.code || '-'}</td><td class="bold">{f.name || '-'}</td><td>{(f.layers || []).join(' / ') || '-'}</td><td><StatusTag status={f.status || '可用'} /></td></tr>{/each}</tbody>
      </table></div>
    {/if}
  </div>
{:else if activeTab === 2}
  <div class="card">
    <div class="alert">统一模型标识、统一调用接口、统一计量口径「三个统一」实现多厂商聚合；保留厂商级端点、认证、价格与稳定性差异化管理能力。停用供应商需二次确认且不参与路由。</div>
    <div class="card-head">
      <div><div class="card-title">多厂商模型集成清单</div><div class="card-sub">协议 / 价格 / ZDR / 启停 / 端点与认证脱敏；厂商数量 {vendors.length}</div></div>
      <div class="filters">
        <input class="input sm wide" type="search" placeholder="搜索供应商名称 / 协议" aria-label="搜索厂商" bind:value={vendorQuery} />
        <button class="btn sm" type="button" onclick={() => { loadSuppliers(); loadOverview(); }}>刷新</button>
      </div>
    </div>
    {#if suppliersLoading || overviewLoading}
      <LoadingState text="正在加载厂商清单…" />
    {:else if suppliersError && overviewError}
      <ErrorState message={suppliersError} onretry={() => { loadSuppliers(); loadOverview(); }} />
    {:else if !vendors.length}
      <EmptyState title="暂无厂商数据" desc="使用下方三步向导注册供应商并批量接入模型。" />
    {:else}
      <div class="table-wrap">
        <table class="data-table" style="min-width:1000px">
          <thead><tr><th>供应商</th><th>模型数</th><th>接入协议</th><th>价格策略</th><th>零数据留存</th><th>端点 / 认证（脱敏）</th><th>服务状态</th><th>操作</th></tr></thead>
          <tbody>
            {#each vendors as v (v.id)}
              <tr>
                <td class="bold">{v.name}<div class="small muted mono">{v.id}</div></td>
                <td>{Array.isArray(v.models) ? v.models.length : (v.models ?? '-')}</td>
                <td>{v.protocolTemplate || v.protocol || '-'}</td>
                <td>{v.priceStrategy || v.price || '按 Token 动态定价'}</td>
                <td>{#if v.zdr === '支持' || v.zdr === true}<span class="tag green">支持</span>{:else}<span class="tag orange">不支持</span>{/if}</td>
                <td class="small"><div class="mono" style="word-break:break-all">{v.endpoint || '-'}</div><div class="muted">{v.authMasked || v.auth || '已脱敏'}</div></td>
                <td><StatusTag status={v.status || '-'} /></td>
                <td class="actions">
                  {#if isOps($role)}<button class="link-btn {v.status === '启用' ? 'danger' : ''}" type="button" onclick={() => askToggleVendor(v)}>{v.status === '启用' ? '停用' : '启用'}</button>{:else}<span class="small muted">只读</span>{/if}
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    {/if}
  </div>
  <SupplierWizard canManageOverride={isOps($role)} ondone={() => { loadSuppliers(); loadOverview(); }} />
{:else if activeTab === 3}
  <OrchestrationCanvas />
  <div class="card">
    <div class="card-head"><div><div class="card-title">智能体调用统计与排行</div><div class="card-sub">支持符合 A2A 规范的智能体按地址接入，与模型、工具统一纳入资源管理，按「目标能力 → 备选能力 → 兜底模型」统一调度</div></div><button class="btn sm" type="button" onclick={loadOverview} disabled={overviewLoading}>刷新</button></div>
    {#if overviewLoading}
      <LoadingState text="正在加载智能体排行…" />
    {:else if overviewError}
      <ErrorState message={overviewError} onretry={loadOverview} />
    {:else if !ranking.length}
      <EmptyState title="暂无智能体调用排行" desc="智能体发生调用后，将在此展示调用次数、Token 消耗与成功率。" />
    {:else}
      <div class="table-wrap"><table class="data-table" style="min-width:720px">
        <thead><tr><th>排名</th><th>智能体</th><th>调用次数</th><th>Token 消耗</th><th>成功率</th></tr></thead>
        <tbody>{#each ranking as r, i}<tr><td>{r.rank ?? i + 1}</td><td class="bold">{r.agent || r.name || '-'}</td><td class="cell-num">{fmtNum(r.calls ?? 0)}</td><td class="cell-num">{fmtNum(r.tokens ?? 0)}</td><td><div class="row" style="gap:6px"><div class="progress" style="min-width:70px"><i style="width:{Math.min(100, Number(r.successRate || 0))}%"></i></div><span class="small">{Number(r.successRate || 0).toFixed(1)}%</span></div></td></tr>{/each}</tbody>
      </table></div>
      <div class="hint">以上排行与统计为演示数据 · 2026-12；编排画布保存为真实后端操作。</div>
    {/if}
  </div>
{/if}

<ModelDetailDrawer open={detailOpen} modelId={detailModel?.id || ''} model={detailModel} models={models} onclose={() => (detailOpen = false)} onchanged={loadModels} />

<ConfirmDialog open={vendorConfirm.open} title={vendorConfirm.sup?.status === '启用' ? '停用供应商' : '启用供应商'}
  danger={vendorConfirm.sup?.status === '启用'} loading={vendorConfirm.loading}
  confirmText={vendorConfirm.sup?.status === '启用' ? '确认停用' : '确认启用'}
  message={vendorConfirm.sup?.status === '启用' ? `停用「${vendorConfirm.sup?.name || ''}」后该供应商不参与路由，历史数据保留，是否继续？` : `确认重新启用「${vendorConfirm.sup?.name || ''}」并恢复路由参与？`}
  onconfirm={toggleVendor} oncancel={() => { if (!vendorConfirm.loading) vendorConfirm = { open: false, sup: null, loading: false, error: '' }; }}>
  {#if vendorConfirm.error}<div class="alert err" style="margin-top:8px">{vendorConfirm.error}</div>{/if}
</ConfirmDialog>
