<script lang="ts">
  import { apiJson, listOf } from '../lib/api';
  import { role, toast, ROLE_OPTIONS, type RoleCode } from '../lib/stores';
  import { navigate } from '../lib/router';
  import { navForRole } from '../lib/routes';
  import { canSysRead, canSysWrite, canDecideApproval, isOps } from '../lib/permissions';
  import { errText, fmtDate, fmtNum } from '../lib/format';
  import Modal from '../components/Modal.svelte';
  import ConfirmDialog from '../components/ConfirmDialog.svelte';
  import StatusTag from '../components/StatusTag.svelte';
  import EmptyState from '../components/EmptyState.svelte';
  import ErrorState from '../components/ErrorState.svelte';
  import LoadingState from '../components/LoadingState.svelte';
  import InputNumber from '../components/InputNumber.svelte';

  let { initialTab = 0 }: { initialTab?: number } = $props();
  const TABS = ['用户权限与运营管控', '分级权限使用'];
  let activeTab = $state(Math.min(Math.max(initialTab, 0), TABS.length - 1));

  // roles & permissions
  let roles = $state<any[]>([]);
  let rolesLoading = $state(true);
  let rolesError = $state('');
  let permissions = $state<any>(null);
  let permLoading = $state(true);
  let permError = $state('');

  function toRoleCode(r: any): RoleCode | null {
    const code = String(r?.code || '').trim();
    if (['platform_admin', 'ops', 'developer', 'guest'].includes(code)) return code as RoleCode;
    const name = String(r?.name || r?.label || r?.code || '');
    if (name.includes('平台管理员')) return 'platform_admin';
    if (name.includes('运营人员')) return 'ops';
    if (name.includes('应用开发者')) return 'developer';
    if (name.includes('访客')) return 'guest';
    return null;
  }
  let roleCards = $derived.by(() => {
    const base = ROLE_OPTIONS.map((o) => ({ ...o }));
    if (roles.length) {
      return base.map((b) => {
        const found = roles.find((r) => toRoleCode(r) === b.code);
        return found ? { ...b, label: found.name || b.label, desc: found.description || b.desc } : b;
      });
    }
    return base;
  });
  let permRoles = $derived.by(() => {
    if (Array.isArray(permissions?.roles)) {
      return permissions.roles.map((r: any) => {
        if (typeof r === 'string') {
          const found = roles.find((x) => x.code === r || x.name === r);
          return { key: r, label: found?.name || r };
        }
        return { key: r.code || r.name, label: r.name || r.code };
      });
    }
    return ROLE_OPTIONS.map((r) => ({ key: r.code, label: r.label }));
  });
  let permRows = $derived(Array.isArray(permissions?.rows) ? permissions.rows : []);
  function permValue(row: any, key: string): string {
    if (Object.prototype.hasOwnProperty.call(row, key)) return row[key];
    const r = roles.find((x) => x.code === key || x.name === key || toRoleCode(x) === key);
    if (r) {
      const byName = row[r.name]; if (byName !== undefined) return byName;
      const byCode = row[r.code]; if (byCode !== undefined) return byCode;
    }
    return 'none';
  }
  function permLabel(v: any): string {
    return ({ none: '—', read: '只读', operate: '可操作', operate_ops: '可运营', manage: '可管理' } as Record<string, string>)[String(v)] || String(v);
  }
  function permClass(v: any): string {
    if (v === 'manage') return 'green'; if (v === 'operate_ops') return 'blue'; if (v === 'operate') return 'cyan'; if (v === 'read') return ''; return '';
  }
  function isCurrentRole(key: string): boolean {
    return key === $role || (roles.find((r) => r.code === key || r.name === key) && toRoleCode(roles.find((r) => r.code === key || r.name === key)) === $role);
  }

  async function loadRoles() {
    rolesLoading = true; rolesError = '';
    try { const res = await apiJson<any>('/sys/roles'); roles = listOf<any>(res.data); }
    catch (e: any) { rolesError = e?.message || '角色清单加载失败'; }
    finally { rolesLoading = false; }
    permLoading = true; permError = '';
    try { const res = await apiJson<any>('/sys/permissions'); permissions = res.data; }
    catch (e: any) { permError = e?.message || '权限矩阵加载失败'; }
    finally { permLoading = false; }
  }
  $effect(() => { $role; if (canSysRead($role)) loadRoles(); });

  function switchRole(code: RoleCode) {
    if (code === $role) return;
    role.set(code);
    toast(`已切换为${ROLE_OPTIONS.find((r) => r.code === code)?.label}`, 'info');
  }

  // audits
  let audits = $state<any[]>([]);
  let auditLoading = $state(true);
  let auditError = $state('');
  let auditRequestId = $state('');
  let auditModule = $state('');
  let auditResult = $state('');
  let auditSecurity = $state(false);
  let auditQuery = $state('');
  let auditActor = $state('');
  let securityEvents = $state<any[]>([]);
  let secLoading = $state(false);
  let secError = $state('');
  async function loadAudits() {
    if (!canSysRead($role)) return;
    auditLoading = true; auditError = ''; auditRequestId = '';
    try {
      const qs = new URLSearchParams();
      qs.set('pageSize', '100');
      if (auditModule) qs.set('module', auditModule);
      if (auditResult) qs.set('result', auditResult);
      if (auditSecurity) qs.set('security', 'true');
      if (auditQuery.trim()) qs.set('q', auditQuery.trim());
      if (auditActor.trim()) qs.set('actor', auditActor.trim());
      const res = await apiJson<any>(`/sys/audit?${qs.toString()}`);
      audits = listOf<any>(res.data);
    } catch (e: any) { auditError = e?.message || '审计日志加载失败'; auditRequestId = e?.requestId || ''; }
    finally { auditLoading = false; }
  }
  $effect(() => { if (activeTab === 0 && canSysRead($role)) loadAudits(); });
  async function loadSecurityEvents() {
    secLoading = true; secError = '';
    try { const res = await apiJson<any>('/sys/security/events?pageSize=50'); securityEvents = listOf<any>(res.data); }
    catch (e: any) { secError = e?.message || '安全日志加载失败'; }
    finally { secLoading = false; }
  }

  // members for operations
  let members = $state<any[]>([]);
  let membersLoading = $state(false);
  let membersError = $state('');
  let memberBusy = $state('');
  let memberModal = $state(false);
  let memberEdit = $state<any>(null);
  let memberSaving = $state(false);
  let memberError = $state('');
  let memberLevel = $state('L3');
  let memberRole = $state('应用开发者');
  let memberStatus = $state('启用');
  let memberScope = $state('');
  async function loadMembers() {
    membersLoading = true; membersError = '';
    try { const res = await apiJson<any>('/sys/members?pageSize=200'); members = listOf<any>(res.data); }
    catch (e: any) { membersError = e?.message || '组织成员加载失败'; }
    finally { membersLoading = false; }
  }
  $effect(() => { if (activeTab === 0 && canSysRead($role)) loadMembers(); });
  function openMember(m: any) {
    if (!canSysWrite($role)) { toast('当前角色仅只读运营视图或仅可审批，成员权限配置需平台管理员权限', 'warning'); return; }
    memberEdit = m; memberLevel = m.usageLevel || 'L3'; memberRole = m.role || '应用开发者'; memberStatus = m.status || '启用';
    memberScope = (m.modelScope || []).join(', '); memberError = ''; memberModal = true;
  }
  async function saveMember() {
    if (!memberEdit) return;
    memberSaving = true; memberError = '';
    try {
      await apiJson<any>(`/sys/members/${encodeURIComponent(memberEdit.id)}`, 'PATCH', {
        role: memberRole, usageLevel: memberLevel, status: memberStatus,
        modelScope: memberScope.split(/[,，]/).map((s) => s.trim()).filter(Boolean),
      });
      toast('成员权限已更新并留痕');
      memberModal = false;
      loadMembers(); loadAudits();
    } catch (e: any) { memberError = errText(e); }
    finally { memberSaving = false; }
  }
  async function quickToggleMember(m: any) {
    if (!canSysWrite($role)) { toast('当前角色无账号风控操作权限', 'warning'); return; }
    memberBusy = m.id;
    try {
      const target = m.status === '启用' ? '停用' : '启用';
      await apiJson<any>(`/sys/members/${encodeURIComponent(m.id)}`, 'PATCH', { status: target, role: m.role, usageLevel: m.usageLevel, modelScope: m.modelScope || [] });
      toast(target === '停用' ? '账号已风控封禁（停用），登录与调用将受限' : '账号已恢复启用');
      loadMembers(); loadAudits();
    } catch (e: any) { toast(errText(e), 'error'); }
    finally { memberBusy = ''; }
  }

  // orgs
  let orgs = $state<any[]>([]);
  let orgsLoading = $state(false);
  let orgsError = $state('');
  let orgModal = $state(false);
  let orgSaving = $state(false);
  let orgError = $state('');
  let orgForm = $state<any>({ name: '', parentId: 'org-hq', type: '子企业', adminUser: '当前用户', quotaModels: 4, quotaTokens: 1000000 });
  async function loadOrgs() {
    orgsLoading = true; orgsError = '';
    try { const res = await apiJson<any>('/sys/orgs?pageSize=200'); orgs = listOf<any>(res.data); }
    catch (e: any) { orgsError = e?.message || '组织树加载失败'; }
    finally { orgsLoading = false; }
  }
  $effect(() => { if (activeTab === 1 && canSysRead($role)) { loadOrgs(); loadMembers(); loadApprovals(); } });
  function orgKids(parentId: any) { return orgs.filter((o) => (o.parentId || null) === (parentId || null)); }
  let flatOrgs = $derived.by(() => {
    const out: any[] = [];
    const walk = (parentId: any, depth: number) => {
      for (const o of orgKids(parentId)) { out.push({ ...o, depth }); walk(o.id, depth + 1); }
    };
    const roots = orgs.filter((o) => !o.parentId);
    if (roots.length) roots.forEach((r) => { out.push({ ...r, depth: 0 }); walk(r.id, 1); });
    else out.push(...orgs.map((o) => ({ ...o, depth: 0 })));
    return out;
  });
  function openOrgCreate() {
    if (!canSysWrite($role)) { toast('创建组织需平台管理员权限', 'warning'); return; }
    const defaultParent = orgs.find((o) => o.id === 'org-agri')?.id || orgs.find((o) => o.parentId)?.id || orgs[0]?.id || 'org-hq';
    orgForm = { name: '', parentId: defaultParent, type: '子企业', adminUser: '当前管理员', quotaModels: 4, quotaTokens: 1000000 };
    orgError = ''; orgModal = true;
  }
  async function submitOrg() {
    orgError = '';
    if (!orgForm.name.trim()) { orgError = '请填写组织名称'; return; }
    if (!orgForm.parentId) { orgError = '请选择上级组织'; return; }
    if (!orgForm.adminUser.trim()) { orgError = '请填写组织管理员'; return; }
    orgSaving = true;
    try {
      await apiJson<any>('/sys/orgs', 'POST', {
        name: orgForm.name.trim(), parentId: orgForm.parentId, type: orgForm.type,
        adminUser: orgForm.adminUser.trim(), quotaModels: Number(orgForm.quotaModels), quotaTokens: Number(orgForm.quotaTokens),
      });
      toast('组织已创建并分配权限');
      orgModal = false;
      loadOrgs(); loadAudits();
    } catch (e: any) { orgError = errText(e); }
    finally { orgSaving = false; }
  }

  // approvals
  let approvals = $state<any[]>([]);
  let approvalsLoading = $state(false);
  let approvalsError = $state('');
  let approvalStatus = $state('');
  let approvalAction = $state<{ open: boolean; row: any; decision: string; comment: string; loading: boolean; error: string }>({ open: false, row: null, decision: 'approve', comment: '', loading: false, error: '' });
  let createApprovalOpen = $state(false);
  let createApprovalSaving = $state(false);
  let createApprovalError = $state('');
  let createApprovalForm = $state<any>({ orgId: 'org-pilot-a', scope: '', reason: '', expectedAt: '' });
  async function loadApprovals() {
    approvalsLoading = true; approvalsError = '';
    try {
      const qs = new URLSearchParams(); qs.set('pageSize', '100'); if (approvalStatus) qs.set('status', approvalStatus);
      const res = await apiJson<any>(`/sys/approvals?${qs.toString()}`);
      approvals = listOf<any>(res.data);
    } catch (e: any) { approvalsError = e?.message || '审批列表加载失败'; }
    finally { approvalsLoading = false; }
  }
  $effect(() => { if (activeTab === 1 && canSysRead($role)) loadApprovals(); });
  function openApproval(row: any, decision: string) {
    if (!canDecideApproval($role)) { toast('当前角色无审批权限', 'warning'); return; }
    approvalAction = { open: true, row, decision, comment: '', loading: false, error: '' };
  }
  async function submitApproval() {
    if (!approvalAction.row) return;
    if (approvalAction.decision === 'reject' && !approvalAction.comment.trim()) { approvalAction = { ...approvalAction, error: '驳回必须填写原因' }; return; }
    approvalAction = { ...approvalAction, loading: true, error: '' };
    try {
      await apiJson<any>(`/sys/approvals/${encodeURIComponent(approvalAction.row.id)}/decide`, 'POST', { decision: approvalAction.decision, comment: approvalAction.comment.trim() });
      toast(approvalAction.decision === 'approve' ? '审批已通过，权限即时生效并通知申请人' : '审批已驳回并留痕');
      approvalAction = { open: false, row: null, decision: 'approve', comment: '', loading: false, error: '' };
      loadApprovals(); loadAudits();
    } catch (e: any) { approvalAction = { ...approvalAction, loading: false, error: errText(e) }; }
  }
  function openCreateApproval() {
    createApprovalForm = { orgId: orgs.find((o) => o.parentId)?.id || 'org-pilot-a', scope: '', reason: '', expectedAt: '' };
    createApprovalError = ''; createApprovalOpen = true;
  }
  async function submitCreateApproval() {
    if (!createApprovalForm.scope.trim()) { createApprovalError = '请填写申请权限范围'; return; }
    if (!createApprovalForm.reason.trim()) { createApprovalError = '请填写申请原因'; return; }
    createApprovalSaving = true; createApprovalError = '';
    try {
      await apiJson<any>('/sys/approvals', 'POST', {
        orgId: createApprovalForm.orgId, scope: createApprovalForm.scope.trim(), reason: createApprovalForm.reason.trim(),
        expectedAt: createApprovalForm.expectedAt || undefined,
      });
      toast('权限申请已提交，等待审批');
      createApprovalOpen = false;
      loadApprovals();
    } catch (e: any) { createApprovalError = errText(e); }
    finally { createApprovalSaving = false; }
  }
  let pendingApprovals = $derived(approvals.filter((a) => a.status === '待审批'));

  // role guard
  let roleDesc = $derived(ROLE_OPTIONS.find((r) => r.code === $role)?.desc || '');
  let roleLevel = $derived(ROLE_OPTIONS.find((r) => r.code === $role)?.level || 1);
  let visibleMenus = $derived.by(() => {
    const out: string[] = [];
    for (const n of navForRole($role)) {
      if (n.children) n.children.forEach((c) => out.push(`${n.label} › ${c.label}`));
      else out.push(n.label);
    }
    return out;
  });
  let orgName = (id: string) => orgs.find((o) => o.id === id)?.name || id || '-';

  const AUDIT_MODULES = ['', '运营管控', '供应商管理', '全局路由', '密钥管理', '权限管理', '请求审计', 'MCP', '模型管理'];
