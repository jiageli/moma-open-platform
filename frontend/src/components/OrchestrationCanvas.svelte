<script lang="ts">
  import { apiJson, listOf } from '../lib/api';
  import { role, toast } from '../lib/stores';
  import { canOperateMulti } from '../lib/permissions';
  import { errText, fmtDate } from '../lib/format';
  import StatusTag from './StatusTag.svelte';
  import EmptyState from './EmptyState.svelte';
  import ErrorState from './ErrorState.svelte';
  import LoadingState from './LoadingState.svelte';
  import InputNumber from './InputNumber.svelte';

  let canEdit = $derived(canOperateMulti($role));

  const NODE_TYPES: Record<string, { label: string; color: string }> = {
    http_entry: { label: 'HTTP 入口', color: '#165DFF' },
    intent_route: { label: '意图识别 / 分类', color: '#7B61FF' },
    model: { label: '模型服务', color: '#00B42A' },
    a2a: { label: 'A2A Agent', color: '#FF7D00' },
    function: { label: '业务函数 / 工具', color: '#00A6C0' },
  };
  const PALETTE_TYPES = ['http_entry', 'intent_route', 'model', 'a2a', 'function'];

  let loading = $state(true);
  let loadError = $state('');
  let loadRequestId = $state('');
  let list = $state<any[]>([]);
  let activeId = $state('');
  let name = $state('新编排');
  let status = $state('草稿');
  let nodes = $state<any[]>([]);
  let edges = $state<any[]>([]);
  let selectedId = $state('');
  let selectedEdgeIdx = $state(-1);
  let zoom = $state(1);
  let saving = $state(false);
  let saveError = $state('');
  let saveOk = $state('');
  let savedAt = $state('');
  let updatedBy = $state('');
  let dragState: any = null;
  let models = $state<any[]>([]);
  let agents = $state<any[]>([]);

  function normalizeEdges(raw: any[]): any[] {
    if (!Array.isArray(raw)) return [];
    return raw.map((e) => Array.isArray(e) ? { from: e[0], to: e[1] } : { from: e.from || e.source, to: e.to || e.target }).filter((e) => e.from && e.to);
  }
  function normalizeNodes(raw: any[]): any[] {
    if (!Array.isArray(raw)) return [];
    return raw.map((n, i) => ({ id: n.id || `n${i + 1}`, type: n.type || 'model', name: n.name || n.type || '节点', x: Number(n.x ?? 20 + i * 170), y: Number(n.y ?? 60), config: n.config && typeof n.config === 'object' ? { ...n.config } : {} }));
  }

  function applyOrch(o: any) {
    activeId = o?.id || '';
    name = o?.name || '新编排';
    status = o?.status || '草稿';
    nodes = normalizeNodes(o?.nodes || []);
    edges = normalizeEdges(o?.edges || []);
    updatedBy = o?.updatedBy || '';
    selectedId = nodes[0]?.id || '';
    selectedEdgeIdx = -1; saveError = ''; saveOk = '';
  }

  function draftOrch() {
    applyOrch({
      id: '', name: '农技问答编排', status: '草稿',
      nodes: [
        { id: 'n1', type: 'http_entry', name: '入口：农技问答请求', x: 24, y: 70 },
        { id: 'n2', type: 'model', name: '模型服务：农业大模型 72B', x: 244, y: 70, config: { modelId: 'moma-agri-72b', timeoutMs: 30000 } },
      ],
      edges: [{ from: 'n1', to: 'n2' }],
    });
  }

  async function load() {
    loading = true; loadError = ''; loadRequestId = '';
    try {
      const [oRes, mRes, aRes] = await Promise.all([
        apiJson<any>('/orchestrations'),
        apiJson<any>('/models?pageSize=100').catch(() => null),
        apiJson<any>('/a2a/agents?pageSize=100').catch(() => null),
      ]);
      list = listOf<any>(oRes.data);
      if (mRes) models = listOf<any>(mRes.data);
      if (aRes) agents = listOf<any>(aRes.data);
      if (list.length) {
        const first = list[0];
        if (first?.id) {
          try {
            const detail = await apiJson<any>(`/orchestrations/${encodeURIComponent(first.id)}`);
            applyOrch({ ...first, ...(detail.data || {}) });
          } catch { applyOrch(first); }
        } else applyOrch(first);
      } else {
        draftOrch();
      }
    } catch (e: any) {
      loadError = e?.message || '编排加载失败'; loadRequestId = e?.requestId || '';
      draftOrch();
    } finally { loading = false; }
  }
  $effect(() => { $role; load(); });

  function addNode(type = 'model') {
    if (!canEdit) return;
    let i = 1; const ids = new Set(nodes.map((n) => n.id));
    while (ids.has(`n${i}`)) i += 1;
    const id = `n${i}`;
    const x = 24 + ((nodes.length) % 4) * 170;
    const y = 60 + Math.floor(nodes.length / 4) * 120;
    const node: any = { id, type, name: `${NODE_TYPES[type]?.label || '节点'} ${i}`, x, y, config: {} };
    if (type === 'model') node.config = { modelId: models[0]?.id || 'moma-agri-72b', timeoutMs: 30000 };
    if (type === 'intent_route') node.config = { strategy: '均衡', timeoutMs: 5000, retries: 2 };
    if (type === 'a2a') node.config = { agent: agents[0]?.name || '植保决策智能体', timeoutMs: 30000 };
    if (type === 'function') node.config = { timeoutMs: 5000, retries: 1 };
    nodes = [...nodes, node];
    selectedId = id; selectedEdgeIdx = -1; saveOk = '';
  }

  let selectedNode = $derived(nodes.find((n) => n.id === selectedId) || null);
  let edgeTargets = $derived(nodes.filter((n) => n.id !== selectedId));

  function addEdge() {
    if (!canEdit || !selectedNode || !edgeTargets.length || !edgeTarget) return;
    if (selectedNode.id === edgeTarget) { saveError = '不能将节点连接到自身'; return; }
    if (edges.some((e) => e.from === selectedNode.id && e.to === edgeTarget)) { saveError = '该连线已存在'; return; }
    if (edges.some((e) => e.from === selectedNode.id)) { saveError = '该节点已有出边：每个节点仅允许一条出线（出度为 1 或终结点），请选择终结点继续连线'; return; }
    edges = [...edges, { from: selectedNode.id, to: edgeTarget }];
    saveError = ''; saveOk = '';
  }
  let edgeTarget = $state('');

  function removeEdge(idx: number) {
    if (!canEdit) return;
    edges = edges.filter((_, i) => i !== idx);
    saveOk = '';
  }
  function removeSelected() {
    if (!canEdit || !selectedNode) return;
    const id = selectedNode.id;
    nodes = nodes.filter((n) => n.id !== id);
    edges = edges.filter((e) => e.from !== id && e.to !== id);
    selectedId = nodes[0]?.id || '';
    selectedEdgeIdx = -1; saveOk = '';
  }
  function renameSelected() {
    // binding handles rename; this function exists for explicit action/aria
  }
  function autoLayout() {
    if (!canEdit) return;
    const levels: Record<string, number> = {};
    const entry = nodes.find((n) => n.type === 'http_entry') || nodes[0];
    const queue: string[] = entry ? [entry.id] : [];
    if (entry) levels[entry.id] = 0;
    while (queue.length) {
      const cur = queue.shift()!;
      for (const e of edges.filter((x) => x.from === cur)) {
        if (levels[e.to] === undefined) { levels[e.to] = levels[cur] + 1; queue.push(e.to); }
      }
    }
    nodes = nodes.map((n) => ({ ...n, x: 24 + (levels[n.id] ?? 0) * 190, y: 64 + (n.type === 'a2a' ? 110 : 0) }));
    saveOk = '';
  }

  // drag
  function startDrag(e: PointerEvent, n: any) {
    if (!canEdit) return;
    if ((e.target as HTMLElement).closest('input,select,textarea,button')) return;
    selectedId = n.id; selectedEdgeIdx = -1;
    dragState = { id: n.id, startX: e.clientX, startY: e.clientY, origX: n.x, origY: n.y };
    window.addEventListener('pointermove', onDragMove);
    window.addEventListener('pointerup', endDrag);
  }
  function onDragMove(e: PointerEvent) {
    if (!dragState) return;
    const dx = (e.clientX - dragState.startX) / zoom;
    const dy = (e.clientY - dragState.startY) / zoom;
    nodes = nodes.map((n) => n.id === dragState.id ? { ...n, x: Math.max(8, dragState.origX + dx), y: Math.max(8, dragState.origY + dy) } : n);
  }
  function endDrag() {
    dragState = null;
    window.removeEventListener('pointermove', onDragMove);
    window.removeEventListener('pointerup', endDrag);
  }

  function validate(): string[] {
    const errs: string[] = [];
    const entries = nodes.filter((n) => n.type === 'http_entry');
    if (!nodes.length) errs.push('画布为空：至少需要一个入口节点');
    if (!entries.length) errs.push('缺少入口节点：必须包含 HTTP 入口节点作为起点');
    if (entries.length > 1) errs.push('入口节点不唯一：仅允许一个 HTTP 入口节点');
    // isolated / reachability
    if (entries.length) {
      const reachable = new Set<string>();
      const q = [entries[0].id]; reachable.add(entries[0].id);
      while (q.length) {
        const cur = q.shift()!;
        for (const e of edges) {
          if (e.from === cur && !reachable.has(e.to)) { reachable.add(e.to); q.push(e.to); }
        }
      }
      for (const n of nodes) {
        if (!reachable.has(n.id)) errs.push(`孤立节点：${n.name}（${n.id}）从入口节点不可达`);
      }
    }
    // out-degree check
    for (const n of nodes) {
      const out = edges.filter((e) => e.from === n.id).length;
      if (out > 1) errs.push(`节点分支数必须为 1 或终点：${n.name}（${n.id}）当前出度为 ${out}`);
    }
    // cycle detection
    const visiting = new Set<string>(); const visited = new Set<string>(); let cycle = false;
    const dfs = (id: string) => {
      if (visiting.has(id)) { cycle = true; return; }
      if (visited.has(id)) return;
      visiting.add(id);
      for (const e of edges) if (e.from === id) dfs(e.to);
      visiting.delete(id); visited.add(id);
    };
    nodes.forEach((n) => dfs(n.id));
    if (cycle) errs.push('检测到环路：编排连线不允许形成循环依赖');
    if (!edges.length && nodes.length > 1) errs.push('节点未连线：请为节点建立调用关系');
    return errs;
  }
  let issues = $derived(validate());

  async function save() {
    if (!canEdit) return;
    saveError = ''; saveOk = '';
    const errs = validate();
    if (errs.length) { saveError = `编排校验未通过：${errs.join('；')}`; return; }
    if (!name.trim()) { saveError = '请填写编排名称'; return; }
    saving = true;
    try {
      const body = {
        name: name.trim(),
        nodes: nodes.map((n) => ({ id: n.id, type: n.type, name: n.name, x: Number(n.x), y: Number(n.y), config: n.config || {} })),
        edges: edges.map((e) => ({ from: e.from, to: e.to })),
      };
      let res;
      if (activeId) res = await apiJson<any>(`/orchestrations/${encodeURIComponent(activeId)}`, 'PUT', body);
      else res = await apiJson<any>('/orchestrations', 'POST', body);
      const o = res.data || {};
      if (o.id) activeId = o.id;
      status = o.status || '已保存';
      updatedBy = o.updatedBy || updatedBy;
      savedAt = new Date().toLocaleTimeString('zh-CN', { hour12: false });
      saveOk = '编排已保存并发布，入口/孤立节点/环路校验通过。';
      toast('编排流程已保存并发布');
      try { const lr = await apiJson<any>('/orchestrations'); list = listOf<any>(lr.data); } catch {}
    } catch (e: any) {
      saveError = errText(e);
    } finally { saving = false; }
  }

  async function loadOther(id: string) {
    try {
      const res = await apiJson<any>(`/orchestrations/${encodeURIComponent(id)}`);
      applyOrch(res.data);
    } catch { const o = list.find((x) => x.id === id); if (o) applyOrch(o); }
  }
  function newDraft() {
    if (!canEdit) return;
    list = list.filter((x) => x.id);
    activeId = '';
    draftOrch();
  }
