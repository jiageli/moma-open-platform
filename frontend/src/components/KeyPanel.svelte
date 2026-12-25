<script lang="ts">
  import { apiJson, listOf } from '../lib/api';
  import { canManageKeys } from '../lib/permissions';
  import { role, toast, setSessionKey } from '../lib/stores';
  import { errText, fmtDate, fmtNum } from '../lib/format';
  import Modal from './Modal.svelte';
  import ConfirmDialog from './ConfirmDialog.svelte';
  import StatusTag from './StatusTag.svelte';
  import EmptyState from './EmptyState.svelte';
  import ErrorState from './ErrorState.svelte';
  import LoadingState from './LoadingState.svelte';
  import InputNumber from './InputNumber.svelte';

  let { showCreateSignal = 0, onloaded = undefined }: { showCreateSignal?: number; onloaded?: (keys: any[]) => void } = $props();

  let keys = $state<any[]>([]);
  let loading = $state(true);
  let error = $state('');
  let errorRequestId = $state('');
  let createOpen = $state(false);
  let creating = $state(false);
  let createError = $state('');
  let form = $state<any>({ name: '', appName: '', scopeModels: '全部公开模型', scopeSuppliers: '全部可信供应商', limitType: 'token', limitValue: 100000, period: 'day', expiresAt: '' });
  let secret = $state<any>(null);
  let confirm = $state<{ open: boolean; key: any; loading: boolean; error: string }>({ open: false, key: null, loading: false, error: '' });
  let rotatingId = $state('');
  let canManage = $derived(canManageKeys($role));
  function canOperateKey(k: any) { return canManage && ($role !== 'developer' || k.owner === '应用开发者'); }

  async function load(showLoading = true) {
    if (showLoading) loading = true;
    error = ''; errorRequestId = '';
    try {
      const res = await apiJson<any>('/api-keys?pageSize=100');
      keys = listOf(res.data);
      onloaded?.(keys);
    } catch (e: any) { error = e?.message || '密钥列表加载失败'; errorRequestId = e?.requestId || ''; }
    finally { loading = false; }
  }
  $effect(() => { load(); });
  $effect(() => { if (showCreateSignal > 0) openCreate(); });

  function openCreate() {
    if (!canManage) { toast('当前角色无创建调用密钥权限', 'warning'); return; }
    form = { name: '', appName: '', scopeModels: '全部公开模型', scopeSuppliers: '全部可信供应商', limitType: 'token', limitValue: 100000, period: 'day', expiresAt: '' };
    createError = '';
    createOpen = true;
  }

  function splitScope(v: string): string[] {
    return String(v || '').split(/[,，]/).map((s) => s.trim()).filter(Boolean);
  }

  async function submitCreate() {
    if (!form.name.trim()) { createError = '请填写密钥名称'; return; }
    if (!form.appName.trim()) { createError = '请填写绑定应用名称'; return; }
    if (!(Number(form.limitValue) > 0)) { createError = '用量限制必须大于 0'; return; }
    creating = true; createError = '';
    try {
      const body: any = {
        name: form.name.trim(), appName: form.appName.trim(),
        scopeModels: splitScope(form.scopeModels).length ? splitScope(form.scopeModels) : ['全部公开模型'],
        scopeSuppliers: splitScope(form.scopeSuppliers).length ? splitScope(form.scopeSuppliers) : ['全部可信供应商'],
        limitType: form.limitType, limitValue: Number(form.limitValue), period: form.period,
      };
      if (form.expiresAt) body.expiresAt = form.expiresAt;
      const res = await apiJson<any>('/api-keys', 'POST', body);
      secret = res.data;
      if (secret?.id && secret?.apiKey && secret?.signingSecret) {
        setSessionKey({ id: secret.id, apiKey: secret.apiKey, signingSecret: secret.signingSecret, name: secret.name });
      }
      createOpen = false;
      toast('调用密钥已创建，请立即保存完整密钥（仅展示一次）');
      await load(false);
    } catch (e: any) { createError = errText(e); }
    finally { creating = false; }
  }

  function askDisable(k: any) {
    if (!canOperateKey(k)) return;
    confirm = { open: true, key: k, loading: false, error: '' };
  }
  async function doDisable() {
    if (!confirm.key) return;
    confirm = { ...confirm, loading: true, error: '' };
    try {
      const res = await apiJson<any>(`/api-keys/${encodeURIComponent(confirm.key.id)}/disable`, 'POST', {});
      const status = res.data?.status || '停用';
      keys = keys.map((k) => (k.id === confirm.key.id ? { ...k, ...(res.data || {}), status } : k));
      toast('密钥已停用，即时生效且不可逆');
      confirm = { open: false, key: null, loading: false, error: '' };
    } catch (e: any) {
      confirm = { ...confirm, loading: false, error: errText(e) };
    }
  }

  async function rotate(k: any) {
    if (!canOperateKey(k)) return;
    rotatingId = k.id;
    try {
      const res = await apiJson<any>(`/api-keys/${encodeURIComponent(k.id)}/rotate`, 'POST', {});
      secret = res.data;
      if (secret?.apiKey && secret?.signingSecret) {
        setSessionKey({ id: k.id, apiKey: secret.apiKey, signingSecret: secret.signingSecret, name: k.name });
      }
      toast('密钥已轮换，请保存新密钥（仅展示一次）');
      await load(false);
    } catch (e: any) { toast(errText(e), 'error'); }
    finally { rotatingId = ''; }
  }

  function closeSecret() {
    secret = null;
  }
