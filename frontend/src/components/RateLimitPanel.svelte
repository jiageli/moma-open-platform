<script lang="ts">
  import { apiJson, listOf } from '../lib/api';
  import { role, toast } from '../lib/stores';
  import { canOperateMcp, isOps } from '../lib/permissions';
  import { errText, fmtDate, fmtNum } from '../lib/format';
  import Modal from './Modal.svelte';
  import StatusTag from './StatusTag.svelte';
  import EmptyState from './EmptyState.svelte';
  import ErrorState from './ErrorState.svelte';
  import LoadingState from './LoadingState.svelte';
  import InputNumber from './InputNumber.svelte';

  let { canEditOverride = null }: { canEditOverride?: boolean | null } = $props();
  let canEdit = $derived(canEditOverride === null ? isOps($role) : canEditOverride);

  let policies = $state<any[]>([]);
  let hits = $state<any[]>([]);
  let loading = $state(true);
  let error = $state('');
  let errorRequestId = $state('');
  let hitsLoading = $state(false);
  let hitsError = $state('');
  let editOpen = $state(false);
  let editRow = $state<any>(null);
  let editForm = $state<any>({ rpm: 0, tpm: 0, enabled: true, reason: '', notifyOnDecrease: false });
  let saving = $state(false);
  let editError = $state('');

  async function load() {
    loading = true; error = ''; errorRequestId = '';
    try {
      const [pRes, hRes] = await Promise.all([apiJson<any>('/rate-limit-policies'), apiJson<any>('/rate-limit-hits?pageSize=100')]);
      policies = listOf<any>(pRes.data); hits = listOf<any>(hRes.data);
    } catch (e: any) { error = e?.message || '限流策略加载失败'; errorRequestId = e?.requestId || ''; }
    finally { loading = false; }
  }
  $effect(() => { $role; load(); });

  function openEdit(p: any) {
    if (!canEdit) { toast('当前角色仅可查看限流策略', 'warning'); return; }
    if (p.rpm === null || p.rpm === undefined) { toast('该档位为协议定制策略，不支持在页面直接编辑额度', 'warning'); return; }
    editRow = p;
    editForm = { rpm: Number(p.rpm), tpm: Number(p.tpm), enabled: p.enabled !== false, reason: '', notifyOnDecrease: false };
    editError = ''; editOpen = true;
  }
  async function savePolicy() {
    if (!editRow) return;
    if (!editForm.reason.trim()) { editError = '请填写调整原因（将写入审计）'; return; }
    if (!(Number(editForm.rpm) > 0) || !(Number(editForm.tpm) > 0)) { editError = 'RPM 与 TPM 必须大于 0'; return; }
    saving = true; editError = '';
    try {
      const lower = Number(editForm.rpm) < Number(editRow.rpm) || Number(editForm.tpm) < Number(editRow.tpm);
      const body = {
        rpm: Number(editForm.rpm), tpm: Number(editForm.tpm), enabled: Boolean(editForm.enabled),
        reason: editForm.reason.trim(), notifyOnDecrease: lower ? true : Boolean(editForm.notifyOnDecrease),
      };
      const res = await apiJson<any>(`/rate-limit-policies/${encodeURIComponent(editRow.id)}`, 'PUT', body);
      toast(lower ? '限流策略已保存并即时生效，调低额度将提前通知相关用户' : '限流策略已保存并即时生效');
      editOpen = false;
      await load();
    } catch (e: any) { editError = errText(e); }
    finally { saving = false; }
  }
  let totalHits = $derived(hits.length);
  let latestHit = $derived(hits[0] || null);
</script>