</script>

<div class="card" data-testid="orchestration-save">
  <div class="card-head">
    <div><div class="card-title">智能体服务编排画布</div><div class="card-sub">模型服务 · Agent 服务 · 业务服务灵活编排；支持节点拖拽、连线、选中配置、重命名、删除、缩放、自动布局与保存校验</div></div>
    <div class="row">
      {#if list.length}
        <div class="select-wrap" style="min-width:200px"><select class="select sm" aria-label="切换编排" value={activeId} onchange={(e) => loadOther((e.currentTarget as HTMLSelectElement).value)}>
          {#if !activeId}<option value="">新编排（草稿）</option>{/if}
          {#each list as o}<option value={o.id}>{o.name}</option>{/each}
        </select></div>
      {/if}
      <button class="btn sm" type="button" onclick={newDraft} disabled={!canEdit}>新建草稿</button>
      <button class="btn sm" type="button" onclick={load} disabled={loading}>刷新</button>
    </div>
  </div>
  {#if loading}
    <LoadingState text="正在加载编排画布…" />
  {:else}
    {#if loadError}<div style="margin-bottom:10px"><ErrorState message={loadError} requestId={loadRequestId} onretry={load} /></div>{/if}
    <div class="toolbar">
      <div class="row">
        <span class="tag {status === '已保存' ? 'green' : ''}">{status}</span>
        {#if updatedBy}<span class="small muted">更新人：{updatedBy}</span>{/if}
        {#if savedAt}<span class="small muted">保存时间：{savedAt}</span>{/if}
      </div>
      <div class="row">
        <button class="btn sm" type="button" onclick={() => (zoom = Math.max(0.6, Number((zoom - 0.1).toFixed(2))))} aria-label="缩小画布">−</button>
        <span class="small mono" style="width:44px;text-align:center">{Math.round(zoom * 100)}%</span>
        <button class="btn sm" type="button" onclick={() => (zoom = Math.min(1.5, Number((zoom + 0.1).toFixed(2))))} aria-label="放大画布">＋</button>
        <button class="btn sm" type="button" onclick={() => (zoom = 1)}>重置缩放</button>
        <button class="btn sm" type="button" onclick={autoLayout} disabled={!canEdit}>自动布局</button>
        <button class="btn primary sm" type="button" data-testid="orch-save" onclick={save} disabled={saving || !canEdit}>
          {#if saving}<span class="spinner"></span>{/if}保存编排
        </button>
      </div>
    </div>
    {#if !canEdit}<div class="alert warn" style="margin-bottom:10px">当前角色无编排保存权限，以下画布仅可查看。</div>{/if}
    {#if saveError}<div class="alert err">{saveError}</div>{/if}
    {#if saveOk}<div class="alert ok">{saveOk}</div>{/if}
    {#if issues.length}
      <div class="alert warn" style="margin-bottom:10px">编排校验提示：{issues.join('；')}。保存前需修复缺失入口、孤立节点或环路问题。</div>
    {/if}
    <div class="orch-wrap">
      <div class="orch-palette">
        <div class="small bold" style="margin-bottom:6px">节点面板</div>
        {#each PALETTE_TYPES as t}
          <button class="btn sm" type="button" disabled={!canEdit} onclick={() => addNode(t)}><span style="width:8px;height:8px;border-radius:50%;background:{NODE_TYPES[t].color};display:inline-block"></span>{NODE_TYPES[t].label}</button>
        {/each}
        <button class="btn sm primary" type="button" data-testid="orch-node-add" disabled={!canEdit} onclick={() => addNode('model')}>＋ 添加节点</button>
        <div class="hint" style="margin-top:8px">拖动节点调整位置；先选中节点，再在右侧配置目标节点与连线。</div>
      </div>
      <div class="orch-canvas-scroll" data-testid="orchestration-canvas">
        <div style="width:{Math.max(900, 920 * zoom)}px;height:{Math.max(460, 480 * zoom)}px">
          <div class="orch-canvas" style="width:900px;height:460px;transform:scale({zoom});transform-origin:top left">
            <svg class="orch-edges" width="900" height="460" aria-hidden="true">
              <defs><marker id="orch-arrow" markerWidth="8" markerHeight="8" refX="7" refY="4" orient="auto"><path d="M0 0 L8 4 L0 8Z" fill="#165DFF" /></marker></defs>
              {#each edges as e, i}
                {#if nodes.find((n) => n.id === e.from) && nodes.find((n) => n.id === e.to)}
                  {@const a = nodes.find((n) => n.id === e.from)}
                  {@const b = nodes.find((n) => n.id === e.to)}
                  <line x1={a.x + 150} y1={a.y + 31} x2={b.x} y2={b.y + 31} stroke={selectedEdgeIdx === i ? '#FF7D00' : '#165DFF'} stroke-width="2" marker-end="url(#orch-arrow)" />
                {/if}
              {/each}
            </svg>
            {#each nodes as n (n.id)}
              <div class="orch-node {selectedId === n.id ? 'selected' : ''}" role="button" tabindex="0" aria-label={`节点 ${n.name}`}
                   style="left:{n.x}px;top:{n.y}px;border-left:4px solid {NODE_TYPES[n.type]?.color || '#165DFF'}"
                   onclick={() => { selectedId = n.id; selectedEdgeIdx = -1; }}
                   onkeydown={(e) => { if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); selectedId = n.id; } }}
                   onpointerdown={(e) => startDrag(e, n)}>
                <div class="node-type">{NODE_TYPES[n.type]?.label || n.type}</div>
                <div class="node-name">{n.name}</div>
                <div class="small muted mono">{n.id}</div>
              </div>
            {/each}
          </div>
        </div>
      </div>
      <div class="orch-props">
        <div class="small bold" style="margin-bottom:8px">选中节点配置</div>
        {#if selectedNode}
          <div class="field"><label>节点名称（重命名）</label><input class="input sm" aria-label="节点名称" bind:value={selectedNode.name} oninput={() => (saveOk = '')} disabled={!canEdit} /></div>
          <div class="kv" style="margin-bottom:8px"><span class="k">节点 ID</span><span class="v mono">{selectedNode.id}</span><span class="k">类型</span><span class="v">{NODE_TYPES[selectedNode.type]?.label || selectedNode.type}</span></div>
          {#if selectedNode.type === 'model'}
            <div class="field"><label>模型</label><div class="select-wrap"><select class="select sm" aria-label="节点模型" bind:value={selectedNode.config.modelId} disabled={!canEdit}>
              {#each models as m}<option value={m.id}>{m.name}</option>{/each}
              {#if !models.length}<option value={selectedNode.config.modelId || 'moma-agri-72b'}>{selectedNode.config.modelId || 'moma-agri-72b'}</option>{/if}
            </select></div></div>
            <div class="field"><label>超时（ms）</label><InputNumber bind:value={selectedNode.config.timeoutMs} min={1000} max={120000} step={1000} unit="ms" label="节点超时" size="sm" disabled={!canEdit} /></div>
          {:else if selectedNode.type === 'intent_route'}
            <div class="field"><label>路由策略</label><div class="select-wrap"><select class="select sm" aria-label="节点路由策略" bind:value={selectedNode.config.strategy} disabled={!canEdit}><option>均衡</option><option>成本优先</option><option>效果优先</option></select></div></div>
            <div class="field"><label>超时（ms）</label><InputNumber bind:value={selectedNode.config.timeoutMs} min={100} max={30000} step={100} unit="ms" label="节点超时" size="sm" disabled={!canEdit} /></div>
          {:else if selectedNode.type === 'a2a'}
            <div class="field"><label>Agent</label><div class="select-wrap"><select class="select sm" aria-label="节点 Agent" bind:value={selectedNode.config.agent} disabled={!canEdit}>
              {#each agents as a}<option value={a.name}>{a.name}</option>{/each}
              {#if !agents.length}<option value={selectedNode.config.agent || '植保决策智能体'}>{selectedNode.config.agent || '植保决策智能体'}</option>{/if}
            </select></div></div>
          {:else if selectedNode.type === 'function'}
            <div class="field"><label>超时（ms）</label><InputNumber bind:value={selectedNode.config.timeoutMs} min={100} max={30000} step={100} unit="ms" label="节点超时" size="sm" disabled={!canEdit} /></div>
          {:else}
            <div class="small muted">HTTP 入口作为编排起点，无需额外业务配置。</div>
          {/if}
          <div class="field" style="margin-top:10px"><label>添加到目标节点的连线</label>
            <div class="row">
              <div class="select-wrap grow"><select class="select sm" aria-label="连线目标节点" bind:value={edgeTarget}>
                <option value="">选择目标节点</option>
                {#each edgeTargets as n}<option value={n.id}>{n.name}（{n.id}）</option>{/each}
              </select></div>
              <button class="btn sm" type="button" onclick={addEdge} disabled={!canEdit || !edgeTarget}>添加连线</button>
            </div>
          </div>
          {#if edges.length}
            <div class="small bold" style="margin:8px 0 4px">已配置连线</div>
            {#each edges as e, i}
              <div class="row between small" style="margin-bottom:4px">
                <span class="mono">{e.from} → {e.to}</span>
                <button class="link-btn danger" type="button" disabled={!canEdit} onclick={() => removeEdge(i)}>删除</button>
              </div>
            {/each}
          {/if}
          <div class="btn-row" style="margin-top:10px">
            <button class="btn sm danger" type="button" disabled={!canEdit} onclick={removeSelected}>删除选中节点</button>
          </div>
        {:else}
          <div class="empty-state" style="padding:18px 10px"><div class="empty-title">未选中节点</div><div class="empty-desc">点击画布节点查看并编辑配置。</div></div>
        {/if}
      </div>
    </div>
    <div class="hint" style="margin-top:10px">保存前校验：必须恰有一个 HTTP 入口节点、无孤立节点（从入口可达）、无环路。后端再次校验并返回字段级错误；AI 不参与编排保存。</div>
  {/if}
</div>
