<script lang="ts">
  import { onMount } from 'svelte';
  import { role, route, mobileNavOpen, metaInfo, ROLE_OPTIONS, roleLabel, toast, type RoleCode } from './lib/stores';
  import { navigate, initRouter } from './lib/router';
  import { NAV, ROUTES, findRoute, navForRole, roleCanAccess, normalizePath } from './lib/routes';
  import { apiFetch } from './lib/api';
  import ToastHost from './components/ToastHost.svelte';
  import HomePage from './pages/HomePage.svelte';
  import EcologyPage from './pages/EcologyPage.svelte';
  import McpAccessPage from './pages/McpAccessPage.svelte';
  import McpServicePage from './pages/McpServicePage.svelte';
  import McpGovernPage from './pages/McpGovernPage.svelte';
  import A2aPage from './pages/A2aPage.svelte';
  import SensePage from './pages/SensePage.svelte';
  import InferPage from './pages/InferPage.svelte';
  import UniInferPage from './pages/UniInferPage.svelte';
  import ApiAuthPage from './pages/ApiAuthPage.svelte';
  import MultiModelPage from './pages/MultiModelPage.svelte';
  import SysMgmtPage from './pages/SysMgmtPage.svelte';

  const PAGE_MAP: Record<string, any> = {
    home: HomePage, ecology: EcologyPage, 'mcp-access': McpAccessPage, 'mcp-service': McpServicePage,
    'mcp-govern': McpGovernPage, a2a: A2aPage, sense: SensePage, infer: InferPage, 'uni-infer': UniInferPage,
    'api-auth': ApiAuthPage, 'multi-model': MultiModelPage, sysmgmt: SysMgmtPage,
  };

  let navQuery = $state('');
  let sidebarOpen = $state(false);

  let meta = $derived(findRoute($route.path));
  let PageComponent = $derived(PAGE_MAP[meta.page] || HomePage);
  let currentRoleLabel = $derived(roleLabel($role));
  let roleInitial = $derived(currentRoleLabel.slice(0, 1));
  let visibleNav = $derived(navForRole($role));
  let activePath = $derived($route.path);
  let aiConfigured = $derived($metaInfo?.ai?.configured ?? null);

  let filteredNav = $derived.by(() => {
    const q = navQuery.trim().toLowerCase();
    if (!q) return visibleNav;
    const filter = (nodes: any[]): any[] => nodes.map((n) => {
      if (n.children) {
        const kids = filter(n.children);
        if (kids.length) return { ...n, children: kids };
        return n.label.toLowerCase().includes(q) ? n : null;
      }
      return n.label.toLowerCase().includes(q) || n.id.toLowerCase().includes(q) ? n : null;
    }).filter(Boolean);
    return filter(visibleNav);
  });

  let breadcrumb = $derived.by(() => {
    const out: { label: string; path?: string }[] = [{ label: '平台首页', path: '/' }];
    if ($route.path === '/') return out;
    const moduleNode = NAV.find((n) => n.path === meta.module || n.id === meta.module || (n.children || []).some((c) => c.id === meta.module));
    if (moduleNode && moduleNode.label !== '平台首页') {
      out.push({ label: moduleNode.label, path: moduleNode.children ? undefined : moduleNode.path });
    }
    if (meta.title && meta.title !== '平台首页' && meta.title !== moduleNode?.label) {
      out.push({ label: meta.title });
    } else if (meta.title === moduleNode?.label) {
      out[out.length - 1] = { label: meta.title };
    }
    return out;
  });

  function onRoleChange(e: Event) {
    const next = (e.currentTarget as HTMLSelectElement).value as RoleCode;
    role.set(next);
    sidebarOpen = false;
    toast(`已切换为${roleLabel(next)}，菜单与数据范围已同步`, 'info');
    if (!roleCanAccess(next, meta.module)) {
      navigate('/');
    }
  }

  function go(path: string) {
    sidebarOpen = false;
    navigate(path);
  }

  function isNavActive(node: any): boolean {
    if (node.path === activePath) return true;
    if (node.children) return node.children.some((c: any) => isNavActive(c));
    return false;
  }

  onMount(() => {
    const cleanup = initRouter();
    if (!ROUTES[normalizePath(location.pathname)]) navigate('/');
    apiFetch('/meta').then((r) => metaInfo.set(r.data)).catch(() => {});
    return cleanup;
  });

  $effect(() => {
    if (!roleCanAccess($role, meta.module)) navigate('/');
  });
</script>

