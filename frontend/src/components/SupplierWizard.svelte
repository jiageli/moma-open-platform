<script lang="ts">
  import { apiJson } from '../lib/api';
  import { toast, role } from '../lib/stores';
  import { canManageSuppliers } from '../lib/permissions';
  import { errText } from '../lib/format';
  import StatusTag from './StatusTag.svelte';

  let { canManageOverride = null, ondone = () => {} }: { canManageOverride?: boolean | null; ondone?: () => void } = $props();
  let step = $state(1);
  let saving = $state(false);
  let error = $state('');
  let supplier = $state<any>(null);
  let probeResult = $state<any>(null);
  let batchResults = $state<any[]>([]);

  let form = $state({
    id: '', name: '', contact: '', protocolTemplate: '开放接口协议（OpenAI 兼容）',
    policy: '零数据留存', zdr: '支持', endpoint: '', auth: 'Bearer ****',
  });
  let modelRows = $state<any[]>([
    { id: '', name: '', capabilityType: '语言模型', endpoint: '', version: 'v1.0', billingMode: '按 Token' },
  ]);
  let canManage = $derived(canManageOverride === null ? canManageSuppliers($role) : canManageOverride);

  function addRow() {
    modelRows = [...modelRows, { id: '', name: '', capabilityType: '语言模型', endpoint: '', version: 'v1.0', billingMode: '按 Token' }];
  }
  function removeRow(i: number) {
    if (modelRows.length <= 1) return;
    modelRows = modelRows.filter((_, idx) => idx !== i);
  }

  function validateSupplier(): string {
    if (!form.name.trim()) return '请填写供应商名称';
    if (!form.id.trim()) return '请填写供应商 ID';
    if (!/^[A-Za-z0-9._-]{2,40}$/.test(form.id.trim())) return '供应商 ID 仅支持字母、数字、点、连字符，2–40 字符';
    if (!form.endpoint.trim()) return '请填写服务端点';
    return '';
  }

  async function createSupplier() {
    const v = validateSupplier();
    if (v) { error = v; return; }
    saving = true; error = '';
    try {
      const res = await apiJson<any>('/suppliers', 'POST', {
        id: form.id.trim(), name: form.name.trim(), contact: form.contact.trim() || '未填写',
        protocolTemplate: form.protocolTemplate, policy: form.policy, zdr: form.zdr,
        endpoint: form.endpoint.trim(), auth: form.auth || 'Bearer ****',
      });
      supplier = res.data;
      if (!modelRows[0].endpoint) modelRows[0].endpoint = form.endpoint.trim().replace(/\/$/, '') + '/chat/completions';
      step = 2;
      toast('供应商已注册，请配置模型');
      ondone();
    } catch (e: any) { error = errText(e); }
    finally { saving = false; }
  }

  async function probeSupplier() {
    if (!supplier?.id) return;
    saving = true; error = ''; probeResult = null;
    try {
      const res = await apiJson<any>(`/suppliers/${encodeURIComponent(supplier.id)}/probe`, 'POST', {});
      probeResult = res.data;
      toast(probeResult?.status === '通过' || probeResult?.statusCode === 200 || probeResult?.status === '可用' ? '连通探测完成' : '连通探测已返回结果，请查看详情', probeResult?.status === '失败' ? 'warning' : 'success');
    } catch (e: any) { error = errText(e); }
    finally { saving = false; }
  }

  function validateModels(): string {
    if (!modelRows.length) return '至少配置一个模型';
    for (let i = 0; i < modelRows.length; i += 1) {
      const r = modelRows[i];
      if (!r.id.trim() || !r.name.trim() || !r.endpoint.trim()) return `第 ${i + 1} 个模型需填写模型 ID、名称与端点`;
    }
    return '';
  }

  function nextStep() {
    const v = validateModels();
    if (v) { error = v; return; }
    error = ''; step = 3;
  }

  async function submitBatch() {
    const v = validateModels();
    if (v) { error = v; return; }
    saving = true; error = ''; batchResults = [];
    try {
      const res = await apiJson<any>('/suppliers/batch', 'POST', {
        supplierId: supplier.id, protocolTemplate: form.protocolTemplate,
        models: modelRows.map((r) => ({
          id: r.id.trim(), name: r.name.trim(), capabilityType: r.capabilityType || '语言模型',
          endpoint: r.endpoint.trim(), version: r.version || 'v1.0', billingMode: r.billingMode || '按 Token',
        })),
      });
      batchResults = Array.isArray(res.data) ? res.data : (res.data?.results || res.data?.items || []);
      toast('批量接入提交完成，已生成逐项结果');
      ondone();
    } catch (e: any) { error = errText(e); }
    finally { saving = false; }
  }

  function reset() {
    step = 1; supplier = null; probeResult = null; batchResults = []; error = '';
    form = { id: '', name: '', contact: '', protocolTemplate: '开放接口协议（OpenAI 兼容）', policy: '零数据留存', zdr: '支持', endpoint: '', auth: 'Bearer ****' };
    modelRows = [{ id: '', name: '', capabilityType: '语言模型', endpoint: '', version: 'v1.0', billingMode: '按 Token' }];
  }