</script>

<div class="tabs">
  {#each TABS as t, i}
    <button class="tab {activeTab === i ? 'active' : ''}" type="button" onclick={() => (activeTab = i)}>{t}</button>
  {/each}
</div>

{#if !canSysRead($role)}
  <div class="card"><EmptyState title="无权限访问系统管理" desc="系统管理仅对平台管理员与运营人员可见，请切换角色或返回平台首页。" actionLabel="返回平台首页" onaction={() => navigate('/')} /></div>
{:else if activeTab === 0}
  <div class="card">
    <div class="card-head"><div><div class="card-title">角色卡片 · 即时切换视角</div><div class="card-sub">点击角色卡片切换当前角色，菜单可见范围、按钮只读/可操作、数据范围同步生效；当前角色：{$role === 'platform_admin' ? '平台管理员' : $role === 'ops' ? '运营人员' : $role === 'developer' ? '应用开发者' : '访客'}</div></div></div>
    {#if rolesLoading}
      <LoadingState text="正在加载角色清单…" />
    {:else if rolesError}
      <ErrorState message={rolesError} onretry={loadRoles} />
    {:else}
      <div class="grid g4 tight" style="margin-bottom:0">
        {#each roleCards as r}
          <button class="feature-card role-card {r.code === $role ? 'selected' : ''}" type="button" data-testid="role-card"
                  aria-pressed={r.code === $role} onclick={() => switchRole(r.code)}
                  style="{r.code === $role ? 'border-color:var(--color-primary-600);box-shadow:0 0 0 2px rgba(22,93,255,.12);' : ''}">
            <div class="row between"><span class="feature-icon">{$role === r.code ? '✓' : '◈'}</span><span class="tag {r.code === $role ? 'blue' : ''}">L{r.level}</span></div>
            <h4>{r.label}</h4>
            <p>{r.desc}</p>
            {#if r.code === $role}<span class="tag blue">当前角色</span>{/if}
          </button>
        {/each}
      </div>
    {/if}
  </div>

  <div class="card">
    <div class="card-head"><div><div class="card-title">角色权限矩阵</div><div class="card-sub">四角色五级权限（none / read / operate / operate_ops / manage）；当前列高亮</div></div><button class="btn sm" type="button" onclick={loadRoles} disabled={rolesLoading || permLoading}>刷新</button></div>
    {#if permLoading}
      <LoadingState text="正在加载权限矩阵…" />
    {:else if permError}
      <ErrorState message={permError} onretry={loadRoles} />
    {:else if !permRows.length}
      <EmptyState title="暂无权限矩阵数据" desc="初始化角色权限后，将在此展示四角色能力范围。" actionLabel="刷新" onaction={loadRoles} />
    {:else}
      <div class="table-wrap">
        <table class="data-table" data-testid="permission-matrix" style="min-width:860px">
          <thead><tr><th>能力范围</th>{#each permRoles as pr}<th style="{isCurrentRole(pr.key) ? 'color:var(--color-primary-600);background:var(--color-primary-100)' : ''}">{pr.label}{#if isCurrentRole(pr.key)} · 当前{/if}</th>{/each}</tr></thead>
          <tbody>
            {#each permRows as row}
              <tr>
                <td class="bold">{row.capability || row.name || '-'}</td>
                {#each permRoles as pr}
                  <td>{#if String(permValue(row, pr.key)) !== 'none'}<span class="tag {permClass(permValue(row, pr.key))}">{permLabel(permValue(row, pr.key))}</span>{:else}<span class="muted">—</span>{/if}</td>
                {/each}
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    {/if}
    <div class="alert" style="margin-top:12px">权限变更须经审批后生效，全部管控操作留痕（操作人、操作时间、操作内容）；越权访问一律拒绝并记录安全日志。运营人员仅只读运营视图与授权审批，平台管理员可执行管理操作。</div>
  </div>

  <div class="card">
    <div class="card-head"><div><div class="card-title">运营管控</div><div class="card-sub">账号风控封禁、并发等级、审批与配额、供应商纳管停用、全局路由权重与黑名单</div></div><span class="tag orange">演示数据 · 2026-12</span></div>
    <div class="grid g4 tight">
      <div class="feature-card"><span class="feature-icon">⛨</span><h4>账号风控封禁</h4><p>停用高风险账号，限制登录与调用；操作即时生效并写入审计。</p></div>
      <div class="feature-card"><span class="feature-icon">▤</span><h4>并发等级调整</h4><p>调整成员 L1–L6 用量等级，联动限流配额与资源优先级。</p></div>
      <div class="feature-card"><span class="feature-icon">¥</span><h4>大额充值审核</h4><p>演示环境不提供真实计费/支付/发票；充值类审核复用权限申请审批流与审计留痕。</p></div>
      <div class="feature-card"><span class="feature-icon">⇄</span><h4>供应商与全局路由</h4><p>供应商停用不参与路由，全局路由权重/黑名单通过路由偏好生效。</p></div>
    </div>
    <div class="btn-row" style="margin-bottom:12px">
      {#if canSysWrite($role)}<button class="btn sm" type="button" onclick={loadMembers}>刷新成员</button>{/if}
      <button class="btn sm" type="button" onclick={() => navigate('/ecology')}>前往供应商纳管</button>
      <button class="btn sm" type="button" onclick={() => navigate('/sense')}>前往全局路由策略</button>
      {#if pendingApprovals.length}<button class="btn sm" type="button" onclick={() => (activeTab = 1)}>查看待审批（{pendingApprovals.length}）</button>{/if}
    </div>
    {#if membersLoading}
      <LoadingState text="正在加载组织成员…" />
    {:else if membersError}
      <ErrorState message={membersError} onretry={loadMembers} />
    {:else if !members.length}
      <EmptyState title="暂无组织成员" desc="创建组织并添加成员后，可在此调整并发等级与账号状态。" />
    {:else}
      <div class="table-wrap"><table class="data-table" style="min-width:920px">
        <thead><tr><th>账号</th><th>所属组织</th><th>角色</th><th>模型权限</th><th>限流等级</th><th>状态</th><th>操作</th></tr></thead>
        <tbody>
          {#each members as m}
            <tr>
              <td><span class="bold">{m.displayName || m.username}</span><div class="small muted mono">{m.username}</div></td>
              <td>{orgName(m.orgId)}</td>
              <td>{m.role}</td>
              <td class="small">{(m.modelScope || []).join('、') || '-'}</td>
              <td>{m.usageLevel || '-'}</td>
              <td><StatusTag status={m.status} /></td>
              <td class="actions">
                <button class="link-btn" type="button" onclick={() => openMember(m)} disabled={!canSysWrite($role)} title={!canSysWrite($role) ? '当前角色只读' : '配置成员权限'}>配置权限</button>
                <button class="link-btn {m.status === '启用' ? 'danger' : ''}" type="button" onclick={() => quickToggleMember(m)} disabled={!canSysWrite($role) || memberBusy === m.id} title={!canSysWrite($role) ? '当前角色只读' : (m.status === '启用' ? '封禁账号' : '启用账号')}>{m.status === '启用' ? '封禁' : '启用'}</button>
              </td>
            </tr>
          {/each}
        </tbody>
      </table></div>
    {/if}
  </div>

  <div class="card">
    <div class="card-head">
      <div><div class="card-title">审计日志</div><div class="card-sub">全模块关键操作与安全日志检索；支持按模块、结果、操作人、关键词与安全标记筛选</div></div>
      <div class="row">
        <button class="btn sm" type="button" onclick={loadSecurityEvents} disabled={secLoading}>{secLoading ? '加载安全日志…' : '安全日志'}</button>
        <button class="btn sm" type="button" onclick={loadAudits} disabled={auditLoading}>检索</button>
      </div>
    </div>
    <div class="filters" style="margin-bottom:12px">
      <input class="input sm wide" type="search" placeholder="关键词（操作内容 / requestId）" aria-label="审计关键词" bind:value={auditQuery} />
      <input class="input sm" type="text" placeholder="操作人" aria-label="操作人筛选" bind:value={auditActor} />
      <div class="select-wrap"><select class="select sm" aria-label="模块筛选" bind:value={auditModule}>{#each AUDIT_MODULES as m}<option value={m}>{m || '全部模块'}</option>{/each}</select></div>
      <div class="select-wrap"><select class="select sm" aria-label="结果筛选" bind:value={auditResult}><option value="">全部结果</option><option>通过</option><option>拒绝</option><option>失败</option></select></div>
      <label class="checkbox-row"><input type="checkbox" bind:checked={auditSecurity} /> 仅安全日志</label>
    </div>
    {#if auditLoading}
      <LoadingState text="正在加载审计日志…" />
    {:else if auditError}
      <ErrorState message={auditError} requestId={auditRequestId} onretry={loadAudits} />
    {:else if !audits.length}
      <EmptyState title="暂无匹配的审计日志" desc="调整模块、结果、操作人或关键词筛选条件后重试。" actionLabel="清除筛选" onaction={() => { auditModule = ''; auditResult = ''; auditSecurity = false; auditQuery = ''; auditActor = ''; loadAudits(); }} />
    {:else}
      <div class="table-wrap">
        <table class="data-table" data-testid="audit-table" style="min-width:980px">
          <thead><tr><th>时间</th><th>操作人</th><th>角色</th><th>模块</th><th>操作内容</th><th>结果</th><th>requestId</th><th>安全</th></tr></thead>
          <tbody>
            {#each audits as a}
              <tr>
                <td class="small">{fmtDate(a.occurredAt)}</td>
                <td>{a.actor || '-'}</td>
                <td class="small">{a.role || '-'}</td>
                <td>{a.module || '-'}<div class="small muted">{a.action || ''}</div></td>
                <td>{a.content || '-'}</td>
                <td><StatusTag status={a.result} /></td>
                <td class="mono small">{a.requestId || '-'}</td>
                <td>{#if a.security}<span class="tag red">安全</span>{:else}<span class="small muted">—</span>{/if}</td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    {/if}
    {#if secError}<div class="alert err" style="margin-top:10px">{secError}</div>{/if}
    {#if securityEvents.length}
      <div class="divider"></div>
      <div class="card-title" style="font-size:15px;margin-bottom:8px">安全 / 越权日志</div>
      <div class="table-wrap"><table class="data-table compact" style="min-width:860px">
        <thead><tr><th>时间</th><th>操作人</th><th>角色</th><th>模块</th><th>操作内容</th><th>结果</th><th>requestId</th></tr></thead>
        <tbody>{#each securityEvents as e}<tr><td class="small">{fmtDate(e.occurredAt)}</td><td>{e.actor || '-'}</td><td>{e.role || '-'}</td><td>{e.module || '-'}</td><td>{e.content || e.action || '-'}</td><td><StatusTag status={e.result} /></td><td class="mono small">{e.requestId || '-'}</td></tr>{/each}</tbody>
      </table></div>
    {/if}
  </div>
{:else if activeTab === 1}
  <div class="card">
    <div class="card-head"><div><div class="card-title">当前角色权限视图</div><div class="card-sub">{$role === 'platform_admin' ? '平台管理员' : $role === 'ops' ? '运营人员' : $role === 'developer' ? '应用开发者' : '访客'} · {roleDesc}</div></div><span class="tag blue">L{roleLevel}</span></div>
    <div class="kv">
      <span class="k">可见功能菜单</span><span class="v"><b>{visibleMenus.length}</b> 项</span>
      <span class="k">可见菜单清单</span><span class="v"><span class="tag-row">{#each visibleMenus as m}<span class="tag cyan">{m}</span>{/each}</span></span>
      <span class="k">操作约束</span><span class="v">不可用功能不展示、不可达；越权访问一律拒绝并记录安全日志；AI 结果不自动写配置。</span>
    </div>
  </div>

  <div class="card">
    <div class="card-head">
      <div><div class="card-title">多层级组织架构</div><div class="card-sub">集团总部 → 核心业务板块 → 子企业；分级分权使用，配额随组织授权生效</div></div>
      <div class="row">
        <button class="btn sm" type="button" onclick={loadOrgs} disabled={orgsLoading}>刷新</button>
        <button class="btn primary" type="button" data-testid="org-create" onclick={openOrgCreate} disabled={!canSysWrite($role)} title={!canSysWrite($role) ? '当前角色只能查看组织架构' : '创建组织并分配权限'}>+ 创建组织 / 分配权限</button>
      </div>
    </div>
    {#if !canSysWrite($role)}<div class="alert warn">当前角色为运营只读视图，可查看组织、成员与审批，组织创建与成员权限配置需平台管理员权限。</div>{/if}
    {#if orgsLoading}
      <LoadingState text="正在加载组织树…" />
    {:else if orgsError}
      <ErrorState message={orgsError} onretry={loadOrgs} />
    {:else if !flatOrgs.length}
      <EmptyState title="暂无组织数据" desc="创建组织并分配模型配额与 Token 配额，形成集团总部 → 核心业务板块 → 子企业三级架构。" actionLabel={canSysWrite($role) ? '创建组织' : '刷新'} onaction={() => { if (canSysWrite($role)) openOrgCreate(); else loadOrgs(); }} />
    {:else}
      <div data-testid="org-tree">
        {#each flatOrgs as o (o.id)}
          <div class="org-node" style="margin-left:{o.depth * 22}px">
            <div class="row between">
              <div><span class="bold">{o.name}</span> <span class="tag {o.type === '集团总部' ? 'blue' : o.type === '核心业务板块' ? 'cyan' : 'green'}">{o.type}</span></div>
              <div class="small muted">管理员 {o.adminUser || '-'} · 成员 {o.members ?? '-'} · 已授权 {o.authorizedModels ?? '-'} 模型 · 配额 {o.quotaModels ?? '-'} 模型 / {fmtNum(o.quotaTokens)} Token · {o.level || '-'}</div>
            </div>
          </div>
        {/each}
      </div>
      <div class="hint">组织层级与配额为后端真实数据；创建组织后配额与权限分配即时生效并写入审计。</div>
    {/if}
  </div>

  <div class="card">
    <div class="card-head"><div><div class="card-title">组织成员管理</div><div class="card-sub">子账号、模型/供应商权限、限流等级与启停配置</div></div></div>
    {#if membersLoading}
      <LoadingState text="正在加载组织成员…" />
    {:else if membersError}
      <ErrorState message={membersError} onretry={loadMembers} />
    {:else if !members.length}
      <EmptyState title="暂无组织成员" desc="成员加入组织后，可在此配置角色、模型权限与限流等级。" />
    {:else}
      <div class="table-wrap"><table class="data-table" style="min-width:980px">
        <thead><tr><th>成员账号</th><th>所属组织</th><th>角色</th><th>模型权限</th><th>限流等级</th><th>状态</th><th>操作</th></tr></thead>
        <tbody>
          {#each members as m}
            <tr>
              <td><span class="bold">{m.displayName || m.username}</span><div class="small muted mono">{m.username}</div></td>
              <td>{orgName(m.orgId)}</td>
              <td>{m.role}</td>
              <td class="small">{(m.modelScope || []).join('、') || '-'}</td>
              <td>{m.usageLevel || '-'}</td>
              <td><StatusTag status={m.status} /></td>
              <td class="actions"><button class="link-btn" type="button" onclick={() => openMember(m)} disabled={!canSysWrite($role)} title={!canSysWrite($role) ? '当前角色只读' : '配置成员权限'}>配置权限</button></td>
            </tr>
          {/each}
        </tbody>
      </table></div>
    {/if}
  </div>

  <div class="card">
    <div class="card-head">
      <div><div class="card-title">权限申请审批与审批记录</div><div class="card-sub">通过即时生效并通知申请人；驳回必须填写原因；审批结果不可改并全程留痕</div></div>
      <div class="row">
        <div class="select-wrap"><select class="select sm" aria-label="审批状态筛选" bind:value={approvalStatus} onchange={loadApprovals}><option value="">全部状态</option><option>待审批</option><option>已通过</option><option>已驳回</option></select></div>
        <button class="btn sm" type="button" onclick={openCreateApproval}>提交权限申请</button>
        <button class="btn sm" type="button" onclick={loadApprovals} disabled={approvalsLoading}>刷新</button>
      </div>
    </div>
    {#if approvalsLoading}
      <LoadingState text="正在加载审批列表…" />
    {:else if approvalsError}
      <ErrorState message={approvalsError} onretry={loadApprovals} />
    {:else if !approvals.length}
      <EmptyState title="暂无审批记录" desc="提交权限申请后，审批人可通过或驳回（驳回必填原因），结果即时生效并留痕。" actionLabel="提交权限申请" onaction={openCreateApproval} />
    {:else}
      <div class="table-wrap" data-testid="approval-list">
        <table class="data-table" style="min-width:1000px">
          <thead><tr><th>申请单号</th><th>申请用户</th><th>所属组织</th><th>申请内容</th><th>申请原因</th><th>申请时间</th><th>状态</th><th>审批人 / 意见</th><th>操作</th></tr></thead>
          <tbody>
            {#each approvals as a}
              <tr>
                <td class="mono small">{a.id}</td>
                <td>{a.applicant}</td>
                <td>{orgName(a.orgId)}</td>
                <td>{a.scope}</td>
                <td>{a.reason}</td>
                <td class="small">{fmtDate(a.createdAt)}</td>
                <td><StatusTag status={a.status} /></td>
                <td class="small">{a.reviewer || '-'}{#if a.comment}<div class="muted">{a.comment}</div>{/if}</td>
                <td class="actions">
                  {#if a.status === '待审批' && canDecideApproval($role)}
                    <button class="link-btn" type="button" onclick={() => openApproval(a, 'approve')}>通过</button>
                    <button class="link-btn danger" type="button" onclick={() => openApproval(a, 'reject')}>驳回</button>
                  {:else}
                    <span class="small muted">{a.status === '待审批' ? '待审批' : '已办结'}</span>
                  {/if}
                </td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
      <div class="hint">配额与审批记录：审批通过即时生效并通知；驳回原因可见；历史审批记录不可修改。大额充值审核在演示环境复用本审批流，不提供真实支付或发票。</div>
    {/if}
  </div>
{/if}

<Modal open={orgModal} title="创建组织 / 分配权限" onclose={() => { if (!orgSaving) orgModal = false; }} size="sm">
  <div class="field"><label>组织名称<span class="req">*</span></label><input class="input" data-testid="org-name-input" aria-label="组织名称" placeholder="如：中试基地子企业 C" bind:value={orgForm.name} disabled={orgSaving} /></div>
  <div class="field"><label>上级组织<span class="req">*</span></label><div class="select-wrap"><select class="select" aria-label="上级组织" bind:value={orgForm.parentId} disabled={orgSaving}>
    {#each orgs as o}<option value={o.id}>{o.name}（{o.type}）</option>{/each}
    {#if !orgs.length}<option value="org-hq">集团总部</option>{/if}
  </select></div></div>
  <div class="field"><label>组织类型</label><div class="select-wrap"><select class="select" aria-label="组织类型" bind:value={orgForm.type} disabled={orgSaving}><option>子企业</option><option>核心业务板块</option><option>集团总部</option></select></div></div>
  <div class="field"><label>组织管理员<span class="req">*</span></label><input class="input" aria-label="组织管理员" bind:value={orgForm.adminUser} disabled={orgSaving} /></div>
  <div class="form-grid">
    <div class="field"><label>模型配额</label><InputNumber bind:value={orgForm.quotaModels} min={0} max={999} step={1} unit="个" label="模型配额" disabled={orgSaving} /></div>
    <div class="field"><label>Token 配额</label><InputNumber bind:value={orgForm.quotaTokens} min={0} max={10000000000} step={100000} unit="Token" label="Token 配额" disabled={orgSaving} /></div>
  </div>
  <div class="alert">创建后组织纳入三级架构并按配额授权模型/Tokens；操作写入审计日志。</div>
  {#if orgError}<div class="alert err">{orgError}</div>{/if}
  {#snippet footer()}
    <button class="btn" type="button" onclick={() => (orgModal = false)} disabled={orgSaving}>取消</button>
    <button class="btn primary" type="button" data-testid="org-submit" onclick={submitOrg} disabled={orgSaving}>{#if orgSaving}<span class="spinner"></span>{/if}创建组织</button>
  {/snippet}
</Modal>

<Modal open={memberModal} title="配置成员权限" onclose={() => { if (!memberSaving) memberModal = false; }} size="sm">
  {#if memberEdit}
    <div class="kv" style="margin-bottom:10px"><span class="k">成员账号</span><span class="v">{memberEdit.displayName || memberEdit.username}（{memberEdit.username}）</span><span class="k">所属组织</span><span class="v">{orgName(memberEdit.orgId)}</span></div>
  {/if}
  <div class="field"><label>角色</label><div class="select-wrap"><select class="select" aria-label="成员角色" bind:value={memberRole}><option>平台管理员</option><option>运营人员</option><option>应用开发者</option><option>访客</option></select></div></div>
  <div class="field"><label>限流等级</label><div class="select-wrap"><select class="select" aria-label="限流等级" bind:value={memberLevel}><option>L1</option><option>L2</option><option>L3</option><option>L4</option><option>L5</option><option>L6</option></select></div></div>
  <div class="field"><label>模型权限（逗号分隔）</label><input class="input" aria-label="模型权限" placeholder="moma-agri-72b, agri-crop-13b" bind:value={memberScope} /></div>
  <div class="field"><label>状态</label><div class="select-wrap"><select class="select" aria-label="成员状态" bind:value={memberStatus}><option>启用</option><option>停用</option></select></div></div>
  {#if memberError}<div class="alert err">{memberError}</div>{/if}
  {#snippet footer()}
    <button class="btn" type="button" onclick={() => (memberModal = false)} disabled={memberSaving}>取消</button>
    <button class="btn primary" type="button" onclick={saveMember} disabled={memberSaving}>{#if memberSaving}<span class="spinner"></span>{/if}保存权限</button>
  {/snippet}
</Modal>

<Modal open={approvalAction.open} title={approvalAction.decision === 'approve' ? '通过权限申请' : '驳回权限申请'} onclose={() => { if (!approvalAction.loading) approvalAction = { ...approvalAction, open: false }; }} size="sm">
  {#if approvalAction.row}
    <div class="kv" style="margin-bottom:10px"><span class="k">申请用户</span><span class="v">{approvalAction.row.applicant}</span><span class="k">申请内容</span><span class="v">{approvalAction.row.scope}</span><span class="k">申请原因</span><span class="v">{approvalAction.row.reason}</span></div>
  {/if}
  <div class="field"><label>审批意见{#if approvalAction.decision === 'reject'}<span class="req">*</span>{/if}</label><textarea class="textarea" rows="3" aria-label="审批意见" placeholder={approvalAction.decision === 'reject' ? '驳回必须填写原因' : '可选填写审批说明'} bind:value={approvalAction.comment}></textarea></div>
  {#if approvalAction.error}<div class="alert err">{approvalAction.error}</div>{/if}
  {#snippet footer()}
    <button class="btn" type="button" onclick={() => (approvalAction = { ...approvalAction, open: false })} disabled={approvalAction.loading}>取消</button>
    <button class="btn {approvalAction.decision === 'reject' ? 'danger' : 'primary'}" type="button" onclick={submitApproval} disabled={approvalAction.loading}>{#if approvalAction.loading}<span class="spinner"></span>{/if}{approvalAction.decision === 'approve' ? '确认通过' : '确认驳回'}</button>
  {/snippet}
</Modal>

<Modal open={createApprovalOpen} title="提交权限申请" onclose={() => { if (!createApprovalSaving) createApprovalOpen = false; }} size="sm">
  <div class="field"><label>所属组织</label><div class="select-wrap"><select class="select" aria-label="申请组织" bind:value={createApprovalForm.orgId}>{#each orgs as o}<option value={o.id}>{o.name}</option>{/each}{#if !orgs.length}<option value="org-pilot-a">中试基地子企业 A</option>{/if}</select></div></div>
  <div class="field"><label>申请权限范围<span class="req">*</span></label><input class="input" aria-label="权限范围" placeholder="如：多模态病虫害识别调用权限" bind:value={createApprovalForm.scope} /></div>
  <div class="field"><label>申请原因<span class="req">*</span></label><textarea class="textarea" rows="2" aria-label="申请原因" bind:value={createApprovalForm.reason}></textarea></div>
  <div class="field"><label>期望生效时间（可选）</label><input class="input" type="date" aria-label="期望生效时间" bind:value={createApprovalForm.expectedAt} /></div>
  {#if createApprovalError}<div class="alert err">{createApprovalError}</div>{/if}
  {#snippet footer()}
    <button class="btn" type="button" onclick={() => (createApprovalOpen = false)} disabled={createApprovalSaving}>取消</button>
    <button class="btn primary" type="button" onclick={submitCreateApproval} disabled={createApprovalSaving}>{#if createApprovalSaving}<span class="spinner"></span>{/if}提交申请</button>
  {/snippet}
</Modal>
