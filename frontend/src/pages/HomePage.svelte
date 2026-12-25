<script lang="ts">
  import { apiJson, listOf } from '../lib/api';
  import { role } from '../lib/stores';
  import { navigate } from '../lib/router';
  import { navForRole, roleCanAccess } from '../lib/routes';
  import { canTrial } from '../lib/permissions';
  import { fmtNum, fmtCompact, pct, errText } from '../lib/format';
  import LineChart from '../components/LineChart.svelte';
  import DonutChart from '../components/DonutChart.svelte';
  import BarRows from '../components/BarRows.svelte';
  import StatusTag from '../components/StatusTag.svelte';
  import EmptyState from '../components/EmptyState.svelte';
  import ErrorState from '../components/ErrorState.svelte';
  import LoadingState from '../components/LoadingState.svelte';
  import ModelDetailDrawer from '../components/ModelDetailDrawer.svelte';

  let range = $state('7d');
  let summary = $state<any>(null);
  let loading = $state(true);
  let error = $state('');
  let errorRequestId = $state('');
  let detailOpen = $state(false);
  let detailModel = $state<any>(null);
  let models = $state<any[]>([]);

  const MODULE_META: Record<string, { path: string; title: string; desc: string; icon: string }> = {
    'ecology': { path: '/ecology', title: '生态汇聚', desc: '模型资源池、四维能力评估、准入机制、模型服务广场与 Token 运营', icon: '◈' },
    'mcp-access': { path: '/mcp-access', title: 'MCP资源与工具接入', desc: 'MCP 工具接入、协议化资源、基础资源与协议会话', icon: '✦' },
    'mcp-service': { path: '/mcp-service', title: 'MCP服务构建与部署', desc: '模板定制、部署启动、扩展与升级', icon: '⬡' },
    'mcp-govern': { path: '/mcp-govern', title: 'MCP运行监控与治理', desc: '监控日志告警、认证授权、路由均衡与转换验证', icon: '⛨' },
    'a2a': { path: '/a2a', title: 'A2A协议与协同机制', desc: 'AgentCard 接入、任务协作与跨协议互操作', icon: '❖' },
    'sense': { path: '/sense', title: '模型实时感知', desc: '意图识别、模型探测、智能路由、故障转移与限流合规', icon: '⌖' },
    'infer': { path: '/infer', title: '推理服务标准工具链', desc: '统一推理服务、API 鉴权与调用、多模型与服务集成', icon: '⬡' },
    'uni-infer': { path: '/uni-infer', title: '统一推理服务', desc: '标准化接口、多接口兼容、批量与实时推理', icon: '⌘' },
    'api-auth': { path: '/api-auth', title: 'API鉴权与调用', desc: '三层密钥、动态令牌、API 服务与限流管控', icon: '⚿' },
    'multi-model': { path: '/multi-model', title: '调用多模型与服务集成', desc: '多模态覆盖、框架适配、多厂商集成与智能体编排', icon: '⇄' },
    'sysmgmt': { path: '/sysmgmt', title: '系统管理', desc: '角色权限矩阵、运营管控、组织成员与审批审计', icon: '⛨' },
  };

  async function load() {
    loading = true; error = ''; errorRequestId = '';
    try {
      const res = await apiJson<any>(`/home/summary?range=${encodeURIComponent(range)}`);
      summary = res.data;
      if (Array.isArray(summary?.plaza)) models = summary.plaza;
      if (!models.length) {
        try { const m = await apiJson<any>('/models?pageSize=100'); models = listOf<any>(m.data); } catch {}
      }
    } catch (e: any) {
      error = e?.message || '首页数据加载失败'; errorRequestId = e?.requestId || '';
    } finally { loading = false; }
  }
  $effect(() => { range; $role; load(); });

  let kpis = $derived(summary?.kpis || { modelsOnline: 0, suppliers: 0, successRate: 0, activeApps: 0 });
  let trendData = $derived((summary?.trend || []).map((t: any) => ({ label: t.label || t.day, value: Number(t.tokens ?? t.calls ?? 0) })));
  let shareData = $derived((summary?.modelShare || []).map((s: any) => ({ label: s.model || s.label, value: Number(s.calls ?? s.value ?? 0) })));
  let supplierData = $derived(summary?.supplierRanking || []);
  let plazaModels = $derived((summary?.plaza || []).filter((m: any) => m && m.status !== '灰度' && m.status !== '下线'));

  let entries = $derived.by(() => {
    const apiEntries = Array.isArray(summary?.entries) ? summary.entries : [];
    if (apiEntries.length) {
      return apiEntries
        .filter((e: any) => e && e.visible !== false && MODULE_META[e.module] && roleCanAccess($role, e.module))
        .map((e: any) => ({ module: e.module, ...MODULE_META[e.module], title: e.title || MODULE_META[e.module].title }));
    }
    const out: any[] = [];
    for (const n of navForRole($role)) {
      if (n.children) {
        for (const c of n.children) {
          if (c.id === 'infer') continue;
          if (MODULE_META[c.id]) out.push({ module: c.id, ...MODULE_META[c.id] });
        }
      } else if (n.id !== 'home' && MODULE_META[n.id]) {
        out.push({ module: n.id, ...MODULE_META[n.id] });
      }
    }
    return out;
  });

  function openModel(m: any) { detailModel = m; detailOpen = true; }
  function closeDetail() { detailOpen = false; }
  function onChanged() { load(); }

  function todoPath(target: string, type: string): string {
    if (target && (target.startsWith('/') || target.startsWith('mcp-') || target === 'ecology' || target === 'sysmgmt')) {
      if (target.startsWith('/')) return target;
      return '/' + target;
    }
    if (/审批|权限/.test(type || '')) return '/sysmgmt';
    if (/告警|部署/.test(type || '')) return '/mcp-govern';
    if (/下线|模型/.test(type || '')) return '/ecology';
    return '/ecology';
  }
  let todos = $derived(Array.isArray(summary?.todos) ? summary.todos : []);