</script>

<div class="card" data-testid="supplier-wizard">
  <div class="card-head">
    <div>
      <div class="card-title">供应商快速接入 · 三步完成资源池纳管</div>
      <div class="card-sub">开放接口协议兼容；模板化配置、自动化连通验证、批量接入逐项结果，单项失败不影响其他项。</div>
    </div>
    <span class="tag blue">三步接入</span>
  </div>
  <div class="steps">
    {#each ['注册供应商', '管理模型', '注册与绑定模型'] as label, i}
      <div class="step-item {step > i + 1 ? 'done' : ''}">
        <div class="s-num">{i + 1}</div>
        <div class="s-t">{label}</div>
        <div class="s-d">{i === 0 ? '基本信息 / 隐私政策 / 协议模板' : i === 1 ? '模型端点 / 版本 / 计费' : '批量提交 / 逐项结果'}</div>
      </div>
    {/each}
  </div>
  {#if !canManage}
    <div class="alert warn">当前角色无供应商接入权限，以下步骤仅作能力说明以只读方式展示；如需接入请联系平台管理员或运营人员。</div>
  {:else if step === 1}
    <div class="form-grid">
      <div class="field"><label>供应商名称<span class="req">*</span></label><input class="input" aria-label="供应商名称" placeholder="如：某农业智算服务商" bind:value={form.name} /></div>
      <div class="field"><label>供应商 ID（唯一标识）<span class="req">*</span></label><input class="input" aria-label="供应商 ID" placeholder="字母、数字、点、连字符，40 字符以内" bind:value={form.id} /></div>
      <div class="field"><label>接口协议模板</label><div class="select-wrap"><select class="select" aria-label="接口协议模板" bind:value={form.protocolTemplate}>
        <option>开放接口协议（OpenAI 兼容）</option><option>火山引擎接口协议（视频生成）</option><option>磐智平台适配</option>
      </select></div></div>
      <div class="field"><label>隐私政策 / 数据留存</label><div class="select-wrap"><select class="select" aria-label="隐私政策" bind:value={form.policy}>
        <option>零数据留存</option><option>保留 7 天</option><option>保留 30 天</option>
      </select></div></div>
      <div class="field"><label>零数据留存（ZDR）</label><div class="select-wrap"><select class="select" aria-label="ZDR" bind:value={form.zdr}>
        <option>支持</option><option>不支持</option>
      </select></div></div>
      <div class="field"><label>服务端点<span class="req">*</span></label><input class="input" aria-label="服务端点" placeholder="https://api.example.com/v1" bind:value={form.endpoint} /></div>
      <div class="field"><label>联系方式</label><input class="input" aria-label="联系方式" placeholder="联系人 / 电话 / 邮箱" bind:value={form.contact} /></div>
      <div class="field"><label>认证配置（仅显示掩码）</label><input class="input" aria-label="认证配置" placeholder="Bearer ****" bind:value={form.auth} /></div>
    </div>
  {:else if step === 2}
    <div class="alert">已注册供应商：<b>{supplier?.name || form.name}</b>（{supplier?.id || form.id}）。请配置待接入模型，随后进行连通探测与批量提交。</div>
    <div class="row" style="margin-bottom:8px">
      <button class="btn sm" type="button" onclick={probeSupplier} disabled={saving}>{saving ? '探测中…' : '连通探测 / 试调用'}</button>
      <button class="btn sm" type="button" onclick={addRow}>+ 添加模型配置</button>
    </div>
    {#if probeResult}
      <div class="alert ok" style="margin-bottom:10px">
        连通探测：<StatusTag status={probeResult.status || (probeResult.statusCode === 200 ? '通过' : '失败')} /> · 延迟 {probeResult.latencyMs ?? '-'} ms {#if probeResult.reason}· 原因：{probeResult.reason}{/if}
        {#if probeResult.demoData}<span class="tag orange" style="margin-left:6px">演示注册信息</span>{/if}
      </div>
    {/if}
    {#each modelRows as row, i}
      <div class="card" style="padding:12px;margin-bottom:10px;background:var(--color-bg-surface)">
        <div class="row between" style="margin-bottom:8px"><span class="small bold">模型 {i + 1}</span><button class="link-btn danger" type="button" disabled={modelRows.length <= 1} onclick={() => removeRow(i)}>移除</button></div>
        <div class="form-grid three">
          <div class="field"><label>模型 ID<span class="req">*</span></label><input class="input" aria-label="模型 ID {i + 1}" bind:value={row.id} /></div>
          <div class="field"><label>模型名称<span class="req">*</span></label><input class="input" aria-label="模型名称 {i + 1}" bind:value={row.name} /></div>
          <div class="field"><label>服务端点<span class="req">*</span></label><input class="input" aria-label="模型端点 {i + 1}" bind:value={row.endpoint} /></div>
          <div class="field"><label>能力类型</label><div class="select-wrap"><select class="select" aria-label="能力类型 {i + 1}" bind:value={row.capabilityType}><option>语言模型</option><option>多模态理解</option><option>图片生成</option><option>视频生成</option><option>语音识别</option><option>语音生成</option><option>嵌入式表示</option><option>重排序</option></select></div></div>
          <div class="field"><label>版本</label><input class="input" aria-label="版本 {i + 1}" bind:value={row.version} /></div>
          <div class="field"><label>计费方式</label><div class="select-wrap"><select class="select" aria-label="计费方式 {i + 1}" bind:value={row.billingMode}><option>按 Token</option><option>按次数</option><option>按张</option><option>按条</option><option>按秒</option></select></div></div>
        </div>
      </div>
    {/each}
  {:else}
    <div class="alert">第 3 / 3 步：将向供应商 <b>{supplier?.name || form.name}</b> 批量注册 {modelRows.length} 个模型并绑定到模型资源池；将逐项返回连通验证与上架结论。</div>
    <div class="table-wrap" style="margin-bottom:12px">
      <table class="data-table compact" style="min-width:560px">
        <thead><tr><th>模型 ID</th><th>模型名称</th><th>端点</th><th>版本</th></tr></thead>
        <tbody>{#each modelRows as r}<tr><td class="mono">{r.id}</td><td>{r.name}</td><td class="mono" style="word-break:break-all">{r.endpoint}</td><td>{r.version}</td></tr>{/each}</tbody>
      </table>
    </div>
  {/if}
  {#if error}<div class="alert err">{error}</div>{/if}
  {#if batchResults.length}
    <div class="card-head" style="margin-top:10px"><div class="card-title" style="font-size:14px">批量接入结果报告</div><span class="tag">逐项结果</span></div>
    <div class="table-wrap">
      <table class="data-table compact" style="min-width:620px">
        <thead><tr><th>模型 ID</th><th>协议类型</th><th>连通验证</th><th>上架结论</th><th>失败原因</th></tr></thead>
        <tbody>
          {#each batchResults as r}
            <tr>
              <td class="mono">{r.modelId}</td>
              <td>{r.protocol || form.protocolTemplate}</td>
              <td><StatusTag status={r.connectivity || '-'} /></td>
              <td><StatusTag status={r.result || '-'} /></td>
              <td>{r.error || '-'}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  {/if}
  {#if canManage}
    <div class="btn-row" style="margin-top:12px">
      {#if step === 1}
        <button class="btn primary" type="button" onclick={createSupplier} disabled={saving}>{#if saving}<span class="spinner"></span>{/if}注册并进入下一步</button>
      {:else if step === 2}
        <button class="btn primary" type="button" onclick={nextStep} disabled={saving}>下一步：确认并批量提交</button>
        <button class="btn" type="button" onclick={() => (step = 1)} disabled={saving}>返回上一步</button>
      {:else}
        <button class="btn primary" type="button" onclick={submitBatch} disabled={saving}>{#if saving}<span class="spinner"></span>{/if}提交批量接入</button>
        <button class="btn" type="button" onclick={() => (step = 2)} disabled={saving}>返回修改</button>
        <button class="btn" type="button" onclick={reset} disabled={saving}>重新开始</button>
      {/if}
    </div>
  {/if}
</div>
