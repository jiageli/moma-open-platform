<script lang="ts">
  import { apiJson, listOf, apiDownload } from '../lib/api';
  import { role, toast } from '../lib/stores';
  import { navigate } from '../lib/router';
  import { canManageModels, canManageSuppliers, canSysRead, canTrial, canWrite, isOps } from '../lib/permissions';
  import { errText, fmtDate, fmtNum, fmtCompact, pct } from '../lib/format';
  import ModelDetailDrawer from '../components/ModelDetailDrawer.svelte';
  import KeyPanel from '../components/KeyPanel.svelte';
  import RoutePrefEditor from '../components/RoutePrefEditor.svelte';
  import RoutePreviewPanel from '../components/RoutePreviewPanel.svelte';
  import SupplierWizard from '../components/SupplierWizard.svelte';
  import Modal from '../components/Modal.svelte';
  import ConfirmDialog from '../components/ConfirmDialog.svelte';
  import RadarChart from '../components/RadarChart.svelte';
  import LineChart from '../components/LineChart.svelte';
  import DonutChart from '../components/DonutChart.svelte';
  import BarRows from '../components/BarRows.svelte';
  import CodeBlock from '../components/CodeBlock.svelte';
  import StatusTag from '../components/StatusTag.svelte';
  import EmptyState from '../components/EmptyState.svelte';
  import ErrorState from '../components/ErrorState.svelte';
  import LoadingState from '../components/LoadingState.svelte';
  import InputNumber from '../components/InputNumber.svelte';

  let { initialTab = 3 }: { initialTab?: number } = $props();

  const TABS = ['模型资源池建设', '四维能力评估体系', '准入机制', '模型服务广场与 Token 运营', '统一 API 接入能力', '供应商快速接入'];
  const SUBTABS = ['模型服务展示与发现', '调用密钥管理', '调用路由与偏好设置', '个人使用与调用统计', '运营侧管理', '分级权限使用', '运营看板与统计'];
  let activeTab = $state(Math.min(Math.max(initialTab, 0), TABS.length - 1));
  let isGuest = $derived($role === 'guest');
  let subTab = $state(0);

  // shared data
  let models = $state<any[]>([]);
  let modelsLoading = $state(true);
  let modelsError = $state('');
  let modelsRequestId = $state('');
  let suppliers = $state<any[]>([]);
  let suppliersLoading = $state(false);
  let suppliersError = $state('');
  let suppliersRequestId = $state('');
  let capabilities = $state<any>(null);
  let capabilitiesLoading = $state(false);
  let capabilitiesError = $state('');

  async function loadModels() {
    modelsLoading = true; modelsError = ''; modelsRequestId = '';
    try {
      const res = await apiJson<any>('/models?pageSize=100');
      models = listOf<any>(res.data);
      if (!evalModelId && models.length) evalModelId = models[0].id;
    } catch (e: any) { modelsError = e?.message || '模型列表加载失败'; modelsRequestId = e?.requestId || ''; }
    finally { modelsLoading = false; }
  }
  async function loadSuppliers() {
    suppliersLoading = true; suppliersError = ''; suppliersRequestId = '';
    try {
      const res = await apiJson<any>('/suppliers?pageSize=100');
      suppliers = listOf<any>(res.data);
    } catch (e: any) { suppliersError = e?.message || '供应商列表加载失败'; suppliersRequestId = e?.requestId || ''; }
    finally { suppliersLoading = false; }
  }
  async function loadCapabilities() {
    capabilitiesLoading = true; capabilitiesError = '';
    try { const res = await apiJson<any>('/api-service/capabilities'); capabilities = res.data; }
    catch (e: any) { capabilitiesError = e?.message || 'API 服务能力加载失败'; }
    finally { capabilitiesLoading = false; }
  }

  $effect(() => { $role; loadModels(); if ($role !== 'guest') loadSuppliers(); });
  $effect(() => { if (isGuest) { activeTab = 3; subTab = 0; } });
  $effect(() => { if (activeTab === 4) loadCapabilities(); });
  $effect(() => { if (activeTab === 3 && subTab === 3) loadUsage(); });
  $effect(() => { if (activeTab === 3 && subTab === 6) loadUsage(); });
  $effect(() => { if (activeTab === 3 && subTab === 5) loadOrgs(); });
  $effect(() => { if (activeTab === 3 && subTab === 4) loadApprovals(); });

  // ---------- Model pool ----------
  let poolQuery = $state('');
  let poolStatus = $state('');
  let poolPage = $state(1);
  const poolPageSize = 8;
  let filteredModels = $derived(models.filter((m) => {
    const q = poolQuery.trim().toLowerCase();
    if (q && !`${m.id} ${m.name} ${m.vendor || ''} ${(m.tags || []).join(' ')}`.toLowerCase().includes(q)) return false;
    if (poolStatus && m.status !== poolStatus) return false;
    return true;
  }));
  let pagedModels = $derived(filteredModels.slice((poolPage - 1) * poolPageSize, poolPage * poolPageSize));
  let poolPages = $derived(Math.max(1, Math.ceil(filteredModels.length / poolPageSize)));
  $effect(() => { if (poolPage > poolPages) poolPage = poolPages; });
  $effect(() => { poolQuery; poolStatus; poolPage = 1; });

  // ---------- Register modal ----------
  let registerOpen = $state(false);
  let registerSaving = $state(false);
  let registerError = $state('');
  let regForm = $state<any>({
    id: '', name: '', capabilityType: '语言模型', supplierId: 'cmcc-self',
    inputModality: '文本', outputModality: '文本', contextLen: '32K', version: 'v1.0',
    endpoint: '', billingMode: '按 Token', tags: '', description: '',
  });
  function openRegister() {
    if (!canManageModels($role)) { toast('当前角色无模型注册权限', 'warning'); return; }
    regForm = {
      id: '', name: '', capabilityType: '语言模型', supplierId: suppliers[0]?.id || 'cmcc-self',
      inputModality: '文本', outputModality: '文本', contextLen: '32K', version: 'v1.0',
      endpoint: '', billingMode: '按 Token', tags: '', description: '',
    };
    registerError = '';
    registerOpen = true;
  }
  async function submitRegister() {
    registerError = '';
    if (!regForm.id.trim()) { registerError = '请填写模型 ID'; return; }
    if (!/^[A-Za-z0-9][A-Za-z0-9._-]{1,63}$/.test(regForm.id.trim())) { registerError = '模型 ID 仅支持字母、数字、点、下划线、连字符，2–64 字符'; return; }
    if (!regForm.name.trim()) { registerError = '请填写模型名称'; return; }
    if (!regForm.supplierId) { registerError = '请选择供应商'; return; }
    if (!regForm.endpoint.trim()) { registerError = '请填写服务端点'; return; }
    if (!/^https?:\/\//.test(regForm.endpoint.trim())) { registerError = '服务端点需以 http:// 或 https:// 开头'; return; }
    registerSaving = true;
    try {
      const body = {
        id: regForm.id.trim(), name: regForm.name.trim(), capabilityType: regForm.capabilityType,
        inputModality: regForm.inputModality, outputModality: regForm.outputModality, contextLen: regForm.contextLen,
        supplierId: regForm.supplierId, version: regForm.version || 'v1.0', endpoint: regForm.endpoint.trim(),
        billingMode: regForm.billingMode,
        tags: String(regForm.tags || '').split(/[,，]/).map((s) => s.trim()).filter(Boolean),
        description: regForm.description.trim(),
      };
      const res = await apiJson<any>('/models', 'POST', body);
      toast(`模型已注册：${res.data?.name || body.name}（待校验）`);
      registerOpen = false;
      await loadModels();
    } catch (e: any) {
      registerError = errText(e);
    } finally { registerSaving = false; }
  }

  // ---------- Detail ----------
  let detailOpen = $state(false);
  let detailModel = $state<any>(null);
  function openDetail(m: any) { detailModel = m; detailOpen = true; }
  function closeDetail() { detailOpen = false; }
  async function onDetailChanged() { await loadModels(); }

  // ---------- Evaluation ----------
  let evalModelId = $state('');
  let evalRecords = $state<any[]>([]);
  let evalLoading = $state(false);
  let evalError = $state('');
  let evalModal = $state(false);
  let evalSaving = $state(false);
  let evalErrorMsg = $state('');
  let evalForm = $state<any>({ techScore: 90, effectScore: 88, safetyScore: 92, stabilityScore: 90, triggerType: 'manual', reason: '' });
  let evalModel = $derived(models.find((m) => m.id === evalModelId) || null);
  let derivedScores = $derived.by(() => {
    const m = evalModel;
    if (!m) return { tech: 0, effect: 0, safety: 0, stability: 0 };
    return {
      tech: Math.max(0, Math.min(100, Math.round(100 - Number(m.ttftMs || 120) / 10))),
      effect: Number(m.score || 0),
      safety: m.zdr ? 96 : 80,
      stability: Number(m.uptime || 0),
    };
  });
  let latestEval = $derived(evalRecords.length ? evalRecords[0] : null);
  let radarScores = $derived(latestEval ? {
    tech: Number(latestEval.techScore || 0), effect: Number(latestEval.effectScore || 0),
    safety: Number(latestEval.safetyScore || 0), stability: Number(latestEval.stabilityScore || 0),
  } : derivedScores);
  let downReview = $derived.by(() => {
    if (latestEval) return Boolean(latestEval.downReview) || [latestEval.techScore, latestEval.effectScore, latestEval.safetyScore, latestEval.stabilityScore].some((v) => Number(v) < 60);
    return [derivedScores.tech, derivedScores.effect, derivedScores.safety, derivedScores.stability].some((v) => v < 60);
  });

  async function loadEvalFor(id: string) {
    if (!id) { evalRecords = []; return; }
    evalLoading = true; evalError = '';
    try {
      const res = await apiJson<any>(`/models/${encodeURIComponent(id)}`);
      const d = res.data || {};
      const arr = d.evaluations || d.evaluationRecords || d.modelEvaluations || [];
      evalRecords = Array.isArray(arr) ? arr : [];
    } catch (e: any) { evalError = e?.message || '评估记录加载失败'; evalRecords = []; }
    finally { evalLoading = false; }
  }
  $effect(() => { if (activeTab === 1 && evalModelId) loadEvalFor(evalModelId); });
  $effect(() => { if (evalModelId && models.length && !models.some((m) => m.id === evalModelId)) evalModelId = models[0].id; });

  function openEvalModal() {
    if (!isOps($role)) { toast('当前角色无发起复评权限', 'warning'); return; }
    if (!evalModel) { toast('请选择评估模型', 'warning'); return; }
    evalForm = { techScore: Math.round(radarScores.tech), effectScore: Math.round(radarScores.effect), safetyScore: Math.round(radarScores.safety), stabilityScore: Math.round(radarScores.stability), triggerType: 'manual', reason: '' };
    evalErrorMsg = '';
    evalModal = true;
  }
  async function submitEval() {
    if (!evalModelId) { evalErrorMsg = '请选择模型'; return; }
    if (!evalForm.reason.trim()) { evalErrorMsg = '发起复评必须填写原因（人工原因必填）'; return; }
    const vals = [evalForm.techScore, evalForm.effectScore, evalForm.safetyScore, evalForm.stabilityScore];
    if (vals.some((v) => !Number.isFinite(Number(v)) || Number(v) < 0 || Number(v) > 100)) { evalErrorMsg = '四维评分必须在 0–100 之间'; return; }
    evalSaving = true; evalErrorMsg = '';
    try {
      const res = await apiJson<any>(`/models/${encodeURIComponent(evalModelId)}/evaluate`, 'POST', {
        techScore: Math.round(Number(evalForm.techScore)), effectScore: Math.round(Number(evalForm.effectScore)),
        safetyScore: Math.round(Number(evalForm.safetyScore)), stabilityScore: Math.round(Number(evalForm.stabilityScore)),
        triggerType: evalForm.triggerType, reason: evalForm.reason.trim(),
      });
      const rec = res.data;
      evalRecords = [rec, ...evalRecords];
      toast('四维能力评估已提交，结果已写入评估记录');
      evalModal = false;
      loadModels();
    } catch (e: any) { evalErrorMsg = errText(e); }
    finally { evalSaving = false; }
  }

  // ---------- Supplier ----------
  let supplierEditOpen = $state(false);
  let supplierEdit = $state<any>(null);
  let supplierSaving = $state(false);
  let supplierError = $state('');
  let supplierProbe = $state<any>(null);
  let supplierProbeName = $state('');
  let supplierConfirm = $state<{ open: boolean; sup: any; loading: boolean; error: string }>({ open: false, sup: null, loading: false, error: '' });
  function editSupplier(s: any) {
    if (!canManageSuppliers($role)) return;
    supplierEdit = { ...s };
    supplierError = '';
    supplierEditOpen = true;
  }
  async function saveSupplier() {
    if (!supplierEdit) return;
    supplierSaving = true; supplierError = '';
    try {
      const res = await apiJson<any>(`/suppliers/${encodeURIComponent(supplierEdit.id)}`, 'PATCH', {
        id: supplierEdit.id, name: supplierEdit.name, contact: supplierEdit.contact, protocolTemplate: supplierEdit.protocolTemplate,
        policy: supplierEdit.policy, zdr: supplierEdit.zdr, endpoint: supplierEdit.endpoint, status: supplierEdit.status,
      });
      toast('供应商配置已保存');
      supplierEditOpen = false;
      await loadSuppliers();
    } catch (e: any) { supplierError = errText(e); }
    finally { supplierSaving = false; }
  }
  async function probeSupplierRow(s: any) {
    supplierProbeName = s.name;
    try {
      const res = await apiJson<any>(`/suppliers/${encodeURIComponent(s.id)}/probe`, 'POST', {});
      supplierProbe = res.data;
      toast('供应商连通探测已返回结果');
    } catch (e: any) { toast(errText(e), 'error'); }
  }
  async function toggleSupplierStatus() {
    if (!supplierConfirm.sup) return;
    supplierConfirm = { ...supplierConfirm, loading: true, error: '' };
    try {
      const target = supplierConfirm.sup.status === '启用' ? '停用' : '启用';
      const res = await apiJson<any>(`/suppliers/${encodeURIComponent(supplierConfirm.sup.id)}`, 'PATCH', { ...supplierConfirm.sup, status: target });
      toast(target === '停用' ? '供应商已停用，不参与路由，历史数据保留' : '供应商已启用');
      supplierConfirm = { open: false, sup: null, loading: false, error: '' };
      await loadSuppliers();
    } catch (e: any) { supplierConfirm = { ...supplierConfirm, loading: false, error: errText(e) }; }
  }
  function askSupplierToggle(s: any) { supplierConfirm = { open: true, sup: s, loading: false, error: '' }; }

  // ---------- Admission ----------
  let admitOpen = $state(false);
  let admitModel = $state<any>(null);
  let admitStep = $state(1);
  let admitDecision = $state<'approve' | 'reject'>('approve');
  let admitComment = $state('');
  let admitSaving = $state(false);
  let admitError = $state('');
  function openAdmit(m: any) {
    if (!canManageModels($role)) return;
    admitModel = m; admitStep = Number(m.admissionStep || 1); admitDecision = 'approve'; admitComment = ''; admitError = ''; admitOpen = true;
  }
  async function submitAdmit() {
    if (!admitModel) return;
    if (admitDecision === 'reject' && !admitComment.trim()) { admitError = '驳回必须填写原因'; return; }
    admitSaving = true; admitError = '';
    try {
      await apiJson<any>(`/models/${encodeURIComponent(admitModel.id)}/admit`, 'POST', { step: Number(admitStep), decision: admitDecision, comment: admitComment.trim() });
      toast(admitDecision === 'approve' ? '准入步骤已推进' : '准入申请已驳回');
      admitOpen = false;
      loadModels();
    } catch (e: any) { admitError = errText(e); }
    finally { admitSaving = false; }
  }

  // ---------- Plaza ----------
  let plazaQ = $state('');
  let plazaType = $state('');
  let plazaVendor = $state('');
  let plazaStatus = $state('');
  let plazaSort = $state('score');
  let plazaModels = $derived.by(() => {
    let rows = models.filter((m) => ['公开上线', '即将下线'].includes(m.status));
    if (plazaQ.trim()) {
      const q = plazaQ.trim().toLowerCase();
      rows = rows.filter((m) => `${m.id} ${m.name} ${(m.tags || []).join(' ')} ${m.vendor || ''}`.toLowerCase().includes(q));
    }
    if (plazaType) rows = rows.filter((m) => (m.capabilityType || m.type) === plazaType);
    if (plazaVendor) rows = rows.filter((m) => (m.vendor || m.supplierId) === plazaVendor);
    if (plazaStatus) rows = rows.filter((m) => m.status === plazaStatus);
    const arr = [...rows];
    if (plazaSort === 'ttft') arr.sort((a, b) => Number(a.ttftMs || 99999) - Number(b.ttftMs || 99999));
    else if (plazaSort === 'price') arr.sort((a, b) => Number(b.score || 0) - Number(a.score || 0));
    else arr.sort((a, b) => Number(b.score || 0) - Number(a.score || 0));
    return arr;
  });
  let plazaTypes = $derived([...new Set(models.filter((m) => ['公开上线', '即将下线'].includes(m.status)).map((m) => m.capabilityType || m.type).filter(Boolean))]);
  let plazaVendors = $derived([...new Set(models.filter((m) => ['公开上线', '即将下线'].includes(m.status)).map((m) => m.vendor || m.supplierId).filter(Boolean))]);

  // ---------- Usage ----------
  let usageRange = $state('7d');
  let usage = $state<any>(null);
  let usageLoading = $state(false);
  let usageError = $state('');
  let usageRequestId = $state('');
  let exportLoading = $state(false);
  async function loadUsage() {
    usageLoading = true; usageError = ''; usageRequestId = '';
    try {
      const res = await apiJson<any>(`/usage/stats?range=${encodeURIComponent(usageRange)}`);
      usage = res.data;
    } catch (e: any) { usageError = e?.message || '使用统计加载失败'; usageRequestId = e?.requestId || ''; }
    finally { usageLoading = false; }
  }
  $effect(() => { usageRange; $role; if (activeTab === 3 && (subTab === 3 || subTab === 6)) loadUsage(); });
  async function exportUsage() {
    exportLoading = true;
    try {
      await apiDownload(`/usage/export?range=${encodeURIComponent(usageRange)}`, `MoMA-usage-${usageRange}.csv`);
      toast('调用明细已导出为 CSV');
    } catch (e: any) { toast(errText(e), 'error'); }
    finally { exportLoading = false; }
  }

  // ---------- Operations / org / approvals ----------
  let approvals = $state<any[]>([]);
  let approvalsLoading = $state(false);
  let approvalsError = $state('');
  let approvalAction = $state<{ open: boolean; row: any; decision: string; comment: string; loading: boolean; error: string }>({ open: false, row: null, decision: 'approve', comment: '', loading: false, error: '' });
  async function loadApprovals() {
    if (!canSysRead($role)) { approvals = []; return; }
    approvalsLoading = true; approvalsError = '';
    try {
      const res = await apiJson<any>('/sys/approvals?pageSize=20');
      approvals = listOf(res.data);
    } catch (e: any) { approvalsError = e?.message || '审批列表加载失败'; }
    finally { approvalsLoading = false; }
  }
  function openApproval(row: any, decision: string) {
    approvalAction = { open: true, row, decision, comment: '', loading: false, error: '' };
  }
  async function submitApproval() {
    if (!approvalAction.row) return;
    if (approvalAction.decision === 'reject' && !approvalAction.comment.trim()) { approvalAction = { ...approvalAction, error: '驳回必须填写原因' }; return; }
    approvalAction = { ...approvalAction, loading: true, error: '' };
    try {
      await apiJson<any>(`/sys/approvals/${encodeURIComponent(approvalAction.row.id)}/decide`, 'POST', {
        decision: approvalAction.decision, comment: approvalAction.comment.trim(),
      });
      toast(approvalAction.decision === 'approve' ? '审批已通过并即时生效' : '审批已驳回');
      approvalAction = { open: false, row: null, decision: 'approve', comment: '', loading: false, error: '' };
      loadApprovals();
    } catch (e: any) { approvalAction = { ...approvalAction, loading: false, error: errText(e) }; }
  }
  let orgs = $state<any[]>([]);
  let orgsLoading = $state(false);
  let orgsError = $state('');
  async function loadOrgs() {
    if (!canSysRead($role)) { orgs = []; return; }
    orgsLoading = true; orgsError = '';
    try { const res = await apiJson<any>('/sys/orgs'); orgs = listOf(res.data); }
    catch (e: any) { orgsError = e?.message || '组织树加载失败'; }
    finally { orgsLoading = false; }
  }
  function orgChildren(parentId: any) { return orgs.filter((o) => (o.parentId || null) === (parentId || null)); }

  // ---------- API code ----------
  const API_SAMPLE = `POST /v1/chat/completions\nAuthorization: Bearer <动态令牌>\nX-MoMA-Domain: agriculture\nX-MoMA-Scenario: pest-diagnosis\nX-MoMA-App: plant-protection-agent\n\n{\n  "model": "moma-agri-72b",\n  "messages": [{"role": "user", "content": "水稻纹枯病如何防治？"}],\n  "temperature": 0.3,\n  "stream": false,\n  "routing": {"strategy": "balanced", "fallback": ["agri-crop-13b"]}\n}`;
  const API_CARDS = [
    { title: '基础语言模型 API', desc: '对话、Anthropic Messages、多轮对话、深度思考、函数调用、查询模型列表' },
    { title: '多模态模型 API', desc: '图片理解、视频理解、图片/视频生成、视频生成任务创建/查询/取消' },
    { title: 'API Key 管理 API', desc: '密钥创建、删除、更新、查询与列表查询' },
    { title: '会话 API', desc: '会话创建、详情、列表、清除上下文与会话删除' },
    { title: '文件 API', desc: '文件上传、下载与详情查看' },
    { title: '协议适配', desc: '开放接口协议、火山引擎接口协议、磐智平台双向适配，插件化扩展' },
  ];
  let canManageModel = $derived(canManageModels($role));
  let canManageSup = $derived(canManageSuppliers($role));
  let canUseTrial = $derived(canTrial($role));
</script>

<div class="tabs">
  {#each TABS as t, i}
    {#if !isGuest || i === 3}
      <button class="tab {activeTab === i ? 'active' : ''}" type="button" onclick={() => { activeTab = i; }}>{t}</button>
    {/if}
  {/each}
</div>

{#if activeTab === 0}
  <div class="card">
    <div class="steps">
      {#each [['注册申请', '基本信息/端点/参数'], ['信息校验', '完整性与规范性'], ['连通验证', '端点探测'], ['能力评估', '四维量化'], ['灰度试运行', '小范围低流量'], ['正式入库', '公开上线'], ['运营监测', '持续进化']] as [t, d], i}
        <div class="step-item {i < 5 ? 'done' : ''}"><div class="s-num">{i + 1}</div><div class="s-t">{t}</div><div class="s-d">{d}</div></div>
      {/each}
    </div>
    <div class="alert">模型状态按「待校验 → 灰度 → 公开上线 → 即将下线 → 下线」单向演进；灰度模型仅对指定测试应用开放，不进入模型服务广场公开目录；连续评估不达标触发下架评审。所有状态变更记录操作人、时间与原因。</div>
    <div class="grid g4 tight">
      <div class="feature-card"><span class="feature-icon">▤</span><h4>模型分类管理</h4><p>语言 / 视频 / 语音生成 / 语音识别 / 图像 / 嵌入式表示 / 重排序，分类维度可新增调整。</p></div>
      <div class="feature-card"><span class="feature-icon">◈</span><h4>模态管理</h4><p>登记输入与输出模态（文本、图像、视频、语音），为能力检索与路由提供准确依据。</p></div>
      <div class="feature-card"><span class="feature-icon">⇄</span><h4>版本管理</h4><p>同一模型多版本并存登记与状态管理，支持版本间能力差异说明与调用切换。</p></div>
      <div class="feature-card"><span class="feature-icon">✦</span><h4>标签检索</h4><p>能力标签、场景标签、质量标签组合检索，快速定位适配模型。</p></div>
    </div>
  </div>

  <div class="card">
    <div class="toolbar">
      <div><div class="card-title">模型资源池清单</div><div class="card-sub">共 {filteredModels.length} 个模型 · 演示数据 · 2026-12</div></div>
      <div class="filters">
        <input class="input sm wide" type="search" placeholder="搜索模型 ID / 名称 / 标签" aria-label="搜索模型" bind:value={poolQuery} />
        <div class="select-wrap"><select class="select sm" aria-label="模型状态筛选" bind:value={poolStatus}>
          <option value="">全部状态</option><option>待校验</option><option>灰度</option><option>公开上线</option><option>即将下线</option><option>下线</option>
        </select></div>
        {#if canManageModel}
          <button class="btn primary sm" type="button" data-testid="register-model" onclick={openRegister}>+ 注册模型</button>
        {:else}
          <span class="tag">只读</span>
        {/if}
      </div>
    </div>
    {#if modelsLoading}
      <LoadingState text="正在加载模型资源池…" />
    {:else if modelsError}
      <ErrorState message={modelsError} requestId={modelsRequestId} onretry={loadModels} />
    {:else if !pagedModels.length}
      <EmptyState title={models.length ? '当前筛选条件下没有模型' : '模型资源池为空'} desc={models.length ? '调整搜索关键词或状态筛选条件后重试。' : '注册第一个模型并完成校验、评估与准入，或前往供应商快速接入批量纳管。'} actionLabel={models.length ? '清除筛选' : (canManageModel ? '注册模型' : '刷新')} onaction={() => { if (models.length) { poolQuery = ''; poolStatus = ''; } else if (canManageModel) openRegister(); else loadModels(); }} />
    {:else}
      <div class="table-wrap">
        <table class="data-table" data-testid="pool-table">
          <thead><tr><th>模型 ID</th><th>模型名称</th><th>类型 / 模态</th><th>供应商</th><th>版本</th><th>四维评分</th><th>状态</th><th>操作</th></tr></thead>
          <tbody>
            {#each pagedModels as m (m.id)}
              <tr>
                <td class="mono">{m.id}</td>
                <td class="bold">{m.name}</td>
                <td>{m.capabilityType || m.type || '-'} · {m.modality || `${m.inputModality || '-'}/${m.outputModality || '-'}`}</td>
                <td>{m.vendor || m.supplierId || '-'}</td>
                <td>{m.version || '-'}</td>
                <td><div class="row" style="gap:6px"><div class="progress" style="min-width:62px"><i style="width:{Math.min(100, Number(m.score || 0))}%"></i></div><span class="small">{m.score ?? '-'}</span></div></td>
                <td><StatusTag status={m.status} /></td>
                <td class="actions">
                  <button class="link-btn" type="button" onclick={() => openDetail(m)}>详情</button>
                  {#if canManageModel}<button class="link-btn" type="button" onclick={() => openAdmit(m)}>准入</button>{/if}
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
      <div class="pager">
        <span>第 {poolPage} / {poolPages} 页 · 每页 {poolPageSize} 条 · 共 {filteredModels.length} 条</span>
        <div class="row">
          <button class="btn sm" type="button" disabled={poolPage <= 1} onclick={() => (poolPage -= 1)}>上一页</button>
          <button class="btn sm" type="button" disabled={poolPage >= poolPages} onclick={() => (poolPage += 1)}>下一页</button>
        </div>
      </div>
    {/if}
  </div>
{:else if activeTab === 1}
  <div class="card">
    <div class="alert">评估流程：指标采集 → 指标计算 → 综合评级 → 结果发布 → 定期复评。月度常规复评，重大版本更新或服务中断触发即时复评；任一维度低于 60 分触发下架评审。</div>
    <div class="row between" style="margin-bottom:12px">
      <div class="row">
        <label class="small" for="eval-model">评估模型</label>
        <div class="select-wrap" style="min-width:260px"><select id="eval-model" class="select sm" aria-label="选择评估模型" bind:value={evalModelId}>
          {#each models as m}<option value={m.id}>{m.name}（{m.id}）</option>{/each}
        </select></div>
      </div>
      {#if isOps($role)}
        <button class="btn primary" type="button" onclick={openEvalModal}>发起复评</button>
      {:else}
        <span class="tag">只读</span>
      {/if}
    </div>
    {#if !models.length && !modelsLoading}
      <EmptyState title="暂无可评估模型" desc="请先注册模型或检查模型资源池。" actionLabel="前往模型资源池" onaction={() => (activeTab = 0)} />
    {:else if evalModel}
      <div class="grid g2">
        <div class="card" data-testid="eval-radar" style="margin-top:0">
          <div class="card-head">
            <div><div class="card-title" style="font-size:15px">四维能力雷达 · {evalModel.name}</div><div class="card-sub">{latestEval ? `来自最新评估记录（${{ manual: '人工', regular: '常规(月度)', instant: '即时(版本/故障)' }[latestEval.triggerType] || latestEval.triggerType || '-'}）` : '尚未加载到评估记录；当前为由模型指标推导的演示展示值'}</div></div>
            <span class="tag orange">演示数据 · 2026-12</span>
          </div>
          <RadarChart scores={radarScores} />
          {#if downReview}<div class="alert err" style="margin-top:8px">单维评分低于 60 阈值，触发下架评审；请核对评估记录并安排复评。</div>{/if}
        </div>
        <div class="stack">
          <div class="grid g2 tight" style="margin-bottom:0">
            <div class="stat"><div class="k">技术性能</div><div class="v" style="font-size:20px">{radarScores.tech}</div><div class="d">TTFT / 吞吐 / 并发承载</div></div>
            <div class="stat"><div class="k">推理效果</div><div class="v" style="font-size:20px">{radarScores.effect}</div><div class="d">测试集对比 / 场景适配</div></div>
            <div class="stat"><div class="k">安全与合规</div><div class="v" style="font-size:20px">{radarScores.safety}</div><div class="d">零数据留存 / 内容安全</div></div>
            <div class="stat"><div class="k">服务稳定性</div><div class="v" style="font-size:20px">{radarScores.stability}</div><div class="d">正常运行时间 / 故障恢复</div></div>
          </div>
          <div class="card" style="background:var(--color-bg-surface)">
            <div class="small bold" style="margin-bottom:6px">当前模型</div>
            <div class="kv">
              <span class="k">模型 ID</span><span class="v mono">{evalModel.id}</span>
              <span class="k">综合评分</span><span class="v">{evalModel.score ?? '-'} · {evalModel.grade || '-'}</span>
              <span class="k">状态</span><span class="v"><StatusTag status={evalModel.status} /></span>
              <span class="k">低维阈值</span><span class="v">{downReview ? '触发下架评审' : '未低于 60 阈值'}</span>
            </div>
          </div>
        </div>
      </div>
      <div class="divider"></div>
      <div class="card-head"><div class="card-title" style="font-size:15px">评估记录</div><button class="btn sm" type="button" onclick={() => loadEvalFor(evalModelId)} disabled={evalLoading}>{evalLoading ? '刷新中…' : '刷新记录'}</button></div>
      {#if evalLoading}
        <LoadingState text="正在加载评估记录…" />
      {:else if evalError}
        <ErrorState message={evalError} onretry={() => loadEvalFor(evalModelId)} />
      {:else if !evalRecords.length}
        <EmptyState title="暂无评估记录" desc="发起一次人工复评后，将在此展示四维评分、综合评级与准入结论。" actionLabel={isOps($role) ? '发起复评' : ''} onaction={isOps($role) ? openEvalModal : undefined} />
      {:else}
        <div class="table-wrap">
          <table class="data-table" style="min-width:860px">
            <thead><tr><th>时间</th><th>触发类型</th><th>技术性能</th><th>推理效果</th><th>安全合规</th><th>稳定性</th><th>综合</th><th>评级 / 结论</th><th>原因</th></tr></thead>
            <tbody>
              {#each evalRecords as r}
                <tr>
                  <td class="small">{fmtDate(r.createdAt)}</td>
                  <td>{{ manual: '人工', regular: '常规(月度)', instant: '即时(版本/故障)', '人工': '人工', '常规(月度)': '常规(月度)', '即时(版本/故障)': '即时(版本/故障)' }[r.triggerType] || r.triggerType || '-'}</td>
                  <td class="cell-num">{r.techScore ?? '-'}</td>
                  <td class="cell-num">{r.effectScore ?? '-'}</td>
                  <td class="cell-num">{r.safetyScore ?? '-'}</td>
                  <td class="cell-num">{r.stabilityScore ?? '-'}</td>
                  <td class="cell-num"><b>{r.totalScore ?? '-'}</b></td>
                  <td>{r.grade || '-'} · <StatusTag status={r.conclusion || '-'} /></td>
                  <td>{r.reason || '-'}</td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
      {/if}
    {/if}
  </div>
{:else if activeTab === 2}
  <div class="card">
    <div class="steps">
      {#each [['接入申请', '供应商材料/隐私政策'], ['材料核验', '完整性与有效性'], ['技术评估', '四维能力评估'], ['安全审查', '数据保护/版权'], ['协议签署', '服务边界与 SLA'], ['灰度验证', '通过方可公开上线']] as [t, d], i}
        <div class="step-item {i < 3 ? 'done' : ''}"><div class="s-num">{i + 1}</div><div class="s-t">{t}</div><div class="s-d">{d}</div></div>
      {/each}
    </div>
    <div class="alert">模型状态：灰度（仅指定测试范围）→ 公开上线（纳入模型服务广场）→ 即将下线（提前公示，留迁移窗口）→ 下线（停止对外调用，保留历史审计数据）。全部状态变更记录操作人、时间与原因。</div>
    <div class="toolbar">
      <div><div class="card-title" style="font-size:15px">模型准入办理</div><div class="card-sub">按六步流程推进或驳回；驳回必须填写原因</div></div>
    </div>
    {#if modelsLoading}
      <LoadingState text="正在加载模型准入清单…" />
    {:else if modelsError}
      <ErrorState message={modelsError} requestId={modelsRequestId} onretry={loadModels} />
    {:else if !models.length}
      <EmptyState title="暂无可办理准入的模型" desc="请先在模型资源池注册模型。" actionLabel="前往模型资源池" onaction={() => (activeTab = 0)} />
    {:else}
      <div class="table-wrap" style="margin-bottom:14px">
        <table class="data-table compact" style="min-width:720px">
          <thead><tr><th>模型</th><th>供应商</th><th>当前状态</th><th>评分</th><th>操作</th></tr></thead>
          <tbody>
            {#each models.slice(0, 8) as m}
              <tr>
                <td><span class="bold">{m.name}</span><span class="mono muted" style="margin-left:6px">{m.id}</span></td>
                <td>{m.vendor || m.supplierId || '-'}</td>
                <td><StatusTag status={m.status} /></td>
                <td class="cell-num">{m.score ?? '-'}</td>
                <td class="actions">
                  {#if canManageModel}<button class="link-btn" type="button" onclick={() => openAdmit(m)}>推进准入</button>{/if}
                  <button class="link-btn" type="button" onclick={() => openDetail(m)}>详情</button>
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    {/if}
  </div>

  <div class="card">
    <div class="toolbar">
      <div><div class="card-title">供应商纳管</div><div class="card-sub">新增 / 编辑 / 停用 / 连通探测；停用需二次确认，不参与路由，历史保留</div></div>
      <span class="tag">演示注册信息</span>
    </div>
    {#if supplierProbe}<div class="alert ok">连通探测 · {supplierProbeName}：<StatusTag status={supplierProbe.status || (supplierProbe.statusCode === 200 ? '通过' : '失败')} /> · 延迟 {supplierProbe.latencyMs ?? '-'} ms {#if supplierProbe.reason}· {supplierProbe.reason}{/if}</div>{/if}
    {#if suppliersLoading}
      <LoadingState text="正在加载供应商…" />
    {:else if suppliersError}
      <ErrorState message={suppliersError} requestId={suppliersRequestId} onretry={loadSuppliers} />
    {:else if !suppliers.length}
      <EmptyState title="暂无供应商" desc="使用下方三步向导注册供应商并纳管模型。" actionLabel="刷新" onaction={loadSuppliers} />
    {:else}
      <div class="table-wrap">
        <table class="data-table" style="min-width:900px">
          <thead><tr><th>供应商 ID</th><th>供应商名称</th><th>联系方式</th><th>模型数</th><th>数据政策</th><th>零数据留存</th><th>状态</th><th>操作</th></tr></thead>
          <tbody>
            {#each suppliers as s}
              <tr>
                <td class="mono">{s.id}</td>
                <td class="bold">{s.name}</td>
                <td>{s.contact || '-'}</td>
                <td>{s.models?.length ?? s.models ?? '-'}</td>
                <td>{s.policy || '-'}</td>
                <td>{#if s.zdr === '支持' || s.zdr === true}<span class="tag green">支持</span>{:else}<span class="tag orange">不支持</span>{/if}</td>
                <td><StatusTag status={s.status} /></td>
                <td class="actions">
                  {#if canManageSup}
                    <button class="link-btn" type="button" onclick={() => editSupplier(s)}>编辑</button>
                    <button class="link-btn" type="button" onclick={() => probeSupplierRow(s)}>探测</button>
                    <button class="link-btn danger" type="button" onclick={() => askSupplierToggle(s)}>{s.status === '启用' ? '停用' : '启用'}</button>
                  {:else}
                    <span class="small muted">只读</span>
                  {/if}
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    {/if}
  </div>

  <SupplierWizard canManageOverride={canManageSup} ondone={loadSuppliers} />
{:else if activeTab === 3}
  <div class="subtabs">
    {#each SUBTABS as t, i}
      {#if !isGuest || i === 0}
        <button class="subtab {subTab === i ? 'active' : ''}" type="button" onclick={() => (subTab = i)}>{t}</button>
      {/if}
    {/each}
  </div>

  {#if subTab === 0}
    <div data-testid="model-plaza">
      <div class="card">
        <div class="toolbar">
          <div><div class="card-title">模型服务广场</div><div class="card-sub">统一发现 · 筛选 · 模型详情与在线体验；公开目录仅展示公开上线与即将下线模型，灰度模型不进入公开目录</div></div>
          <span class="tag orange">演示数据 · 2026-12</span>
        </div>
        <div class="filters" style="margin-bottom:12px">
          <input class="input sm wide" type="search" placeholder="搜索模型 ID / 名称 / 标签" aria-label="搜索模型广场" bind:value={plazaQ} />
          <div class="select-wrap"><select class="select sm" aria-label="类型筛选" bind:value={plazaType}><option value="">全部类型</option>{#each plazaTypes as t}<option value={t}>{t}</option>{/each}</select></div>
          <div class="select-wrap"><select class="select sm" aria-label="供应商筛选" bind:value={plazaVendor}><option value="">全部供应商</option>{#each plazaVendors as v}<option value={v}>{v}</option>{/each}</select></div>
          <div class="select-wrap"><select class="select sm" aria-label="状态筛选" bind:value={plazaStatus}><option value="">全部状态</option><option>公开上线</option><option>即将下线</option></select></div>
          <div class="select-wrap"><select class="select sm" aria-label="排序" bind:value={plazaSort}><option value="score">按综合评分</option><option value="ttft">按首Token延迟</option><option value="price">按性价比</option></select></div>
        </div>
        {#if modelsLoading}
          <LoadingState text="正在加载模型服务广场…" />
        {:else if modelsError}
          <ErrorState message={modelsError} requestId={modelsRequestId} onretry={loadModels} />
        {:else if !plazaModels.length}
          <EmptyState title="暂无匹配的公开模型" desc={models.length ? '调整筛选条件，或前往模型资源池查看已纳管模型。' : '当前尚无公开上线模型；可前往模型资源池注册模型并完成准入。'} actionLabel={models.length ? '清除筛选' : '前往模型资源池'} onaction={() => { if (models.length) { plazaQ = ''; plazaType = ''; plazaVendor = ''; plazaStatus = ''; } else activeTab = 0; }} />
        {:else}
          <div class="grid g3 tight" style="margin-bottom:0">
            {#each plazaModels as m (m.id)}
              <button class="feature-card" type="button" data-testid="model-card" onclick={() => openDetail(m)} style="text-align:left">
                <div class="row between">
                  <div style="min-width:0"><div class="bold" style="font-size:14px">{m.name}</div><div class="mono muted">{m.id}</div></div>
                  <StatusTag status={m.status} />
                </div>
                <div class="tag-row"><span class="tag blue">{m.capabilityType || m.type || '-'}</span><span class="tag cyan">{m.modality || `${m.inputModality || '-'}→${m.outputModality || '-'}`}</span><span class="tag">上下文 {m.contextLen || m.ctx || '-'}</span></div>
                <p>{m.description || m.desc || '-'}</p>
                <div class="row between small" style="border-top:1px solid var(--color-divider-muted);padding-top:8px;width:100%">
                  <span>TTFT <b>{m.ttftMs ?? m.ttft ?? '-'}ms</b></span><span>吞吐 <b>{m.tps ?? '-'} t/s</b></span><span>评分 <b style="color:var(--color-primary-600)">{m.score ?? '-'}</b></span>
                </div>
                <div class="btn-row" style="width:100%">
                  <span class="btn sm primary" role="button">查看详情</span>
                  {#if !canUseTrial}<span class="tag">访客只读</span>{/if}
                </div>
              </button>
            {/each}
          </div>
        {/if}
      </div>
    </div>
  {:else if subTab === 1}
    <KeyPanel />
  {:else if subTab === 2}
    <div class="tabs" style="margin-bottom:12px"><div class="tab active">调用路由与偏好设置</div></div>
    <RoutePrefEditor canEdit={isOps($role)} />
    <RoutePreviewPanel title="路由决策实时预演" />
  {:else if subTab === 3}
    <div class="card">
      <div class="card-head">
        <div><div class="card-title">个人使用与调用统计</div><div class="card-sub">统计口径统一 · 演示数据 · 2026-12</div></div>
        <div class="filters">
          {#each [['7d', '近 7 日'], ['30d', '近 30 日'], ['1y', '近 1 年']] as [v, label]}
            <button class="subtab {usageRange === v ? 'active' : ''}" type="button" onclick={() => (usageRange = v)}>{label}</button>
          {/each}
          <button class="btn sm" type="button" data-testid="usage-export" onclick={exportUsage} disabled={exportLoading}>{exportLoading ? '导出中…' : '导出明细表格'}</button>
        </div>
      </div>
      {#if usageLoading && !usage}
        <LoadingState text="正在加载使用统计…" />
      {:else if usageError}
        <ErrorState message={usageError} requestId={usageRequestId} onretry={loadUsage} />
      {:else if usage}
        <div class="grid g4">
          <div class="stat"><div class="k">积分余额</div><div class="v">{fmtNum(usage.balance)}</div><div class="d">演示数据</div></div>
          <div class="stat"><div class="k">模型调用次数</div><div class="v">{fmtNum(usage.calls)}</div><div class="d">统一计量</div></div>
          <div class="stat"><div class="k">Token 消耗</div><div class="v">{fmtCompact(Number(usage.inputTokens || 0) + Number(usage.outputTokens || 0))}</div><div class="d">输入 {fmtCompact(usage.inputTokens)} · 输出 {fmtCompact(usage.outputTokens)}</div></div>
          <div class="stat"><div class="k">生成数量（图/视频）</div><div class="v">{fmtNum(Number(usage.images || 0) + Number(usage.videos || 0))}</div><div class="d">图片 {fmtNum(usage.images)} · 视频 {fmtNum(usage.videos)}</div></div>
        </div>
        <div class="grid g2">
          <div class="card" style="margin-top:0"><div class="card-title" style="font-size:15px">Token 消耗趋势</div><LineChart data={(usage.trend || []).map((t: any) => ({ label: t.day || t.label, value: t.tokens ?? t.value ?? 0 }))} /></div>
          <div class="card" style="margin-top:0"><div class="card-title" style="font-size:15px">模型调用分布</div><DonutChart data={(usage.modelShare || []).map((s: any) => ({ label: s.model || s.label, value: s.calls ?? s.value ?? 0 }))} unit="次" /></div>
        </div>
        <div class="card">
          <div class="card-title" style="font-size:15px">调用明细日志</div>
          {#if (usage.recentLogs || []).length}
            <div class="table-wrap" style="margin-top:8px"><table class="data-table compact" data-testid="token-table" style="min-width:820px">
              <thead><tr><th>时间</th><th>调用密钥</th><th>调用对象</th><th>首Token延迟</th><th>吞吐量</th><th>消耗 Token</th><th>积分</th></tr></thead>
              <tbody>{#each usage.recentLogs as l}<tr><td class="small">{l.time}</td><td class="mono">{l.key}</td><td class="mono">{l.model}</td><td class="cell-num">{l.ttftMs}ms</td><td class="cell-num">{l.tps}</td><td class="cell-num">{fmtNum(l.tokens)}</td><td class="cell-num">{l.credits}</td></tr>{/each}</tbody>
            </table></div>
          {:else}
            <EmptyState title="暂无调用明细" desc="有真实或演示调用后，将在此展示明细并支持导出 CSV。" />
          {/if}
        </div>
      {:else}
        <EmptyState title="暂无使用统计" desc="切换统计范围或稍后重试。" actionLabel="刷新" onaction={loadUsage} />
      {/if}
    </div>
  {:else if subTab === 4}
    <div class="grid g4 tight">
      <button class="feature-card" type="button" onclick={() => (activeTab = 0)}><span class="feature-icon">▣</span><h4>模型管理</h4><p>配置模型名称、版本、能力类型、上下文长度与默认参数；管理灰度/公开上线/下线状态与置顶、即将下线标签。</p></button>
      <button class="feature-card" type="button" onclick={() => (activeTab = 2)}><span class="feature-icon">◈</span><h4>供应商管理</h4><p>供应商基础信息、状态启停、端点与调用参数配置。</p></button>
      <button class="feature-card" type="button" onclick={() => (subTab = 0)}><span class="feature-icon">✦</span><h4>模型服务广场</h4><p>查看公开目录、模型详情与在线试用。</p></button>
      <button class="feature-card" type="button" onclick={() => navigate('/sysmgmt')}><span class="feature-icon">⛨</span><h4>用户权限与运营管控</h4><p>接口权限申请审批、灰度模型权限、用户限流额度、审计日志。</p></button>
    </div>
    <div class="card">
      <div class="card-head"><div><div class="card-title">应用接口权限申请审批</div><div class="card-sub">通过后即时生效并通知、全程留痕；驳回必须原因</div></div><span class="tag orange">演示数据 · 2026-12</span></div>
      {#if !canSysRead($role)}
        <div class="alert warn">当前角色仅可查看本应用的密钥与使用统计，接口权限审批需运营人员或平台管理员权限。</div>
      {:else if approvalsLoading}
        <LoadingState text="正在加载审批列表…" />
      {:else if approvalsError}
        <ErrorState message={approvalsError} onretry={loadApprovals} />
      {:else if !approvals.length}
        <EmptyState title="暂无审批事项" desc="可在系统管理提交权限申请后查看审批。"/>
      {:else}
        <div class="table-wrap"><table class="data-table compact" style="min-width:760px">
          <thead><tr><th>申请用户</th><th>申请内容</th><th>所属组织</th><th>申请时间</th><th>状态</th><th>操作</th></tr></thead>
          <tbody>{#each approvals as a}<tr><td>{a.applicant}</td><td>{a.scope}</td><td>{a.orgId}</td><td class="small">{fmtDate(a.createdAt)}</td><td><StatusTag status={a.status} /></td><td class="actions">{#if a.status === '待审批' && isOps($role)}<button class="link-btn" type="button" onclick={() => openApproval(a, 'approve')}>通过</button><button class="link-btn danger" type="button" onclick={() => openApproval(a, 'reject')}>驳回</button>{:else}<span class="small muted">{a.comment || '—'}</span>{/if}</td></tr>{/each}</tbody>
        </table></div>
      {/if}
    </div>
  {:else if subTab === 5}
    <div class="card">
      <div class="card-head"><div><div class="card-title">分级权限使用</div><div class="card-sub">平台能力侧接入模型类型与统一计量规则；多层级组织架构分级分权使用</div></div></div>
      <div class="alert">平台能力侧：接入模型类型（文本/多模态理解/图片生成/视频生成/语音生成/语音识别）；统一接口协议（开放接口对话/响应协议、类人机对话协议）；统一计量规则（Token、输入字符数、生成音频时长）。</div>
      {#if !canSysRead($role)}
        <div class="alert warn">当前角色无组织分级权限视图，组织创建与权限配置需平台管理员权限。</div>
      {:else if orgsLoading}
        <LoadingState text="正在加载组织架构…" />
      {:else if orgsError}
        <ErrorState message={orgsError} onretry={loadOrgs} />
      {:else if !orgs.length}
        <EmptyState title="暂无组织数据" desc="可在系统管理创建组织并分配权限。" actionLabel="前往系统管理" onaction={() => navigate('/sysmgmt')} />
      {:else}
        {#each orgChildren(null) as root}
          <div class="org-node">
            <div class="row between"><span class="bold">{root.name}</span><span class="tag blue">{root.adminUser || '-'} · {root.level || '-'}</span></div>
            {#if orgChildren(root.id).length}
              <div class="org-children">
                {#each orgChildren(root.id) as lvl2}
                  <div class="org-node">
                    <div class="row between"><span class="bold">{lvl2.name}</span><span class="tag cyan">{lvl2.type} · 成员 {lvl2.members ?? '-'} · 已授权 {lvl2.authorizedModels ?? '-'} 模型</span></div>
                    {#if orgChildren(lvl2.id).length}
                      <div class="org-children">
                        {#each orgChildren(lvl2.id) as lvl3}
                          <div class="org-node"><div class="row between"><span>{lvl3.name}</span><span class="tag green">成员 {lvl3.members ?? '-'} · 已授权 {lvl3.authorizedModels ?? '-'} 模型</span></div></div>
                        {/each}
                      </div>
                    {/if}
                  </div>
                {/each}
              </div>
            {/if}
          </div>
        {/each}
        <div class="btn-row"><button class="btn sm" type="button" onclick={() => navigate('/sysmgmt')}>前往系统管理 · 组织与权限</button></div>
      {/if}
    </div>
  {:else if subTab === 6}
    <div class="card">
      <div class="card-head">
        <div><div class="card-title">运营看板与统计</div><div class="card-sub">模型调用排行 / 供应商积分消耗 · 演示数据 · 2026-12</div></div>
        <div class="filters">
          {#each [['7d', '近 7 日'], ['30d', '近 30 日'], ['1y', '近 1 年']] as [v, label]}
            <button class="subtab {usageRange === v ? 'active' : ''}" type="button" onclick={() => (usageRange = v)}>{label}</button>
          {/each}
          <button class="btn sm" type="button" onclick={loadUsage} disabled={usageLoading}>刷新</button>
        </div>
      </div>
      {#if usageLoading && !usage}
        <LoadingState text="正在加载运营看板…" />
      {:else if usageError}
        <ErrorState message={usageError} requestId={usageRequestId} onretry={loadUsage} />
      {:else if usage}
        <div class="grid g4">
          <div class="stat"><div class="k">模型调用次数</div><div class="v">{fmtNum(usage.calls)}</div><div class="d">统一计量口径</div></div>
          <div class="stat"><div class="k">Token 消耗</div><div class="v">{fmtCompact(Number(usage.inputTokens || 0) + Number(usage.outputTokens || 0))}</div><div class="d">输入 + 输出</div></div>
          <div class="stat"><div class="k">积分消耗</div><div class="v">{fmtNum((usage.supplierRanking || []).reduce((a: number, b: any) => a + Number(b.credits || 0), 0))}</div><div class="d">各供应商合计</div></div>
          <div class="stat"><div class="k">模型覆盖</div><div class="v">{usage.modelShare?.length || 0}<small>个</small></div><div class="d">有调用的模型数</div></div>
        </div>
        <div class="grid g2">
          <div class="card" style="margin-top:0"><div class="card-title" style="font-size:15px">模型调用排行</div><BarRows data={usage.modelShare || []} unit="次" /></div>
          <div class="card" style="margin-top:0"><div class="card-title" style="font-size:15px">供应商积分消耗排行</div><BarRows data={usage.supplierRanking || []} unit="" color="#00B42A" /></div>
        </div>
        <div class="card">
          <div class="card-title" style="font-size:15px">模型调用排行榜 / 智能体调用排行榜</div>
          <div class="table-wrap" style="margin-top:8px"><table class="data-table compact" style="min-width:620px">
            <thead><tr><th>排名</th><th>模型</th><th>调用次数</th></tr></thead>
            <tbody>{#each [...(usage.modelShare || [])].sort((a: any, b: any) => Number(b.calls || 0) - Number(a.calls || 0)).slice(0, 8) as m, i}<tr><td>{i + 1}</td><td>{m.model}</td><td class="cell-num">{fmtNum(m.calls)}</td></tr>{/each}</tbody>
          </table></div>
        </div>
      {:else}
        <EmptyState title="暂无运营统计数据" desc="切换统计范围或刷新后重试。" actionLabel="刷新" onaction={loadUsage} />
      {/if}
    </div>
  {/if}
{:else if activeTab === 4}
  <div class="card">
    <div class="card-head"><div><div class="card-title">统一 API 接入能力</div><div class="card-sub">统一入口、统一鉴权、统一计量；示例中不包含真实密钥</div></div><span class="tag blue">演示数据 · 2026-12</span></div>
    <div class="grid g3 tight">
      {#each API_CARDS as c}
        <div class="feature-card"><span class="feature-icon">⌘</span><h4>{c.title}</h4><p>{c.desc}</p></div>
      {/each}
    </div>
    <div class="card" style="margin-top:12px">
      <div class="card-head"><div class="card-title" style="font-size:15px">统一模型调用请求与调用上下文</div><span class="tag">请求头携带领域/子领域/场景/应用标识</span></div>
      <CodeBlock code={API_SAMPLE} title="统一模型调用示例" testid="api-sample-code" />
      <div class="hint">示例 Authorization 使用动态令牌占位符；真实调用需在 API 鉴权与调用中创建密钥并生成令牌，不在前端展示密钥明文。</div>
    </div>
    <div class="card" style="margin-top:12px">
      <div class="card-head"><div class="card-title" style="font-size:15px">API 服务能力清单</div><button class="btn sm" type="button" onclick={loadCapabilities} disabled={capabilitiesLoading}>{capabilitiesLoading ? '刷新中…' : '刷新'}</button></div>
      {#if capabilitiesLoading}
        <LoadingState text="正在加载 API 服务能力…" />
      {:else if capabilitiesError}
        <ErrorState message={capabilitiesError} onretry={loadCapabilities} />
      {:else if capabilities}
        {#if (capabilities.apis || []).length}
          <div class="grid g3 tight">
            {#each capabilities.apis as a}<div class="feature-card"><h4>{a.name}</h4><p>{a.desc}</p></div>{/each}
          </div>
        {/if}
        <div class="divider"></div>
        <div class="small bold" style="margin-bottom:6px">六类底层接口服务</div>
        <div class="tag-row">{#each capabilities.underlying || [] as u}<span class="tag cyan">{u}</span>{/each}</div>
      {:else}
        <EmptyState title="暂无 API 服务能力数据" desc="点击刷新重试。" actionLabel="刷新" onaction={loadCapabilities} />
      {/if}
    </div>
  </div>
{:else if activeTab === 5}
  <div class="card">
    <div class="card-head"><div><div class="card-title">供应商快速接入</div><div class="card-sub">模板化配置 · 自动化验证 · 批量接入，十分钟内完成资源池纳管（演示注册信息，不发起真实外网调用）</div></div><span class="tag orange">演示数据 · 2026-12</span></div>
    <div class="grid g3 tight">
      <div class="feature-card"><span class="feature-icon">1</span><h4>模板化配置</h4><p>按开放接口协议 / 火山引擎协议 / 磐智平台预置模板，封装报文结构、字段映射与响应解析规则，仅需填写端点与凭据。</p></div>
      <div class="feature-card"><span class="feature-icon">2</span><h4>自动化验证</h4><p>自动发起连通性探测与标准请求试调用，验证端点可用性与响应合规性，实时显示各环节办理状态。</p></div>
      <div class="feature-card"><span class="feature-icon">3</span><h4>批量接入</h4><p>按批量模板一次提交多模型注册信息，逐项校验与验证并生成结果报告，单项失败不影响其他项上架。</p></div>
    </div>
  </div>
  <SupplierWizard canManageOverride={canManageSup} ondone={loadSuppliers} />
{/if}

<ModelDetailDrawer open={detailOpen} modelId={detailModel?.id || ''} model={detailModel} models={models} onclose={closeDetail} onchanged={onDetailChanged} />

<Modal open={registerOpen} title="注册模型" onclose={() => { if (!registerSaving) registerOpen = false; }} size="lg" testid="register-modal">
  <div class="alert">填写真实模型信息并提交；模型 ID 唯一，重复将返回冲突错误；注册后状态为待校验，需完成连通验证、四维评估与准入流程。</div>
  <div class="form-grid">
    <div class="field"><label>模型 ID<span class="req">*</span></label><input class="input" data-testid="model-id-input" aria-label="模型 ID" placeholder="如：moma-agri-72b" bind:value={regForm.id} disabled={registerSaving} /></div>
    <div class="field"><label>模型名称<span class="req">*</span></label><input class="input" data-testid="model-name-input" aria-label="模型名称" placeholder="如：农业大模型 72B" bind:value={regForm.name} disabled={registerSaving} /></div>
    <div class="field"><label>能力类型<span class="req">*</span></label><div class="select-wrap"><select class="select" data-testid="model-type-select" aria-label="能力类型" bind:value={regForm.capabilityType} disabled={registerSaving}>
      <option>语言模型</option><option>多模态理解</option><option>图片生成</option><option>视频生成</option><option>语音识别</option><option>语音生成</option><option>嵌入式表示</option><option>重排序</option>
    </select></div></div>
    <div class="field"><label>供应商<span class="req">*</span></label><div class="select-wrap"><select class="select" data-testid="model-supplier-select" aria-label="供应商" bind:value={regForm.supplierId} disabled={registerSaving}>
      {#each suppliers as s}<option value={s.id}>{s.name}</option>{/each}
      {#if !suppliers.length}<option value="cmcc-self">中国移动</option>{/if}
    </select></div></div>
    <div class="field"><label>输入模态</label><div class="select-wrap"><select class="select" aria-label="输入模态" bind:value={regForm.inputModality} disabled={registerSaving}><option>文本</option><option>图像</option><option>音频</option><option>视频</option><option>文+图</option><option>文/图生视频</option></select></div></div>
    <div class="field"><label>输出模态</label><div class="select-wrap"><select class="select" aria-label="输出模态" bind:value={regForm.outputModality} disabled={registerSaving}><option>文本</option><option>图像</option><option>音频</option><option>视频</option><option>向量</option></select></div></div>
    <div class="field"><label>上下文长度</label><input class="input" aria-label="上下文长度" placeholder="如：32K" bind:value={regForm.contextLen} disabled={registerSaving} /></div>
    <div class="field"><label>版本</label><input class="input" aria-label="版本" placeholder="如：v1.0" bind:value={regForm.version} disabled={registerSaving} /></div>
    <div class="field"><label>服务端点<span class="req">*</span></label><input class="input" data-testid="model-endpoint-input" aria-label="服务端点" placeholder="https://api.example.com/v1/chat/completions" bind:value={regForm.endpoint} disabled={registerSaving} /></div>
    <div class="field"><label>计费方式</label><div class="select-wrap"><select class="select" aria-label="计费方式" bind:value={regForm.billingMode} disabled={registerSaving}><option>按 Token</option><option>按次数</option><option>按张</option><option>按条</option><option>按秒</option></select></div></div>
    <div class="field"><label>标签（逗号分隔）</label><input class="input" aria-label="标签" placeholder="农业问答, 农技咨询" bind:value={regForm.tags} disabled={registerSaving} /></div>
    <div class="field"><label>能力说明</label><input class="input" aria-label="能力说明" placeholder="模型能力与适用场景" bind:value={regForm.description} disabled={registerSaving} /></div>
  </div>
  {#if registerError}<div class="alert err" data-testid="register-error">{registerError}</div>{/if}
  {#snippet footer()}
    <button class="btn" type="button" onclick={() => (registerOpen = false)} disabled={registerSaving}>取消</button>
    <button class="btn primary" type="button" data-testid="register-submit" onclick={submitRegister} disabled={registerSaving}>
      {#if registerSaving}<span class="spinner"></span>{/if}提交注册
    </button>
  {/snippet}
</Modal>

<Modal open={evalModal} title="发起四维能力复评" onclose={() => { if (!evalSaving) evalModal = false; }}>
  <div class="alert">评估对象：<b>{evalModel?.name}</b>（{evalModelId}）。复评原因必填；任一维度低于 60 分将触发下架评审。</div>
  <div class="form-grid">
    <div class="field"><label>技术性能（0–100）</label><InputNumber bind:value={evalForm.techScore} min={0} max={100} step={1} label="技术性能" /></div>
    <div class="field"><label>推理效果（0–100）</label><InputNumber bind:value={evalForm.effectScore} min={0} max={100} step={1} label="推理效果" /></div>
    <div class="field"><label>安全与合规（0–100）</label><InputNumber bind:value={evalForm.safetyScore} min={0} max={100} step={1} label="安全与合规" /></div>
    <div class="field"><label>服务稳定性（0–100）</label><InputNumber bind:value={evalForm.stabilityScore} min={0} max={100} step={1} label="服务稳定性" /></div>
    <div class="field"><label>触发类型</label><div class="select-wrap"><select class="select" aria-label="触发类型" bind:value={evalForm.triggerType}><option value="manual">人工</option><option value="regular">常规(月度)</option><option value="instant">即时(版本/故障)</option></select></div></div>
    <div class="field"><label>复评原因<span class="req">*</span></label><input class="input" aria-label="复评原因" placeholder="必填，将写入评估记录与审计" bind:value={evalForm.reason} /></div>
  </div>
  {#if evalErrorMsg}<div class="alert err">{evalErrorMsg}</div>{/if}
  {#snippet footer()}
    <button class="btn" type="button" onclick={() => (evalModal = false)} disabled={evalSaving}>取消</button>
    <button class="btn primary" type="button" onclick={submitEval} disabled={evalSaving}>{#if evalSaving}<span class="spinner"></span>{/if}提交复评</button>
  {/snippet}
</Modal>

<Modal open={supplierEditOpen} title="编辑供应商" onclose={() => { if (!supplierSaving) supplierEditOpen = false; }}>
  {#if supplierEdit}
    <div class="form-grid">
      <div class="field"><label>供应商名称</label><input class="input" aria-label="供应商名称" bind:value={supplierEdit.name} /></div>
      <div class="field"><label>联系方式</label><input class="input" aria-label="联系方式" bind:value={supplierEdit.contact} /></div>
      <div class="field"><label>接口协议模板</label><div class="select-wrap"><select class="select" aria-label="接口协议模板" bind:value={supplierEdit.protocolTemplate}><option>开放接口协议（OpenAI 兼容）</option><option>火山引擎接口协议（视频生成）</option><option>磐智平台适配</option></select></div></div>
      <div class="field"><label>数据政策</label><input class="input" aria-label="数据政策" bind:value={supplierEdit.policy} /></div>
      <div class="field"><label>零数据留存</label><div class="select-wrap"><select class="select" aria-label="ZDR" bind:value={supplierEdit.zdr}><option>支持</option><option>不支持</option></select></div></div>
      <div class="field"><label>状态</label><div class="select-wrap"><select class="select" aria-label="状态" bind:value={supplierEdit.status}><option>启用</option><option>停用</option></select></div></div>
      <div class="field"><label>服务端点</label><input class="input" aria-label="服务端点" bind:value={supplierEdit.endpoint} /></div>
    </div>
  {/if}
  {#if supplierError}<div class="alert err">{supplierError}</div>{/if}
  {#snippet footer()}
    <button class="btn" type="button" onclick={() => (supplierEditOpen = false)} disabled={supplierSaving}>取消</button>
    <button class="btn primary" type="button" onclick={saveSupplier} disabled={supplierSaving}>{#if supplierSaving}<span class="spinner"></span>{/if}保存</button>
  {/snippet}
</Modal>

<ConfirmDialog open={supplierConfirm.open} title={supplierConfirm.sup?.status === '启用' ? '停用供应商' : '启用供应商'}
  danger={supplierConfirm.sup?.status === '启用'} loading={supplierConfirm.loading}
  confirmText={supplierConfirm.sup?.status === '启用' ? '确认停用' : '确认启用'}
  message={supplierConfirm.sup?.status === '启用' ? `停用「${supplierConfirm.sup?.name || ''}」后该供应商不参与路由，历史数据保留，是否继续？` : `确认重新启用「${supplierConfirm.sup?.name || ''}」并恢复其路由参与？`}
  onconfirm={toggleSupplierStatus} oncancel={() => { if (!supplierConfirm.loading) supplierConfirm = { open: false, sup: null, loading: false, error: '' }; }}>
  {#if supplierConfirm.error}<div class="alert err" style="margin-top:8px">{supplierConfirm.error}</div>{/if}
</ConfirmDialog>

<Modal open={admitOpen} title="模型准入办理" onclose={() => { if (!admitSaving) admitOpen = false; }} size="sm">
  <div class="alert">模型：<b>{admitModel?.name}</b>（{admitModel?.id}） · 当前状态 <StatusTag status={admitModel?.status || '-'} /></div>
  <div class="field"><label>当前环节（1–6）</label><InputNumber bind:value={admitStep} min={1} max={6} step={1} unit="步" label="准入步骤" /></div>
  <div class="field"><label>办理结论</label><div class="select-wrap"><select class="select" aria-label="办理结论" bind:value={admitDecision}><option value="approve">通过并推进</option><option value="reject">驳回</option></select></div></div>
  <div class="field"><label>办理说明{#if admitDecision === 'reject'}<span class="req">*</span>{/if}</label><textarea class="textarea" rows="3" aria-label="办理说明" bind:value={admitComment}></textarea></div>
  {#if admitError}<div class="alert err">{admitError}</div>{/if}
  {#snippet footer()}
    <button class="btn" type="button" onclick={() => (admitOpen = false)} disabled={admitSaving}>取消</button>
    <button class="btn primary" type="button" onclick={submitAdmit} disabled={admitSaving}>{#if admitSaving}<span class="spinner"></span>{/if}提交办理</button>
  {/snippet}
</Modal>

<Modal open={approvalAction.open} title={approvalAction.decision === 'approve' ? '通过权限申请' : '驳回权限申请'} onclose={() => { if (!approvalAction.loading) approvalAction = { ...approvalAction, open: false }; }} size="sm">
  {#if approvalAction.row}
    <div class="kv" style="margin-bottom:10px"><span class="k">申请用户</span><span class="v">{approvalAction.row.applicant}</span><span class="k">申请内容</span><span class="v">{approvalAction.row.scope}</span><span class="k">申请原因</span><span class="v">{approvalAction.row.reason}</span></div>
  {/if}
  <div class="field"><label>审批意见{#if approvalAction.decision === 'reject'}<span class="req">*</span>{/if}</label><textarea class="textarea" rows="3" aria-label="审批意见" bind:value={approvalAction.comment} placeholder={approvalAction.decision === 'reject' ? '驳回必须填写原因' : '可选填写审批说明'}></textarea></div>
  {#if approvalAction.error}<div class="alert err">{approvalAction.error}</div>{/if}
  {#snippet footer()}
    <button class="btn" type="button" onclick={() => (approvalAction = { ...approvalAction, open: false })} disabled={approvalAction.loading}>取消</button>
    <button class="btn {approvalAction.decision === 'reject' ? 'danger' : 'primary'}" type="button" onclick={submitApproval} disabled={approvalAction.loading}>{#if approvalAction.loading}<span class="spinner"></span>{/if}{approvalAction.decision === 'approve' ? '确认通过' : '确认驳回'}</button>
  {/snippet}
</Modal>
