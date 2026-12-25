<script lang="ts">
  import { apiJson } from '../lib/api';
  import { role } from '../lib/stores';
  import { navigate } from '../lib/router';
  import { roleCanAccess } from '../lib/routes';
  import StatusTag from '../components/StatusTag.svelte';
  import LoadingState from '../components/LoadingState.svelte';
  import ErrorState from '../components/ErrorState.svelte';

  let health = $state<any>(null);
  let loading = $state(true);
  let error = $state('');
  let errorRequestId = $state('');

  async function load() {
    loading = true; error = ''; errorRequestId = '';
    try { const res = await apiJson<any>('/health'); health = res.data; }
    catch (e: any) { error = e?.message || '服务健康检查失败'; errorRequestId = e?.requestId || ''; }
    finally { loading = false; }
  }
  $effect(() => { load(); });

  const CARDS = [
    { path: '/uni-infer', icon: '⌘', title: '统一推理服务', desc: '标准化接口、多接口兼容、批量推理与实时推理调试', module: 'uni-infer' },
    { path: '/api-auth', icon: '⚿', title: 'API 鉴权与调用', desc: '动态令牌鉴权、API 服务能力、限流与调用管控', module: 'api-auth' },
    { path: '/multi-model', icon: '◈', title: '调用多模型与服务集成', desc: '模型多样性、多推理框架、多厂商与智能体编排', module: 'multi-model' },
    { path: '/sysmgmt', icon: '⛨', title: '系统管理', desc: '用户权限与运营管控、分级权限使用', module: 'sysmgmt' },
  ];
  let cards = $derived(CARDS.filter((c) => roleCanAccess($role, c.module)));
</script>

<div class="card">
  <div class="card-head"><div><div class="card-title">推理服务标准工具链</div><div class="card-sub">技术标准化、资源集约化与安全体系化，形成训练、部署、应用一站式闭环</div></div><span class="tag orange">演示数据 · 2026-12</span></div>
  {#if loading}
    <LoadingState text="正在检查服务健康状态…" />
  {:else if error}
    <ErrorState message={error} requestId={errorRequestId} onretry={load} />
  {:else if health}
    <div class="grid g4" style="margin-bottom:0">
      <div class="stat"><div class="k">后端服务</div><div class="v" style="font-size:18px"><StatusTag status={health.status === 'ok' || health.status === '正常' ? '可用' : '不可用'} label={health.status || '-'} /></div><div class="d">版本 {health.version || '-'}</div></div>
      <div class="stat"><div class="k">数据库</div><div class="v" style="font-size:18px"><StatusTag status={health.db === 'ok' || health.db === true || health.db === 'connected' ? '可用' : '不可用'} label={String(health.db || '-')} /></div><div class="d">持久化与重启保持</div></div>
      <div class="stat"><div class="k">AI 服务</div><div class="v" style="font-size:18px"><StatusTag status={health.ai === 'ok' || health.ai === true || health.ai === 'configured' ? '可用' : '不可用'} label={String(health.ai || '-')} /></div><div class="d">真实模型推理通道</div></div>
      <div class="stat"><div class="k">健康检查时间</div><div class="v" style="font-size:16px">{health.time || '-'}</div><div class="d">GET /moma/api/v1/health</div></div>
    </div>
  {/if}
</div>

<div class="card">
  <div class="card-title" style="font-size:15px;margin-bottom:10px">工具链入口</div>
  <div class="grid g4 tight" style="margin-bottom:0">
    {#each cards as c}
      <button class="feature-card" type="button" onclick={() => navigate(c.path)}>
        <span class="feature-icon" aria-hidden="true">{c.icon}</span>
        <h4>{c.title}</h4>
        <p>{c.desc}</p>
      </button>
    {/each}
  </div>
</div>

<div class="card">
  <div class="card-head"><div><div class="card-title" style="font-size:15px">统一推理架构</div><div class="card-sub">网关接入、统一鉴权、协议转换、模型调用与计量上报</div></div></div>
  <div class="steps">
    {#each [['统一入口', '请求接入与协议适配'], ['认证鉴权', '动态令牌 / 密钥'], ['路由调度', '意图与模型选择'], ['模型集群', '多厂商 / 多框架'], ['响应标准化', '统一结构'], ['计量记录', 'Token 统计与审计']] as [t, d], i}
      <div class="step-item {i < 4 ? 'done' : ''}"><div class="s-num">{i + 1}</div><div class="s-t">{t}</div><div class="s-d">{d}</div></div>
    {/each}
  </div>
  <div class="alert" style="margin-bottom:0">通过技术标准化、资源集约化与安全体系化，解决农业 AI 应用开发碎片化、安全性低、响应慢的痛点，形成训练、部署、应用一站式闭环。模型在线试用、意图路由与模型探测为真实模型推理，需人工复核；其余演示指标以「演示数据 · 2026-12」标注。</div>
</div>