</script>

<div class="card" data-testid="key-list">
  <div class="card-head">
    <div>
      <div class="card-title">调用密钥列表</div>
      <div class="card-sub">创建后仅完整展示一次，此后脱敏呈现；停用即时生效且不可逆；密钥列表不返回签名密钥明文。</div>
    </div>
    {#if canManage}
      <button class="btn primary" type="button" data-testid="key-create" onclick={openCreate}>+ 新建调用密钥</button>
    {:else}
      <span class="tag">只读</span>
    {/if}
  </div>
  {#if loading}
    <LoadingState text="正在加载调用密钥…" />
  {:else if error}
    <ErrorState message={error} requestId={errorRequestId} onretry={load} />
  {:else if !keys.length}
    <EmptyState title="暂无调用密钥" desc="创建调用密钥后，可在 API 鉴权与调用中生成动态令牌。" actionLabel={canManage ? '新建调用密钥' : ''} onaction={canManage ? openCreate : undefined} />
  {:else}
    <div class="table-wrap">
      <table class="data-table" style="min-width:980px">
        <thead><tr><th>密钥 ID</th><th>名称</th><th>绑定应用</th><th>范围（模型 / 供应商）</th><th>用量限制</th><th>状态</th><th>最近调用</th><th>操作</th></tr></thead>
        <tbody>
          {#each keys as k}
            <tr>
              <td class="mono">{k.keyPrefix || k.id}</td>
              <td class="bold">{k.name}</td>
              <td>{k.appName || k.owner || '-'}</td>
              <td class="small">{(k.scopeModels || []).join('、') || '-'}<br /><span class="muted">{(k.scopeSuppliers || []).join('、') || '-'}</span></td>
              <td class="cell-num" style="text-align:left">{fmtNum(k.limitValue)} {k.limitType === 'token' ? 'Token' : k.limitType === 'calls' ? '次' : '积分'} / {k.period === 'day' ? '日' : k.period === 'month' ? '月' : '总计'}</td>
              <td><StatusTag status={k.status} /></td>
              <td class="small">{k.lastCalledAt ? fmtDate(k.lastCalledAt) : '尚未调用'}</td>
              <td class="actions">
                {#if canOperateKey(k) && k.status === '启用'}
                  <button class="link-btn" type="button" data-testid="key-disable" onclick={() => askDisable(k)}>停用</button>
                  <button class="link-btn" type="button" onclick={() => rotate(k)} disabled={rotatingId === k.id}>{rotatingId === k.id ? '轮换中…' : '轮换'}</button>
                {:else}
                  <span class="small muted">{k.status === '停用' ? '已停用不可逆' : '只读'}</span>
                {/if}
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
    <div class="hint">演示数据 · 2026-12 种子密钥已脱敏；密钥明文仅在创建/轮换响应中出现一次，不写入列表、日志或导出。</div>
  {/if}
</div>

<Modal open={createOpen} title="新建调用密钥" onclose={() => { if (!creating) createOpen = false; }} testid="key-create-modal">
  <div class="alert">密钥仅完整展示一次，请妥善保存并配置到环境变量，避免写入代码或日志。创建后列表只展示掩码。</div>
  <div class="form-grid">
    <div class="field"><label>密钥名称<span class="req">*</span></label><input class="input" data-testid="key-name-input" aria-label="密钥名称" placeholder="如：农田监测生产密钥" bind:value={form.name} /></div>
    <div class="field"><label>绑定应用<span class="req">*</span></label><input class="input" data-testid="key-app-input" aria-label="绑定应用" placeholder="如：种植监测应用" bind:value={form.appName} /></div>
    <div class="field"><label>可调用模型范围</label><input class="input" aria-label="可调用模型范围" placeholder="多个用逗号分隔，默认全部公开模型" bind:value={form.scopeModels} /></div>
    <div class="field"><label>供应商范围</label><input class="input" aria-label="供应商范围" placeholder="多个用逗号分隔，默认全部可信供应商" bind:value={form.scopeSuppliers} /></div>
    <div class="field">
      <label>限额类型</label>
      <div class="select-wrap"><select class="select" aria-label="限额类型" bind:value={form.limitType}>
        <option value="token">Token</option><option value="calls">调用次数</option><option value="credits">积分</option>
      </select></div>
    </div>
    <div class="field">
      <label>额度限制<span class="req">*</span></label>
      <InputNumber bind:value={form.limitValue} min={1} max={1000000000} step={10000} unit={form.limitType === 'token' ? 'Token' : form.limitType === 'calls' ? '次' : '积分'} label="额度限制" testid="key-limit-input" />
    </div>
    <div class="field">
      <label>统计周期</label>
      <div class="select-wrap"><select class="select" aria-label="统计周期" bind:value={form.period}>
        <option value="day">每日</option><option value="month">每月</option><option value="total">总计</option>
      </select></div>
    </div>
    <div class="field"><label>有效期（可选）</label><input class="input" type="date" aria-label="有效期" bind:value={form.expiresAt} /></div>
  </div>
  {#if createError}<div class="alert err">{createError}</div>{/if}
  {#snippet footer()}
    <button class="btn" type="button" onclick={() => (createOpen = false)} disabled={creating}>取消</button>
    <button class="btn primary" type="button" data-testid="key-submit" onclick={submitCreate} disabled={creating}>
      {#if creating}<span class="spinner"></span>{/if}创建密钥
    </button>
  {/snippet}
</Modal>

<Modal open={!!secret} title="密钥创建成功 · 请立即保存（仅展示一次）" onclose={closeSecret} testid="key-once-modal">
  {#if secret}
    <div class="alert warn">该密钥与签名密钥仅本次完整展示，关闭后无法再次查看完整内容。请勿写入前端代码、日志或明文存储。</div>
    <div class="field">
      <label>密钥 ID</label>
      <div class="code-block" data-testid="key-once-id">{secret.id}</div>
    </div>
    <div class="field">
      <label>完整调用密钥（API Key）</label>
      <div class="code-block" data-testid="key-once-secret" style="word-break:break-all;white-space:pre-wrap">{secret.apiKey}</div>
    </div>
    <div class="field">
      <label>签名密钥（Signing Secret）</label>
      <div class="code-block" style="word-break:break-all;white-space:pre-wrap">{secret.signingSecret}</div>
    </div>
    {#if secret.warning}<div class="alert warn">{secret.warning}</div>{/if}
    <div class="hint">动态令牌生成需同时使用密钥 ID 与签名密钥；本页面仅在当前会话内存中保留最近创建的密钥供令牌面板填入，不写入浏览器存储。</div>
  {/if}
  {#snippet footer()}
    <button class="btn primary" type="button" onclick={closeSecret}>我已保存，关闭</button>
  {/snippet}
</Modal>

<ConfirmDialog open={confirm.open} title="停用调用密钥" danger confirmText={confirm.loading ? '停用中…' : '确认停用'}
  loading={confirm.loading}
  message={`确认停用密钥「${confirm.key?.name || ''}」？停用即时生效且不可逆，该密钥后续调用与动态令牌生成将被拒绝。`}
  onconfirm={doDisable} oncancel={() => { if (!confirm.loading) confirm = { open: false, key: null, loading: false, error: '' }; }}>
  {#if confirm.error}<div class="alert err" style="margin-top:8px">{confirm.error}</div>{/if}
</ConfirmDialog>
