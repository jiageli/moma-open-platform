<script lang="ts">
  import { apiJson, listOf } from '../lib/api';
  import { role, toast, getSessionKey, sessionKey } from '../lib/stores';
  import { canManageKeys, isOps } from '../lib/permissions';
  import { errText, fmtDate, fmtNum } from '../lib/format';
  import KeyPanel from '../components/KeyPanel.svelte';
  import RateLimitPanel from '../components/RateLimitPanel.svelte';
  import CodeBlock from '../components/CodeBlock.svelte';
  import StatusTag from '../components/StatusTag.svelte';
  import EmptyState from '../components/EmptyState.svelte';
  import ErrorState from '../components/ErrorState.svelte';
  import LoadingState from '../components/LoadingState.svelte';
  import InputNumber from '../components/InputNumber.svelte';

  let { initialTab = 0 }: { initialTab?: number } = $props();
  const TABS = ['鉴权能力', 'API 服务能力', '限流与调用管控'];
  let activeTab = $state(Math.min(Math.max(initialTab, 0), TABS.length - 1));

  // keys & token
  let keys = $state<any[]>([]);
  let keysLoading = $state(true);
  let keysError = $state('');
  let keyId = $state('');
  let signingSecret = $state('');
  let ttlSec = $state(300);
  let tokenLoading = $state(false);
  let tokenError = $state('');
  let tokenRequestId = $state('');
  let tokenResult = $state<any>(null);
  let remaining = $state(0);
  let history = $state<any[]>([]);
  let historyLoading = $state(false);
  let timer: any = null;

  async function loadKeys() {
    keysLoading = true; keysError = '';
    try { const res = await apiJson<any>('/api-keys?pageSize=100'); keys = listOf<any>(res.data); if (!keyId && keys.length) keyId = keys[0].id; }
    catch (e: any) { keysError = e?.message || '密钥列表加载失败'; }
    finally { keysLoading = false; }
  }
  async function loadHistory() {
    historyLoading = true;
    try { const res = await apiJson<any>('/api-auth/token-history?pageSize=30'); history = listOf<any>(res.data); }
    catch { history = []; }
    finally { historyLoading = false; }
  }
  $effect(() => { $role; loadKeys(); loadHistory(); });
  $effect(() => {
    return () => { if (timer) clearInterval(timer); };
  });

  function fillSessionKey() {
    const k = getSessionKey();
    if (!k) { toast('当前会话尚未创建密钥，请先新建或轮换密钥', 'warning'); return; }
    keyId = k.id; signingSecret = k.signingSecret;
    toast('已填入本次会话创建的密钥（仅内存，不落盘）', 'info');
  }
  function pickKey(id: string) {
    keyId = id;
    signingSecret = '';
  }
  async function generateToken() {
    tokenError = ''; tokenRequestId = ''; tokenResult = null; remaining = 0;
    if (!keyId.trim()) { tokenError = '请选择或填写密钥 ID'; return; }
    if (!signingSecret.trim()) { tokenError = '请填写签名密钥（创建/轮换密钥时仅展示一次）'; return; }
    const ttl = Number(ttlSec);
    if (!Number.isFinite(ttl) || ttl < 30 || ttl > 3600) { tokenError = '有效秒数需在 30–3600 之间'; return; }
    tokenLoading = true;
    try {
      const res = await apiJson<any>('/api-auth/tokens', 'POST', { keyId: keyId.trim(), signingSecret: signingSecret.trim(), ttlSec: ttl });
      tokenResult = res.data;
      remaining = Number(tokenResult?.expiresIn ?? ttl);
      if (timer) clearInterval(timer);
      timer = setInterval(() => { remaining = Math.max(0, remaining - 1); if (remaining <= 0) { clearInterval(timer); timer = null; } }, 1000);
      toast('动态令牌已生成，每次签名不同');
      loadHistory();
    } catch (e: any) {
      tokenError = errText(e);
      tokenRequestId = e?.requestId || '';
      loadHistory();
    } finally { tokenLoading = false; }
  }
  async function copyText(text: string, label = '内容') {
    try { await navigator.clipboard.writeText(text); toast(`${label}已复制到剪贴板`); }
    catch { toast('复制失败，请手动选择文本复制', 'error'); }
  }
  let authorizationText = $derived(tokenResult?.authorization ? `Authorization: ${tokenResult.authorization}\nExpires-In: ${tokenResult.expiresIn ?? '-'}s\nExpires-At: ${tokenResult.expiresAt || '-'}` : '');
  let mmss = $derived(`${Math.floor(remaining / 60).toString().padStart(2, '0')}:${(remaining % 60).toString().padStart(2, '0')}`);

  // capabilities
  let caps = $state<any>(null);
  let capsLoading = $state(false);
  let capsError = $state('');
  async function loadCaps() {
    capsLoading = true; capsError = '';
    try { const res = await apiJson<any>('/api-service/capabilities'); caps = res.data; }
    catch (e: any) { capsError = e?.message || 'API 服务能力加载失败'; }
    finally { capsLoading = false; }
  }
  $effect(() => { if (activeTab === 1) loadCaps(); });

  const SERVICE_CARDS = [
    { title: '模型服务 API', desc: '通用大模型与农业行业大模型按需调用，可指定 temperature 等参数控制专业度。' },
    { title: '知识助手 API', desc: '封装农业知识图谱查询能力，自然语言检索《农作物病虫害防治条例》等权威资料。' },
    { title: '问答 API', desc: '端到端一体化农技咨询方案，内置多轮对话管理与上下文跟踪。' },
  ];