<div class="card">
  <div class="card-head">
    <div><div class="card-title">默认 / 特殊限流策略配置（六档）</div><div class="card-sub">双维度独立判定：RPM 请求数 + TPM Token 消耗；特殊策略优先于默认策略；额度调低提前通知；批量推理不受实时限流约束</div></div>
    <button class="btn sm" type="button" onclick={load} disabled={loading}>{loading ? '刷新中…' : '刷新'}</button>
  </div>
  {#if loading}
    <LoadingState text="正在加载限流策略…" />
  {:else if error}
    <ErrorState message={error} requestId={errorRequestId} onretry={load} />
  {:else if !policies.length}
    <EmptyState title="暂无限流策略" desc="初始化平台限流策略后配置六档默认策略与特殊策略。" actionLabel="刷新" onaction={load} />
  {:else}
    <div class="table-wrap">
      <table class="data-table" data-testid="rate-limit-table" style="min-width:840px">
        <thead><tr><th>用量等级</th><th>每分钟请求数 RPM</th><th>每分钟 Token 消耗 TPM</th><th>适用对象</th><th>状态</th><th>操作</th></tr></thead>
        <tbody>
          {#each policies as p}
            <tr>
              <td class="bold">{p.level} · {p.name}</td>
              <td class="cell-num" style="text-align:left">{p.rpm === null || p.rpm === undefined ? '按协议' : fmtNum(p.rpm)}</td>
              <td class="cell-num" style="text-align:left">{p.tpm === null || p.tpm === undefined ? '按协议' : fmtNum(p.tpm)}</td>
              <td>{p.appliesTo || p.target || '-'} {#if p.isSpecial}<span class="tag purple">特殊策略</span>{/if}</td>
              <td><StatusTag status={p.enabled ? '启用' : '停用'} /></td>
              <td class="actions">
                {#if canEdit && p.rpm !== null && p.rpm !== undefined}
                  <button class="link-btn" type="button" onclick={() => openEdit(p)}>编辑</button>
                {:else}
                  <span class="small muted">{canEdit ? '按协议' : '只读'}</span>
                {/if}
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  {/if}
  <div class="alert warn" style="margin-top:12px">特殊策略优先于默认策略；额度调低提前通知；批量推理不受实时限流约束，按排队机制处理；限流计数按分钟滚动重置，网关侧实时执行。超限返回 429 与 Retry-After 重试建议。</div>
</div>

<div class="card">
  <div class="card-head">
    <div><div class="card-title">限流命中记录与预警</div><div class="card-sub">共 {totalHits} 条命中记录{#if latestHit} · 最近命中 {fmtDate(latestHit.occurredAt)}{/if}</div></div>
  </div>
  {#if hitsError}
    <ErrorState message={hitsError} onretry={load} />
  {:else if !hits.length}
    <EmptyState title="暂无 429 限流命中记录" desc="当用户请求超过 RPM/TPM 阈值时，将在此展示命中维度、当前值与重试建议。" />
  {:else}
    <div class="table-wrap">
      <table class="data-table" style="min-width:760px">
        <thead><tr><th>命中时间</th><th>限流对象</th><th>维度</th><th>当前值</th><th>阈值</th><th>建议重试（秒）</th></tr></thead>
        <tbody>
          {#each hits as h}
            <tr>
              <td class="small">{fmtDate(h.occurredAt)}</td>
              <td>{h.target || '-'}</td>
              <td><span class="tag red">{h.dimension}</span></td>
              <td class="cell-num">{fmtNum(h.current)}</td>
              <td class="cell-num">{fmtNum(h.limit)}</td>
              <td class="cell-num">{h.retryAfterSec ?? '-'} s</td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
    <div class="hint">收到 429 后请按 Retry-After 建议等待后重试；批量任务按排队机制执行，不受实时限流影响。</div>
  {/if}
</div>

<Modal open={editOpen} title="编辑限流策略" onclose={() => { if (!saving) editOpen = false; }} size="sm">
  {#if editRow}
    <div class="alert">限流档位：<b>{editRow.level} · {editRow.name}</b>（{editRow.appliesTo || editRow.target || '-'}）。调整后即时生效并留痕。</div>
    <div class="field"><label>RPM 每分钟请求数</label><InputNumber bind:value={editForm.rpm} min={1} max={1000000} step={10} unit="RPM" label="RPM" disabled={saving} /></div>
    <div class="field"><label>TPM 每分钟 Token 消耗</label><InputNumber bind:value={editForm.tpm} min={1} max={100000000} step={1000} unit="TPM" label="TPM" disabled={saving} /></div>
    <div class="switch-row"><div><div class="st">启用该策略</div><div class="sd">停用后该档位不参与限流判定</div></div><button class="switch {editForm.enabled ? 'on' : ''}" type="button" role="switch" aria-checked={editForm.enabled} aria-label="启用策略" disabled={saving} onclick={() => (editForm.enabled = !editForm.enabled)}></button></div>
    <div class="switch-row"><div><div class="st">额度调低提前通知</div><div class="sd">调低 RPM/TPM 时自动通知相关用户</div></div><button class="switch {editForm.notifyOnDecrease ? 'on' : ''}" type="button" role="switch" aria-checked={editForm.notifyOnDecrease} aria-label="调低提前通知" disabled={saving} onclick={() => (editForm.notifyOnDecrease = !editForm.notifyOnDecrease)}></button></div>
    <div class="field"><label>调整原因<span class="req">*</span></label><textarea class="textarea" rows="2" aria-label="调整原因" placeholder="如：业务核对 / 容量调整" bind:value={editForm.reason}></textarea></div>
  {/if}
  {#if editError}<div class="alert err">{editError}</div>{/if}
  {#snippet footer()}
    <button class="btn" type="button" onclick={() => (editOpen = false)} disabled={saving}>取消</button>
    <button class="btn primary" type="button" onclick={savePolicy} disabled={saving}>{#if saving}<span class="spinner"></span>{/if}保存策略</button>
  {/snippet}
</Modal>