<div class="app-shell">
  <header class="app-header" data-testid="app-header">
    <button class="icon-btn mobile-menu" type="button" data-testid="mobile-menu" aria-label="打开模块菜单" onclick={() => (sidebarOpen = !sidebarOpen)}>☰</button>
    <button class="brand" type="button" style="border:0;background:transparent;padding:0" onclick={() => go('/')} aria-label="返回平台首页">
      <img class="brand-logo" src="/moma/logo.svg" alt="MoMA" />
      <span class="brand-text">
        <span class="brand-title" style="display:block">MoMA 开放平台</span>
        <span class="brand-subtitle" style="display:block">多模型与智能体聚合及服务引擎</span>
      </span>
    </button>
    <div class="header-spacer"></div>
    <div class="header-right">
      <span class="header-chip boundary"><i class="dot"></i>演示数据 · 2026-12</span>
      <span class="header-chip" title="平台内真实模型推理服务状态">
        <i class="dot {aiConfigured === false ? 'warn' : ''}"></i>
        {#if aiConfigured === false}模型状态：降级{:else if aiConfigured === true}模型状态：已配置{:else}模型状态：检测中{/if}
      </span>
      <select class="header-select" data-testid="role-select" aria-label="切换角色" value={$role} onchange={onRoleChange}>
        {#each ROLE_OPTIONS as r}
          <option value={r.code}>{r.label}</option>
        {/each}
      </select>
      <span class="avatar" aria-label="当前用户">{roleInitial}</span>
    </div>
  </header>

  <div class="shell-body">
    <div class="sidebar-mask {sidebarOpen ? 'show' : ''}" role="presentation" onclick={() => (sidebarOpen = false)}></div>
    <aside class="app-sidebar {sidebarOpen ? 'open' : ''}" data-testid="app-sidebar" aria-label="模块树">
      <input class="input sm sidebar-search" type="search" placeholder="搜索模块节点" aria-label="搜索模块节点" bind:value={navQuery} />
      {#each filteredNav as node (node.id)}
        {#if node.children}
          <div class="nav-group-label"><span aria-hidden="true">{node.icon}</span>{node.label}</div>
          {#each node.children as child (child.id)}
            <button class="nav-item nav-child {activePath === child.path ? 'active' : ''}" type="button"
                    data-testid={child.testid} aria-current={activePath === child.path ? 'page' : undefined}
                    onclick={() => go(child.path)}>
              <span class="nav-ic" aria-hidden="true">{child.icon}</span>{child.label}
            </button>
          {/each}
        {:else}
          <button class="nav-item {activePath === node.path ? 'active' : ''}" type="button"
                  data-testid={node.testid} aria-current={activePath === node.path ? 'page' : undefined}
                  onclick={() => go(node.path)}>
            <span class="nav-ic" aria-hidden="true">{node.icon}</span>{node.label}
          </button>
        {/if}
      {/each}
      {#if !filteredNav.length}
        <div class="empty-state" style="padding:18px 8px">未找到匹配模块</div>
      {/if}
      <div class="side-footer">
        <div>MoMA 开放平台 V1</div>
        <div>当前角色：{$role === 'platform_admin' ? '平台管理员' : $role === 'ops' ? '运营人员' : $role === 'developer' ? '应用开发者' : '访客'}</div>
        <div>演示数据 · 2026-12</div>
      </div>
    </aside>

    <main class="app-main" id="main">
      <div class="content-scroll" data-scroll-y>
        {#if $route.path !== '/'}
          <nav class="crumb" aria-label="面包屑">
            {#each breadcrumb as b, i}
              {#if i > 0}<span aria-hidden="true">/</span>{/if}
              {#if b.path && i < breadcrumb.length - 1}
                <button type="button" onclick={() => go(b.path!)}>{b.label}</button>
              {:else}
                <span class={i === breadcrumb.length - 1 ? 'current' : ''}>{b.label}</span>
              {/if}
            {/each}
          </nav>
        {/if}
        <div class="page-head">
          <h1 class="page-title" data-testid="page-title">{meta.title}</h1>
          <p class="page-desc">{meta.desc}</p>
        </div>
        {#key $route.path}
          <PageComponent meta={meta} initialTab={meta.tab ?? 0} />
        {/key}
      </div>
      <footer class="app-footer" data-testid="app-footer">
        <span>演示数据 · 2026-12 · 真实模型推理 · 需人工复核</span>
        <span>模型在线试用 / 意图路由 / 模型探测：真实调用 DeepSeek-V4.1-Flash 服务 · 外部 MCP/A2A 端点仅登记演示 · 不提供真实计费支付发票</span>
      </footer>
    </main>
  </div>
  <ToastHost />
</div>
