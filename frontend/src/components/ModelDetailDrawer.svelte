<script lang="ts">
  import { apiJson } from '../lib/api';
  import { role, toast } from '../lib/stores';
  import { canManageModels, canTrial } from '../lib/permissions';
  import { errText, fmtDate } from '../lib/format';
  import Drawer from './Drawer.svelte';
  import Modal from './Modal.svelte';
  import StatusTag from './StatusTag.svelte';
  import CodeBlock from './CodeBlock.svelte';
  import TrialPanel from './TrialPanel.svelte';
  import LineChart from './LineChart.svelte';
  import InputNumber from './InputNumber.svelte';

  let {
    open = false, modelId = '', model = null, models = [], onclose = () => {}, onchanged = () => {}, initialTab = 0,
  }: {
    open?: boolean; modelId?: string; model?: any; models?: any[]; onclose?: () => void; onchanged?: () => void; initialTab?: number;
  } = $props();

  let activeTab = $state(0);
  let detail = $state<any>(model || null);
  let loading = $state(false);
  let error = $state('');
  let errorRequestId = $state('');
  let statusModal = $state(false);
  let statusTarget = $state('');
  let statusReason = $state('');
  let statusSaving = $state(false);
  let statusError = $state('');
  let admitModal = $state(false);
  let admitStep = $state(1);
  let admitDecision = $state<'approve' | 'reject'>('approve');
  let admitComment = $state('');
  let admitSaving = $state(false);
  let admitError = $state('');

  const statusFlow: Record<string, string[]> = {
    '待校验': ['灰度'],
    '灰度': ['公开上线'],
    '公开上线': ['即将下线'],
    '即将下线': ['下线'],
    '下线': [],
  };
  let nextStatuses = $derived(statusFlow[detail?.status || ''] || []);
  let canManage = $derived(canManageModels($role));
  let canUseTrial = $derived(canTrial($role));
  let currentModelId = $derived(detail?.id || modelId);

  async function load() {
    if (!open || !modelId) return;
    loading = true; error = ''; errorRequestId = '';
    try {
      const res = await apiJson<any>(`/models/${encodeURIComponent(modelId)}`);
      detail = { ...(model || {}), ...(res.data || {}) };
    } catch (e: any) {
      error = e?.message || '模型详情加载失败';
      errorRequestId = e?.requestId || '';
    } finally { loading = false; }
  }

  $effect(() => {
    if (open) {
      activeTab = initialTab;
      detail = model || null;
      load();
    }
  });

  async function applyStatus() {
    if (!detail || !statusTarget) return;
    if (!statusReason.trim()) { statusError = '请填写状态变更原因'; return; }
    statusSaving = true; statusError = '';
    try {
      const res = await apiJson<any>(`/models/${encodeURIComponent(detail.id)}/status`, 'PATCH', { status: statusTarget, reason: statusReason.trim() });
      detail = { ...detail, ...(res.data || {}) };
      toast(`模型状态已更新为 ${statusTarget}`);
      statusModal = false; statusReason = '';
      onchanged();
    } catch (e: any) {
      statusError = errText(e);
    } finally { statusSaving = false; }
  }

  async function submitAdmit() {
    if (!detail) return;
    if (admitDecision === 'reject' && !admitComment.trim()) { admitError = '驳回必须填写原因'; return; }
    admitSaving = true; admitError = '';
    try {
      const res = await apiJson<any>(`/models/${encodeURIComponent(detail.id)}/admit`, 'POST', {
        step: Number(admitStep), decision: admitDecision, comment: admitComment.trim(),
      });
      detail = { ...detail, ...(res.data || {}) };
      toast(admitDecision === 'approve' ? '准入步骤已推进' : '准入申请已驳回');
      admitModal = false; admitComment = '';
      onchanged();
    } catch (e: any) {
      admitError = errText(e);
    } finally { admitSaving = false; }
  }

  function openStatus(target: string) { statusTarget = target; statusReason = ''; statusError = ''; statusModal = true; }
  function openAdmit() {
    const flow = detail?.admissionFlow || detail?.admission;
    admitStep = Number(flow?.currentStep || detail?.admissionStep || 1);
    admitDecision = 'approve'; admitComment = ''; admitError = ''; admitModal = true;
  }

  let monitorSeries = $derived.by(() => {
    const base = Number(detail?.ttftMs || 0) || 120;
    return ['周一', '周二', '周三', '周四', '周五', '周六', '周日'].map((label, i) => ({ label, value: Math.max(1, Math.round(base + [0, 12, -8, 20, -4, 6, 0][i])) }));
  });
  let code = $derived.by(() => {
    const id = detail?.id || modelId || 'model-id';
    const endpoint = detail?.endpoint || 'https://api.example.com/v1/chat/completions';
    return `from openai import OpenAI\n\nclient = OpenAI(\n  base_url="${endpoint.replace(/\/chat\/completions$/, '')}",\n  api_key="YOUR_MOMA_API_KEY"\n)\n\nresp = client.chat.completions.create(\n  model="${id}",\n  messages=[{"role": "user", "content": "水稻叶片发黄应如何追肥？"}],\n  temperature=0.3,\n  stream=False\n)\nprint(resp.choices[0].message.content)`;
  });
