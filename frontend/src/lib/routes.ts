import type { RoleCode } from './stores';

export interface NavNode {
  id: string;
  path: string;
  label: string;
  icon: string;
  testid?: string;
  group?: string;
  children?: NavNode[];
}

export const NAV: NavNode[] = [
  { id: 'home', path: '/', label: '平台首页', icon: '⌂', testid: 'nav-home' },
  {
    id: 'eng', path: '/ecology', label: '行业应用引擎工具链', icon: '◈',
    children: [
      { id: 'ecology', path: '/ecology', label: '生态汇聚', icon: '◈', testid: 'nav-ecology' },
      { id: 'mcp-access', path: '/mcp-access', label: 'MCP资源与工具接入', icon: '✦', testid: 'nav-mcp-access' },
      { id: 'mcp-service', path: '/mcp-service', label: 'MCP服务构建与部署', icon: '⬡', testid: 'nav-mcp-service' },
      { id: 'mcp-govern', path: '/mcp-govern', label: 'MCP运行监控与治理', icon: '⛨', testid: 'nav-mcp-govern' },
      { id: 'a2a', path: '/a2a', label: 'A2A协议与协同机制', icon: '❖', testid: 'nav-a2a' },
      { id: 'sense', path: '/sense', label: '模型实时感知', icon: '⌖', testid: 'nav-sense' },
    ],
  },
  {
    id: 'infer', path: '/infer', label: '推理服务标准工具链', icon: '⬡',
    children: [
      { id: 'infer', path: '/infer', label: '工具链总览', icon: '▤', testid: 'nav-infer' },
      { id: 'uni-infer', path: '/uni-infer', label: '统一推理服务', icon: '⌘', testid: 'nav-uni-infer' },
      { id: 'api-auth', path: '/api-auth', label: 'API鉴权与调用', icon: '⚿', testid: 'nav-api-auth' },
      { id: 'multi-model', path: '/multi-model', label: '调用多模型与服务集成', icon: '⇄', testid: 'nav-multi-model' },
    ],
  },
  { id: 'sysmgmt', path: '/sysmgmt', label: '系统管理', icon: '⛨', testid: 'nav-sysmgmt' },
];

export interface RouteMeta {
  path: string;
  page: string;
  module: string;
  title: string;
  desc: string;
  tab?: number;
}