</script>

<div data-testid="home-kpis">
  {#if loading && !summary}
    <LoadingState text="正在加载平台运行指标…" />
  {:else if error && !summary}
    <ErrorState message={error} requestId={errorRequestId} onretry={load} />
  {:else}
    {#if error}<div style="margin-bottom:12px"><ErrorState message={error} requestId={errorRequestId} onretry={load} /></div>{/if}
    <div class="grid g4">
      <div class="stat"><div class="k">在架模型数</div><div class="v">{fmtNum(kpis.modelsOnline)}<small>个</small></div><div class="d">公开上线 / 即将下线模型</div></div>
      <div class="stat"><div class="k">供应商数</div><div class="v">{fmtNum(kpis.suppliers)}<small>家</small></div><div class="d">启用中的可信供应商</div></div>
      <div class="stat"><div class="k">调用成功率</div><div class="v">{Number(kpis.successRate || 0) <= 1 ? (Number(kpis.successRate || 0) * 100).toFixed(2) : Number(kpis.successRate || 0).toFixed(2)}<small>%</small></div><div class="d">统计范围 {range === '7d' ? '近 7 日' : range === '30d' ? '近 30 日' : '近 1 年'}</div></div>
      <div class="stat"><div class="k">活跃应用数</div><div class="v">{fmtNum(kpis.activeApps)}<small>个</small></div><div class="d">按角色数据范围统计</div></div>
    </div>
    <div class="small muted" style="margin:-4px 0 14px">演示数据 · 2026-12（按当前角色数据范围聚合；真实模型推理结果见模型在线试用 / 意图路由 / 模型探测）</div>
  {/if}
</div>

{#if !loading || summary}
  <div class="card">
    <div class="card-head">
      <div><div class="card-title">工具链功能入口</div><div class="card-sub">按当前角色可见范围展示；点击进入对应模块</div></div>
      <div class="row">
        {#each [['7d', '近 7 日'], ['30d', '近 30 日'], ['1y', '近 1 年']] as [v, label]}
          <button class="subtab {range === v ? 'active' : ''}" type="button" onclick={() => (range = v)}>{label}</button>
        {/each}
      </div>
    </div>
    {#if entries.length}
      <div class="grid g4 tight" style="margin-bottom:0">
        {#each entries as e}
          <button class="feature-card" type="button" data-testid={`home-entry-${e.module}`} onclick={() => navigate(e.path)}>
            <span class="feature-icon" aria-hidden="true">{e.icon}</span>
            <h4>{e.title}</h4>
            <p>{e.desc}</p>
          </button>
        {/each}
      </div>
    {:else}
      <EmptyState title="当前角色暂无可用入口" desc="请联系平台管理员申请权限。" />
    {/if}
  </div>

  <div class="grid g2">
    <div class="card">
      <div class="card-head"><div><div class="card-title">平台 Token 调用趋势</div><div class="card-sub">单位：Token · {range === '7d' ? '近 7 日' : range === '30d' ? '近 30 日' : '近 1 年'} · 演示数据</div></div></div>
      <LineChart data={trendData} unit="" />
    </div>
    <div class="card">
      <div class="card-head"><div><div class="card-title">模型调用分布</div><div class="card-sub">按调用次数 · 演示数据</div></div></div>
      <DonutChart data={shareData} unit="次" />
    </div>
  </div>

  <div class="card">
    <div class="card-head"><div><div class="card-title">供应商积分消耗排行</div><div class="card-sub">演示数据 · 2026-12</div></div></div>
    <BarRows data={supplierData} unit="" />
  </div>

  <div class="card" data-testid="model-plaza">
    <div class="card-head">
      <div><div class="card-title">模型服务广场推荐</div><div class="card-sub">统一发现 · 筛选 · 详情 · 在线试用（灰度模型不进入公开目录）</div></div>
      <button class="btn sm" type="button" onclick={() => navigate('/ecology')}>进入模型服务广场</button>
    </div>
    {#if plazaModels.length}
      <div class="grid g3 tight" style="margin-bottom:0">
        {#each plazaModels as m (m.id)}
          <button class="feature-card" type="button" data-testid="model-card" onclick={() => openModel(m)} style="text-align:left">
            <div class="row between">
              <div style="min-width:0"><div class="bold" style="font-size:14px">{m.name}</div><div class="mono muted">{m.id}</div></div>
              <StatusTag status={m.status} />
            </div>
            <div class="tag-row"><span class="tag blue">{m.capabilityType || m.type || '-'}</span><span class="tag cyan">{m.modality || `${m.inputModality || '-'} → ${m.outputModality || '-'}`}</span><span class="tag">上下文 {m.contextLen || m.ctx || '-'}</span></div>
            <p>{m.description || m.desc || '-'}</p>
            <div class="row between small" style="border-top:1px solid var(--color-divider-muted);padding-top:8px;width:100%">
              <span>TTFT <b>{m.ttftMs ?? m.ttft ?? '-'}ms</b></span>
              <span>吞吐 <b>{m.tps ?? '-'} t/s</b></span>
              <span>评分 <b style="color:var(--color-primary-600)">{m.score ?? '-'}</b></span>
            </div>
            <div class="btn-row" style="width:100%">
              <span class="btn sm primary" role="button">详情 / 在线试用</span>
              {#if canTrial($role)}<span class="tag">可试用</span>{/if}
            </div>
          </button>
        {/each}
      </div>
    {:else}
      <EmptyState title="暂无公开模型" desc="公开上线模型将在此展示；可前往生态汇聚查看或注册模型。" actionLabel="前往生态汇聚" onaction={() => navigate('/ecology')} />
    {/if}
  </div>

  <div class="card">
    <div class="card-head"><div><div class="card-title">待办与告警</div><div class="card-sub">待审批、告警与即将下线事项 · 点击跳转处理</div></div></div>
    {#if todos.length}
      <div class="grid g3 tight" style="margin-bottom:0">
        {#each todos as t}
          <button class="feature-card" type="button" onclick={() => navigate(todoPath(t.target, t.type))}>
            <div class="row between"><span class="bold">{t.type || '待办'}</span><span class="tag orange">{t.count ?? 0}</span></div>
            <p>{t.target ? `目标：${t.target}` : '点击前往处理'}</p>
          </button>
        {/each}
      </div>
    {:else}
      <EmptyState title="暂无待办与告警" desc="当前没有待审批、告警或即将下线事项。" />
    {/if}
  </div>
{/if}

<ModelDetailDrawer open={detailOpen} modelId={detailModel?.id || ''} model={detailModel} models={models} onclose={closeDetail} onchanged={onChanged} />
