<script lang="ts">
  import { apiJson, listOf } from '../lib/api';
  import { errText } from '../lib/format';
  import { toast } from '../lib/stores';
  import ErrorState from './ErrorState.svelte';
  import LoadingState from './LoadingState.svelte';

  let { canEdit = true, mode = 'full', onloaded = undefined, onmode = undefined }: {
    canEdit?: boolean; mode?: string; onloaded?: (p: any) => void; onmode?: (p: any) => void;
  } = $props();

  let pref = $state<any>({
    name: '默认均衡路由', isDefault: true, defaultModel: '', fallbackModel: '', strategy: '均衡',
    providerSort: '延迟优先', paramOverrideDisabled: false, cacheEnabled: true, zdrOnly: false,
    distillOnly: false, contentSafety: true, whitelistMode: 'none', whitelist: [], blacklist: [],
  });
  let models = $state<any[]>([]);
  let suppliers = $state<any[]>([]);
  let loading = $state(true);
  let error = $state('');
  let errorRequestId = $state('');
  let saving = $state(false);
  let saveError = $state('');
  let savedOk = $state(false);

  async function load() {
    loading = true; error = ''; errorRequestId = '';
    try {
      const [pRes, mRes, sRes] = await Promise.all([
        apiJson<any>('/routing/preferences'), apiJson<any>('/models?pageSize=100'), apiJson<any>('/suppliers?pageSize=100'),
      ]);
      pref = { ...pref, ...(pRes.data || {}) };
      pref.whitelist = Array.isArray(pref.whitelist) ? [...pref.whitelist] : [];
      pref.blacklist = Array.isArray(pref.blacklist) ? [...pref.blacklist] : [];
      models = listOf<any>(mRes.data);
      suppliers = listOf<any>(sRes.data);
      onloaded?.(pref);
      onmode?.(pref);
    } catch (e: any) {
      error = e?.message || '路由偏好加载失败'; errorRequestId = e?.requestId || '';
    } finally { loading = false; }
  }
  $effect(() => { load(); });

  let publicModels = $derived(models.filter((m) => m.status === '公开上线' || m.status === '即将下线' || m.id === pref.defaultModel || m.id === pref.fallbackModel));
  let effectiveSuppliers = $derived(suppliers.filter((s) => !pref.zdrOnly || s.zdr === '支持' || s.zdr === true));

  function toggleList(list: 'whitelist' | 'blacklist', id: string) {
    if (!canEdit) return;
    const arr = [...(pref[list] || [])];
    const i = arr.indexOf(id);
    if (i >= 0) arr.splice(i, 1); else arr.push(id);
    pref[list] = arr;
    savedOk = false;
  }

  async function save() {
    if (!canEdit) return;
    saveError = ''; savedOk = false;
    if (pref.whitelistMode === 'force_white' && !(pref.whitelist || []).length) {
      saveError = '强制白名单模式必须至少选择一个供应商';
      return;
    }
    if (pref.zdrOnly && pref.whitelistMode === 'white' && pref.whitelist.some((id: string) => {
      const s = suppliers.find((x) => x.id === id); return s && s.zdr !== '支持' && s.zdr !== true;
    })) {
      saveError = '白名单中包含不支持 ZDR 的供应商，请调整或关闭 ZDR 约束';
      return;
    }
    saving = true;
    try {
      const body = {
        name: pref.name, isDefault: pref.isDefault, defaultModel: pref.defaultModel, fallbackModel: pref.fallbackModel,
        strategy: pref.strategy, providerSort: pref.providerSort, paramOverrideDisabled: pref.paramOverrideDisabled,
        cacheEnabled: pref.cacheEnabled, zdrOnly: pref.zdrOnly, distillOnly: pref.distillOnly,
        contentSafety: pref.contentSafety, whitelistMode: pref.whitelistMode,
        whitelist: pref.whitelist || [], blacklist: pref.blacklist || [],
      };
      const res = await apiJson<any>('/routing/preferences', 'PUT', body);
      pref = { ...pref, ...(res.data || {}) };
      savedOk = true;
      toast('路由偏好已保存并即时生效');
      onloaded?.(pref);
    } catch (e: any) {
      saveError = errText(e);
    } finally { saving = false; }
  }
</script>

