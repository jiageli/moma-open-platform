import type { RoleCode } from './stores';

export const isAdmin = (r: RoleCode) => r === 'platform_admin';
export const isOps = (r: RoleCode) => r === 'platform_admin' || r === 'ops';
export const canWrite = (r: RoleCode) => r !== 'guest';
export const canTrial = (r: RoleCode) => r !== 'guest';
export const canManageModels = (r: RoleCode) => isOps(r);
export const canManageSuppliers = (r: RoleCode) => isOps(r);
export const canManageKeys = (r: RoleCode) => r !== 'guest';
export const canOperateMcp = (r: RoleCode) => r !== 'guest';
export const canOperateA2a = (r: RoleCode) => r !== 'guest';
export const canOperateInfer = (r: RoleCode) => r !== 'guest';
export const canOperateMulti = (r: RoleCode) => r !== 'guest';
export const canSysRead = (r: RoleCode) => isOps(r);
export const canSysWrite = (r: RoleCode) => isAdmin(r);
export const canDecideApproval = (r: RoleCode) => isOps(r);
export const canRegisterModel = (r: RoleCode) => isOps(r);