</script>

<Drawer {open} title={detail ? `模型详情 · ${detail.name}` : '模型详情'} {onclose} wide testid="model-detail">
  {#if loading}
    <div class="loading-state" data-testid="loading-state"><span class="spinner"></span>正在加载模型详情…</div>
  {:else if error}
    <div class="error-state" data-testid="error-state">
      <div class="error-title">模型详情加载失败</div>
      <div>{error}</div>
      {#if errorRequestId}<div class="error-meta">requestId: {errorRequestId}</div>{/if}
      <button class="btn sm" type="button" data-testid="retry" onclick={load}>重试</button>
    </div>
  {:else if detail}
    <div class="tabs">
      {#each ['基础信息 & 供应商', '监控信息', '代码示例', '在线试用', '评估与准入'] as label, i}
        <button class="tab {activeTab === i ? 'active' : ''}" type="button" onclick={() => (activeTab = i)}>{label}</button>
      {/each}
    </div>
    {#if activeTab === 0}
      <div class="kv">
        <span class="k">模型名称</span><span class="v bold">{detail.name}</span>
        <span class="k">模型 ID</span><span class="v mono">{detail.id}</span>
        <span class="k">供应商</span><span class="v">{detail.vendor || detail.supplierId || '-'}</span>
        <span class="k">能力类型</span><span class="v">{detail.capabilityType || '-'} · 输入/输出模态：{detail.inputModality || '-'} / {detail.outputModality || '-'}</span>
        <span class="k">上下文长度</span><span class="v">{detail.contextLen || '-'}</span>
        <span class="k">版本</span><span class="v">{detail.version || '-'}</span>
        <span class="k">服务端点</span><span class="v mono" style="word-break:break-all">{detail.endpoint || '-'}</span>
        <span class="k">计费方式</span><span class="v">{detail.billingMode || '-'} {detail.price ? `· ${detail.price}` : ''}</span>
        <span class="k">状态</span><span class="v"><StatusTag status={detail.status} /></span>
        <span class="k">数据政策</span><span class="v">{#if detail.zdr}<span class="tag green">零数据留存（ZDR）</span>{:else}<span class="tag orange">按供应商数据政策</span>{/if}</span>
        <span class="k">标签</span><span class="v"><span class="tag-row">{#each detail.tags || [] as t}<span class="tag cyan">{t}</span>{/each}</span></span>
        <span class="k">综合评分</span><span class="v">{detail.score ?? '-'} · {detail.grade ? detail.grade + ' 级' : '-'}</span>
        <span class="k">能力说明</span><span class="v">{detail.description || '-'}</span>
        <span class="k">数据边界</span><span class="v"><span class="tag">{detail.demoData === false ? '平台数据' : '演示数据 · 2026-12'}</span></span>
      </div>
      {#if detail.statusReason}<div class="alert" style="margin-top:12px">最近状态变更原因：{detail.statusReason}</div>{/if}
      {#if canManage}
        <div class="card" style="margin-top:14px">
          <div class="card-title" style="font-size:14px;margin-bottom:8px">状态流转</div>
          {#if nextStatuses.length}
            <div class="btn-row">
              {#each nextStatuses as st}
                <button class="btn sm primary" type="button" onclick={() => openStatus(st)}>流转至{st}</button>
              {/each}
            </div>
            <div class="hint">模型状态按待校验 → 灰度 → 公开上线 → 即将下线 → 下线单向演进，每次流转需填写原因并留痕。</div>
          {:else}
            <div class="small muted">当前状态为「{detail.status}」，无后续可流转状态；下线模型只读保留历史。</div>
          {/if}
        </div>
      {:else}
        <div class="readonly-note" style="margin-top:12px">当前角色仅可查看模型信息，状态流转与准入操作需平台管理员或运营人员权限。</div>
      {/if}
    {:else if activeTab === 1}
      <div class="alert">以下指标为演示数据 · 2026-12（种子模型指标）。真实实时探测请在「模型实时感知 → 模型探测」发起，并查看 source=active 的探测结果。</div>
      <LineChart data={monitorSeries} unit="ms" />
      <div class="grid g3" style="margin-top:12px;margin-bottom:0">
        <div class="stat"><div class="k">TTFT（演示）</div><div class="v">{detail.ttftMs ?? '-'}<small>ms</small></div></div>
        <div class="stat"><div class="k">吞吐量（演示）</div><div class="v">{detail.tps ?? '-'}<small>t/s</small></div></div>
        <div class="stat"><div class="k">可用性（演示）</div><div class="v">{detail.uptime ?? '-'}<small>%</small></div></div>
      </div>
    {:else if activeTab === 2}
      <div class="card-head"><div class="card-title" style="font-size:14px">Python 调用代码示例</div><span class="tag">不含真实密钥</span></div>
      <CodeBlock code={code} title="Python 调用示例" testid="model-code" />
      <div class="hint">示例使用占位密钥 YOUR_MOMA_API_KEY；真实调用需在「API 鉴权与调用」创建调用密钥并生成动态令牌。</div>
    {:else if activeTab === 3}
      {#if canUseTrial}
        <TrialPanel modelId={currentModelId} modelName={detail.name} {models} canUse={canUseTrial} />
      {:else}
        <div class="alert warn">访客仅可浏览公开模型信息，不展示在线试用入口。</div>
      {/if}
    {:else if activeTab === 4}
      <div class="alert">准入流程六步：接入申请 → 材料核验 → 技术评估 → 安全审查 → 协议签署 → 灰度验证。当前模型状态：<StatusTag status={detail.status} />。评估复评请在「四维能力评估体系」标签发起。</div>
      {#if canManage}
        <div class="btn-row">
          <button class="btn primary" type="button" onclick={openAdmit}>推进 / 驳回准入</button>
          {#if nextStatuses.length}
            {#each nextStatuses as st}
              <button class="btn sm" type="button" onclick={() => openStatus(st)}>流转至{st}</button>
            {/each}
          {/if}
        </div>
      {:else}
        <div class="readonly-note">当前角色无准入手动办理权限。</div>
      {/if}
      <div class="divider"></div>
      <div class="kv">
        <span class="k">准入状态</span><span class="v">{detail.admissionStatus || (detail.status === '公开上线' ? '通过' : '进行中')}</span>
        <span class="k">当前环节</span><span class="v">{detail.admissionStep ? `第 ${detail.admissionStep} 步` : '按流程推进'}</span>
        <span class="k">申请人</span><span class="v">{detail.applicant || '-'}</span>
      </div>
    {/if}
  {:else}
    <div class="empty-state" data-testid="empty-state">未选择模型</div>
  {/if}
</Drawer>

<Modal open={statusModal} title="模型状态流转" onclose={() => (statusModal = false)} size="sm">
  <div class="field">
    <label>目标状态</label>
    <select class="select" aria-label="目标状态" bind:value={statusTarget}>
      {#each nextStatuses as st}<option value={st}>{st}</option>{/each}
    </select>
  </div>
  <div class="field">
    <label>变更原因<span class="req">*</span></label>
    <textarea class="textarea" rows="3" placeholder="填写状态变更原因（必填，将写入操作记录与审计）" bind:value={statusReason}></textarea>
  </div>
  {#if statusError}<div class="alert err">{statusError}</div>{/if}
  {#snippet footer()}
    <button class="btn" type="button" onclick={() => (statusModal = false)} disabled={statusSaving}>取消</button>
    <button class="btn primary" type="button" onclick={applyStatus} disabled={statusSaving || !statusReason.trim()}>
      {#if statusSaving}<span class="spinner"></span>{/if}确认流转
    </button>
  {/snippet}
</Modal>

<Modal open={admitModal} title="准入办理" onclose={() => (admitModal = false)} size="sm">
  <div class="field">
    <label>当前环节（1–6）</label>
    <InputNumber bind:value={admitStep} min={1} max={6} step={1} unit="步" label="准入步骤" disabled={admitSaving} />
  </div>
  <div class="field">
    <label>办理结论</label>
    <select class="select" aria-label="办理结论" bind:value={admitDecision} disabled={admitSaving}>
      <option value="approve">通过并推进</option>
      <option value="reject">驳回</option>
    </select>
  </div>
  <div class="field">
    <label>办理说明{#if admitDecision === 'reject'}<span class="req">*</span>{/if}</label>
    <textarea class="textarea" rows="3" placeholder="填写办理说明或驳回原因" bind:value={admitComment}></textarea>
  </div>
  {#if admitError}<div class="alert err">{admitError}</div>{/if}
  {#snippet footer()}
    <button class="btn" type="button" onclick={() => (admitModal = false)} disabled={admitSaving}>取消</button>
    <button class="btn primary" type="button" onclick={submitAdmit} disabled={admitSaving}>
      {#if admitSaving}<span class="spinner"></span>{/if}提交办理
    </button>
  {/snippet}
</Modal>