{#if loading}
  <LoadingState text="正在加载路由偏好…" />
{:else if error}
  <ErrorState message={error} requestId={errorRequestId} onretry={load} />
{:else}
  <div class="grid g2">
    {#if mode !== 'privacy'}
      <div class="card">
        <div class="card-head"><div class="card-title" style="font-size:15px">模型调用与自动路由设置</div></div>
        <div class="field">
          <label>偏好名称</label>
          <input class="input" aria-label="偏好名称" bind:value={pref.name} disabled={!canEdit} />
        </div>
        <div class="field">
          <label>默认模型（未指定模型时调用；主模型异常时作为兜底）</label>
          <div class="select-wrap"><select class="select" aria-label="默认模型" bind:value={pref.defaultModel} disabled={!canEdit}>
            {#each publicModels as m}<option value={m.id}>{m.name}（{m.id}）</option>{/each}
          </select></div>
        </div>
        <div class="field">
          <label>兜底模型</label>
          <div class="select-wrap"><select class="select" aria-label="兜底模型" bind:value={pref.fallbackModel} disabled={!canEdit}>
            {#each publicModels as m}<option value={m.id}>{m.name}（{m.id}）</option>{/each}
          </select></div>
        </div>
        <div class="field">
          <label>自动路由策略</label>
          <div class="select-wrap"><select class="select" aria-label="自动路由策略" bind:value={pref.strategy} disabled={!canEdit}>
            <option value="均衡">均衡（默认）</option>
            <option value="成本优先">成本优先</option>
            <option value="效果优先">效果优先</option>
          </select></div>
        </div>
        <div class="field">
          <label>供应商路由排序</label>
          <div class="select-wrap"><select class="select" aria-label="供应商路由排序" bind:value={pref.providerSort} disabled={!canEdit}>
            <option value="延迟优先">延迟优先</option>
            <option value="价格优先">价格优先</option>
            <option value="吞吐优先">吞吐优先</option>
            <option value="平衡">平衡</option>
          </select></div>
        </div>
        <div class="switch-row">
          <div><div class="st">禁用参数覆盖</div><div class="sd">开启后仅使用页面配置，API 传参不生效</div></div>
          <button class="switch {pref.paramOverrideDisabled ? 'on' : ''}" type="button" role="switch" aria-checked={pref.paramOverrideDisabled} aria-label="禁用参数覆盖" disabled={!canEdit} onclick={() => { pref.paramOverrideDisabled = !pref.paramOverrideDisabled; savedOk = false; }}></button>
        </div>
        <div class="switch-row">
          <div><div class="st">接口调用缓存</div><div class="sd">完全一致的请求复用历史成功结果，降低延迟与成本</div></div>
          <button class="switch {pref.cacheEnabled ? 'on' : ''}" type="button" role="switch" aria-checked={pref.cacheEnabled} aria-label="接口调用缓存" disabled={!canEdit} onclick={() => { pref.cacheEnabled = !pref.cacheEnabled; savedOk = false; }}></button>
        </div>
      </div>
    {:else}
      <div class="card">
        <div class="card-head"><div class="card-title" style="font-size:15px">数据政策与隐私设置（路由硬约束）</div></div>
        <div class="switch-row">
          <div><div class="st">零数据留存（ZDR）筛选</div><div class="sd">仅将请求路由至供应商不保留任何数据的模型</div></div>
          <button class="switch {pref.zdrOnly ? 'on' : ''}" type="button" role="switch" aria-checked={pref.zdrOnly} aria-label="零数据留存筛选" disabled={!canEdit} onclick={() => { pref.zdrOnly = !pref.zdrOnly; savedOk = false; }}></button>
        </div>
        <div class="switch-row">
          <div><div class="st">仅允许文本蒸馏的模型</div><div class="sd">限制请求只路由到允许策略的供应商</div></div>
          <button class="switch {pref.distillOnly ? 'on' : ''}" type="button" role="switch" aria-checked={pref.distillOnly} aria-label="文本蒸馏筛选" disabled={!canEdit} onclick={() => { pref.distillOnly = !pref.distillOnly; savedOk = false; }}></button>
        </div>
        <div class="switch-row">
          <div><div class="st">内容安全审核</div><div class="sd">对用户输入与模型输出进行多模态安全审核，不通过返回明确停止原因</div></div>
          <button class="switch {pref.contentSafety ? 'on' : ''}" type="button" role="switch" aria-checked={pref.contentSafety} aria-label="内容安全审核" disabled={!canEdit} onclick={() => { pref.contentSafety = !pref.contentSafety; savedOk = false; }}></button>
        </div>
        <div class="switch-row">
          <div><div class="st">传输与存储加密</div><div class="sd">加密通道传输，密钥与凭据加密存储，最小权限控制（平台固定能力）</div></div>
          <button class="switch on" type="button" role="switch" aria-checked="true" aria-label="传输与存储加密" disabled></button>
        </div>
      </div>
    {/if}
    <div class="card">
      <div class="card-head"><div class="card-title" style="font-size:15px">数据隐私与供应商限制</div></div>
      {#if mode !== 'privacy'}
        <div class="switch-row">
          <div><div class="st">仅路由至零数据留存（ZDR）供应商</div><div class="sd">供应商不保留任何请求数据</div></div>
          <button class="switch {pref.zdrOnly ? 'on' : ''}" type="button" role="switch" aria-checked={pref.zdrOnly} aria-label="仅路由至 ZDR 供应商" disabled={!canEdit} onclick={() => { pref.zdrOnly = !pref.zdrOnly; savedOk = false; }}></button>
        </div>
        <div class="switch-row">
          <div><div class="st">仅允许文本蒸馏的模型</div><div class="sd">限制请求只路由到允许策略的供应商</div></div>
          <button class="switch {pref.distillOnly ? 'on' : ''}" type="button" role="switch" aria-checked={pref.distillOnly} aria-label="仅允许文本蒸馏" disabled={!canEdit} onclick={() => { pref.distillOnly = !pref.distillOnly; savedOk = false; }}></button>
        </div>
        <div class="switch-row">
          <div><div class="st">内容安全审核开关</div><div class="sd">对用户输入与模型输出进行多模态安全审核</div></div>
          <button class="switch {pref.contentSafety ? 'on' : ''}" type="button" role="switch" aria-checked={pref.contentSafety} aria-label="内容安全审核开关" disabled={!canEdit} onclick={() => { pref.contentSafety = !pref.contentSafety; savedOk = false; }}></button>
        </div>
      {/if}
      <div class="field" style="margin-top:12px">
        <label>供应商限制方式</label>
        <div class="select-wrap"><select class="select" aria-label="供应商限制方式" bind:value={pref.whitelistMode} disabled={!canEdit} onchange={() => (savedOk = false)}>
          <option value="none">不限制</option>
          <option value="white">白名单（仅允许信任供应商）</option>
          <option value="black">黑名单（忽略指定供应商）</option>
          <option value="force_white">强制执行白名单</option>
        </select></div>
      </div>
      <div class="field">
        <label>白名单供应商（点击切换）</label>
        <div class="tag-row">
          {#each suppliers as s}
            <button class="chip {pref.whitelist.includes(s.id) ? 'sel' : ''}" type="button" disabled={!canEdit} aria-pressed={pref.whitelist.includes(s.id)} onclick={() => toggleList('whitelist', s.id)}>{s.name}{s.zdr === '支持' || s.zdr === true ? ' · ZDR' : ''}</button>
          {/each}
        </div>
      </div>
      <div class="field">
        <label>黑名单供应商（点击切换）</label>
        <div class="tag-row">
          {#each suppliers as s}
            <button class="chip {pref.blacklist.includes(s.id) ? 'sel' : ''}" type="button" disabled={!canEdit} aria-pressed={pref.blacklist.includes(s.id)} onclick={() => toggleList('blacklist', s.id)}>{s.name}</button>
          {/each}
        </div>
      </div>
      <div class="alert" style="margin-bottom:0">当前可用供应商预览：{effectiveSuppliers.map((s) => s.name).join('、') || '无'}（{pref.zdrOnly ? '已按 ZDR 政策过滤' : '全部'}）</div>
    </div>
  </div>
  {#if saveError}<div class="alert err">{saveError}</div>{/if}
  {#if savedOk}<div class="alert ok">路由偏好已保存并即时生效，变更已写入审计记录。</div>{/if}
  {#if canEdit}
    <div class="row between">
      <span class="small muted">最近更新：{pref.updatedBy || '当前用户'} {#if pref.updatedAt}· {pref.updatedAt}{/if}</span>
      <button class="btn primary" type="button" onclick={save} disabled={saving}>
        {#if saving}<span class="spinner"></span>{/if}保存路由偏好
      </button>
    </div>
  {:else}
    <div class="readonly-note">当前角色仅可查看路由偏好，修改需运营人员或平台管理员权限。</div>
  {/if}
{/if}