export const ROUTES: Record<string, RouteMeta> = {
  '/': { path: '/', page: 'home', module: 'home', title: '平台首页', desc: '多模型与智能体聚合及服务引擎 · 统一纳管、智能路由、协议协同、全栈可观测' },
  '/ecology': { path: '/ecology', page: 'ecology', module: 'ecology', tab: 3, title: '生态汇聚', desc: '汇聚大模型、小模型等核心能力资源，以标准能力单元纳入统一治理体系，构建结构清晰、质量优良、安全可控的模型资源池' },
  '/mcp-access': { path: '/mcp-access', page: 'mcp-access', module: 'mcp-access', title: 'MCP资源与工具接入', desc: '统一接入 MCP 工具与模型/智能体/工具三类协议化资源，动态调配计算、存储、网络基础资源，规范协议握手、能力发现与会话调用' },
  '/mcp-service': { path: '/mcp-service', page: 'mcp-service', module: 'mcp-service', title: 'MCP服务构建与部署', desc: '预设农业场景服务模板与定制能力，支持一键/批量部署与初始化，以及水平垂直扩展和版本平滑升级' },
  '/mcp-govern': { path: '/mcp-govern', page: 'mcp-govern', module: 'mcp-govern', title: 'MCP运行监控与治理', desc: '覆盖服务监控日志告警、安全认证与授权、请求处理与负载均衡、数据格式转换与适配，保障多智能体可信高效协同' },
  '/a2a': { path: '/a2a', page: 'a2a', module: 'a2a', title: 'A2A协议与协同机制', desc: '规范智能体间能力发现、任务管理与协作通信，并通过统一封装与协议互操作形成 MCP/A2A 协同增强回路' },
  '/sense': { path: '/sense', page: 'sense', module: 'sense', title: '模型实时感知', desc: '通过意图理解、实时探测与效果监控构建实时感知、动态调整、持续验证的闭环链路，实现多模型精准匹配与动态调度' },
  '/infer': { path: '/infer', page: 'infer', module: 'infer', title: '推理服务标准工具链', desc: '以统一推理服务为核心，通过标准化接口屏蔽底层模型与框架差异，提供企业级 API 鉴权、多模型集成与系统管理' },
  '/uni-infer': { path: '/uni-infer', page: 'uni-infer', module: 'uni-infer', title: '统一推理服务', desc: '定义标准化推理接口，屏蔽底层模型与框架差异，支持实时/批量推理与全模态调用' },
  '/api-auth': { path: '/api-auth', page: 'api-auth', module: 'api-auth', title: 'API鉴权与调用', desc: '动态时效令牌与三层密钥体系提供企业级安全保障，提供模型/知识助手/问答三类 API 服务与限流管控' },
  '/multi-model': { path: '/multi-model', page: 'multi-model', module: 'multi-model', title: '调用多模型与服务集成', desc: '汇聚开源、商业通用、农业专用大模型及智能化小模型，适配多推理框架与多厂商，支持智能体服务集成与业务编排' },
  '/sysmgmt': { path: '/sysmgmt', page: 'sysmgmt', module: 'sysmgmt', title: '系统管理', desc: '用户权限与运营管控、分级分权体系，形成全周期支持与闭环管控体系' },
  '/protocol': { path: '/protocol', page: 'a2a', module: 'a2a', tab: 0, title: 'MCP/A2A 协议体系', desc: '统一通信底座，MCP 规范原子能力调用、A2A 规范智能体协同，形成标准能力单元' },
  '/mcp': { path: '/mcp', page: 'mcp-access', module: 'mcp-access', tab: 0, title: 'MCP 协议', desc: '模型上下文协议作为底层通信基石，规范模型或智能体与工具、接口、数据源及小模型等原子能力的交互' },
  '/mcp-resource': { path: '/mcp-resource', page: 'mcp-access', module: 'mcp-access', tab: 2, title: 'MCP基础资源配置与管理能力', desc: '动态调配计算、存储、网络资源，为农业智能体提供底层支撑' },
  '/mcp-template': { path: '/mcp-template', page: 'mcp-service', module: 'mcp-service', tab: 0, title: '服务模板与定制能力', desc: '预设标准化服务模板与自定义参数配置，适配种植监测、水肥管理、病虫害防治、气象预警等场景' },
  '/mcp-deploy': { path: '/mcp-deploy', page: 'mcp-service', module: 'mcp-service', tab: 1, title: '服务部署与启动能力', desc: '一键式及批量服务部署、启动与初始化，加速农业智能体在田间落地' },
  '/mcp-monitor': { path: '/mcp-monitor', page: 'mcp-govern', module: 'mcp-govern', tab: 1, title: '服务监控与日志管理能力', desc: '实时性能监控、日志收集分析与分级告警，保障农业智能体稳定运行' },
  '/mcp-scale': { path: '/mcp-scale', page: 'mcp-service', module: 'mcp-service', tab: 2, title: '服务扩展与升级能力', desc: '水平/垂直扩展与版本平滑升级，灰度发布保障服务连续性' },
  '/mcp-secgroup': { path: '/mcp-secgroup', page: 'mcp-govern', module: 'mcp-govern', tab: 0, title: '安全认证、高效调度与数据适配能力', desc: '保障多智能体在可信环境中高效交互，破解数据孤岛与系统过载难题' },
  '/mcp-auth': { path: '/mcp-auth', page: 'mcp-govern', module: 'mcp-govern', tab: 2, title: '接入认证与授权能力', desc: '身份验证、细粒度授权与凭据管理，保障多智能体协同可信' },
  '/mcp-lb': { path: '/mcp-lb', page: 'mcp-govern', module: 'mcp-govern', tab: 3, title: '请求处理与负载均衡能力', desc: '解析路由、负载均衡与请求缓存，提升大规模种植场景协同效率' },
  '/mcp-adapt': { path: '/mcp-adapt', page: 'mcp-govern', module: 'mcp-govern', tab: 4, title: '数据格式转换与适配能力', desc: '多源异构数据格式转换与跨系统适配，打破农业智能体间数据壁垒' },
  '/proto-synergy': { path: '/proto-synergy', page: 'a2a', module: 'a2a', tab: 3, title: 'MCP/A2A 协议协同机制', desc: '统一通信底座之上，MCP 规范原子能力调用、A2A 规范智能体协同，统一封装为标准能力单元' },
};

export function normalizePath(pathname: string): string {
  let p = pathname || '/';
  if (p === '/moma') p = '/';
  if (p.startsWith('/moma/')) p = p.slice(5);
  else if (p.startsWith('/moma')) p = p.slice(5) || '/';
  if (!p.startsWith('/')) p = '/' + p;
  p = p.replace(/\/+$/, '') || '/';
  return p;
}

export function roleCanAccess(roleCode: RoleCode, module: string): boolean {
  if (roleCode === 'guest') return module === 'home' || module === 'ecology';
  if (roleCode === 'developer') return module !== 'sysmgmt';
  return true;
}

export function navForRole(roleCode: RoleCode): NavNode[] {
  const filterNode = (n: NavNode): NavNode | null => {
    if (n.children) {
      const kids = n.children.map(filterNode).filter(Boolean) as NavNode[];
      if (!kids.length) return null;
      return { ...n, children: kids };
    }
    return roleCanAccess(roleCode, n.id) ? n : null;
  };
  return NAV.map(filterNode).filter(Boolean) as NavNode[];
}

export function findRoute(path: string): RouteMeta {
  return ROUTES[path] || ROUTES['/'];
}

export function isKnownRoute(path: string): boolean {
  return Boolean(ROUTES[path]);
}