</script>

<div class="tabs">
  {#each TABS as t, i}
    <button class="tab {activeTab === i ? 'active' : ''}" type="button" onclick={() => (activeTab = i)}>{t}</button>
  {/each}
</div>

{#if activeTab === 0}
  <div class="card">
    <div class="card-head"><div><div class="card-title">三层密钥体系</div><div class="card-sub">调用密钥 → 密钥设置 → 管理密钥；未携带密钥或密钥无效的请求一律拒绝，不存在匿名调用通道</div></div></div>
    <div class="grid g3 tight">
      <div class="feature-card"><span class="feature-icon">⚿</span><h4>调用密钥</h4><p>终端用户调用模型服务的凭证，支持积分/调用次数/Token 限额、有效期与绑定密钥设置。</p></div>
      <div class="feature-card"><span class="feature-icon">⚙</span><h4>密钥设置</h4><p>绑定配置，支持限额类型及模型、供应商范围限制，冻结即时生效且不可逆。</p></div>
      <div class="feature-card"><span class="feature-icon">⛨</span><h4>管理密钥</h4><p>通过接口新增与管理调用密钥，支撑管理员对基础用户密钥的运维；密钥仅创建时完整展示一次。</p></div>
    </div>
    <div class="alert">未携带密钥或密钥无效的请求一律拒绝；密钥创建后仅完整展示一次，停用即时生效且不可逆；网关侧毫秒级校验，鉴权结果参与路由硬约束。动态令牌每次签名不同，防重放与篡改；密钥明文不落库、不入日志、不在列表展示。</div>
  </div>

  <div class="card">
    <div class="card-head"><div><div class="card-title">动态时效令牌生成 · 一请求一密防篡改</div><div class="card-sub">API KEY = 密钥 ID + 签名密钥；生成 Authorization 与倒计时，历史不回显令牌明文</div></div><span class="tag blue">真实签名请求</span></div>
    <div class="grid g2">
      <div>
        <div class="field">
          <label>密钥 ID<span class="req">*</span></label>
          {#if keys.length}
            <div class="select-wrap"><select class="select" aria-label="密钥 ID" bind:value={keyId} onchange={(e) => pickKey((e.currentTarget as HTMLSelectElement).value)}>
              {#each keys as k}<option value={k.id}>{k.id} · {k.keyPrefix || '已脱敏'} · {k.name}</option>{/each}
            </select></div>
          {:else}
            <input class="input" aria-label="密钥 ID" placeholder="ak_..." bind:value={keyId} />
          {/if}
        </div>
        <div class="field">
          <label>签名密钥（Secret）<span class="req">*</span></label>
          <input class="input" type="password" aria-label="签名密钥" placeholder="仅创建/轮换密钥时完整展示一次；不落盘" bind:value={signingSecret} autocomplete="off" />
          {#if $sessionKey}
            <div class="hint"><button class="link-btn" type="button" onclick={fillSessionKey}>填入本次会话创建的密钥（仅内存）</button></div>
          {/if}
        </div>
        <div class="field">
          <label>有效秒数（30–3600）</label>
          <InputNumber bind:value={ttlSec} min={30} max={3600} step={30} unit="秒" label="有效秒数" />
        </div>
        <button class="btn primary" type="button" data-testid="token-generate" onclick={generateToken} disabled={tokenLoading}>
          {#if tokenLoading}<span class="spinner"></span>生成中…{:else}生成动态令牌{/if}
        </button>
      </div>
      <div>
        <div class="field">
          <label>生成的 Authorization 请求头</label>
          {#if tokenResult}
            <div class="card" style="background:var(--color-bg-surface);padding:12px">
              <div class="code-block" style="white-space:pre-wrap;word-break:break-all">{authorizationText}</div>
              <div class="row between" style="margin-top:8px">
                <span class="small">有效期剩余 <b class="mono">{mmss}</b>{#if remaining <= 0} · 已过期{/if}</span>
                <button class="btn sm" type="button" onclick={() => copyText(authorizationText, 'Authorization')}>复制 Authorization</button>
              </div>
              {#if tokenResult.warning}<div class="alert warn" style="margin:8px 0 0">{tokenResult.warning}</div>{/if}
            </div>
          {:else}
            <div class="empty-state" data-testid="empty-state" style="padding:22px 12px"><div class="empty-title">尚未生成动态令牌</div><div class="empty-desc">填写密钥 ID、签名密钥与有效秒数后生成；每次生成签名均不同，防止重放与篡改。</div></div>
          {/if}
        </div>
        {#if tokenError}<div class="alert err">{tokenError}{#if tokenRequestId}（requestId: {tokenRequestId}）{/if}</div>{/if}
        <div class="small muted">所有 API 请求均在 Authorization HTTP 头中包含专属令牌，网关侧毫秒级校验签名与有效期；停用密钥后令牌生成将被拒绝。</div>
      </div>
    </div>
    <div class="divider"></div>
    <div class="card-head"><div class="card-title" style="font-size:15px">令牌生成历史（不回显明文）</div><button class="btn sm" type="button" onclick={loadHistory} disabled={historyLoading}>{historyLoading ? '刷新中…' : '刷新'}</button></div>
    {#if !history.length}
      <EmptyState title="暂无令牌生成历史" desc="生成动态令牌后，将记录时间、密钥、有效期与结果（不存令牌明文）。" />
    {:else}
      <div class="table-wrap"><table class="data-table compact" style="min-width:680px">
        <thead><tr><th>时间</th><th>密钥 ID</th><th>有效秒数</th><th>过期时间</th><th>结果</th><th>失败原因</th></tr></thead>
        <tbody>{#each history as h}<tr><td class="small">{fmtDate(h.createdAt)}</td><td class="mono">{h.keyId}</td><td class="cell-num">{h.ttlSec}</td><td class="small">{fmtDate(h.expiresAt)}</td><td><StatusTag status={h.result || '-'} /></td><td class="small">{h.failReason || '-'}</td></tr>{/each}</tbody>
      </table></div>
    {/if}
  </div>

  <KeyPanel />
{:else if activeTab === 1}
  <div class="card">
    <div class="card-head"><div><div class="card-title">API 服务能力</div><div class="card-sub">模型 / 知识助手 / 问答三类 API 服务与六类底层接口服务；支持流式输出、函数调用、会话上下文管理与文件处理</div></div><span class="tag orange">演示数据 · 2026-12</span></div>
    <div class="grid g3 tight">
      {#each SERVICE_CARDS as c}<div class="feature-card"><span class="feature-icon">⌘</span><h4>{c.title}</h4><p>{c.desc}</p></div>{/each}
    </div>
    <div class="alert">六类接口服务：基础语言模型服务 · 多模态模型服务 · 密钥管理服务 · 场景类服务（联网搜索）· 会话服务 · 文件服务。</div>
    <div class="card">
      <div class="card-head"><div class="card-title" style="font-size:15px">后端 API 服务能力清单</div><button class="btn sm" type="button" onclick={loadCaps} disabled={capsLoading}>{capsLoading ? '刷新中…' : '刷新'}</button></div>
      {#if capsLoading}
        <LoadingState text="正在加载 API 服务能力…" />
      {:else if capsError}
        <ErrorState message={capsError} onretry={loadCaps} />
      {:else if caps}
        {#if (caps.apis || []).length}<div class="grid g3 tight">{#each caps.apis as a}<div class="feature-card"><h4>{a.name}</h4><p>{a.desc}</p></div>{/each}</div>{/if}
        <div class="divider"></div>
        <div class="small bold" style="margin-bottom:6px">六类底层接口服务</div>
        <div class="tag-row">{#each caps.underlying || [] as u}<span class="tag cyan">{u}</span>{/each}</div>
      {:else}
        <EmptyState title="暂无 API 服务能力数据" desc="点击刷新重试。" actionLabel="刷新" onaction={loadCaps} />
      {/if}
    </div>
  </div>
{:else if activeTab === 2}
  <div class="card">
    <div class="grid g2 tight">
      <div class="feature-card"><span class="feature-icon">⚖</span><h4>双维度独立判定</h4><p>每分钟请求数（RPM）与每分钟输入 + 输出 Token 消耗总量（TPM）同时生效，任一超限返回 429 与重试建议。</p></div>
      <div class="feature-card"><span class="feature-icon">▤</span><h4>分级限额与用量联动</h4><p>默认策略与特殊策略差异化配置，用量达到阈值推送预警，批量推理按排队机制处理。</p></div>
    </div>
    <div class="alert">限流判定在调用链路入口实时执行，对全部调用通道统一生效；计数按分钟周期滚动重置；特殊策略优先于默认策略；额度调低提前通知相关用户。收到 429 后请按 Retry-After 建议等待后重试。</div>
  </div>
  <RateLimitPanel canEditOverride={isOps($role)} />
{/if}
