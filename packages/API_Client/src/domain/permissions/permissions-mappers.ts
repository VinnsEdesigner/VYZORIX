import type {
  AccessAuditEntry as WireAccessAuditEntry,
  AccessAuditListResult,
  PermissionCatalogResult,
} from '../../generated/vyzorixUpdateServerAPI.schemas';
import { PERMISSION_ROLES } from './permissions-vocabulary';

export type PermissionAccess = 'read' | 'write' | 'admin' | string;

export interface PermissionAction {
  action: string;
  scope: string;
  access: PermissionAccess;
}

export interface PermissionActionSet {
  action: string;
  members: string[];
  roles: string[];
}

export interface PermissionGrant {
  action: string;
  scope: string;
}

export interface PermissionRoleDefaults {
  role: string;
  grants: PermissionGrant[];
}

export interface PermissionCatalog {
  roles: string[];
  actions: PermissionAction[];
  actionSets: PermissionActionSet[];
  roleDefaults: PermissionRoleDefaults[];
  auditActions: string[];
}

export interface AccessAuditEntry {
  id: string;
  createdAt: number;
  actorId: string;
  actorEmail: string;
  actorType: string;
  action: string;
  resourceType: string;
  resourceId: string;
  message: string;
  result: string;
  ipAddress: string;
  oldValue: string;
  newValue: string;
  metadata: Record<string, string>;
}

export interface AccessAuditPage {
  entries: AccessAuditEntry[];
  total: number;
  page: number;
  limit: number;
  totalPages: number;
}

export function catalogFromWire(wire: PermissionCatalogResult | undefined): PermissionCatalog {
  return {
    roles: wire?.roles?.length ? wire.roles : [...PERMISSION_ROLES],
    actions: (wire?.actions ?? [])
      .filter((action) => Boolean(action.action && action.scope))
      .map((action) => ({
        action: action.action as string,
        scope: action.scope as string,
        access: action.access ?? 'read',
      })),
    actionSets: (wire?.action_sets ?? [])
      .filter((set) => Boolean(set.action))
      .map((set) => ({
        action: set.action as string,
        members: set.members ?? [],
        roles: set.roles ?? [],
      })),
    roleDefaults: (wire?.role_defaults ?? [])
      .filter((defaults) => Boolean(defaults.role))
      .map((defaults) => ({
        role: defaults.role as string,
        grants: (defaults.grants ?? [])
          .filter((grant) => Boolean(grant.action && grant.scope))
          .map((grant) => ({ action: grant.action as string, scope: grant.scope as string })),
      })),
    auditActions: wire?.audit_actions ?? [],
  };
}

export function auditEntryFromWire(entry: WireAccessAuditEntry): AccessAuditEntry {
  return {
    id: entry.id ?? '',
    createdAt: entry.created_at ?? 0,
    actorId: entry.actor_id ?? '',
    actorEmail: entry.actor_email ?? '',
    actorType: entry.actor_type ?? '',
    action: entry.action ?? '',
    resourceType: entry.resource_type ?? '',
    resourceId: entry.resource_id ?? '',
    message: entry.message ?? '',
    result: entry.result ?? '',
    ipAddress: entry.ip_address ?? '',
    oldValue: entry.old_value ?? '',
    newValue: entry.new_value ?? '',
    metadata: entry.metadata ? { ...entry.metadata } : {},
  };
}

export function auditPageFromWire(wire: AccessAuditListResult | undefined): AccessAuditPage {
  return {
    entries: (wire?.entries ?? []).map(auditEntryFromWire),
    total: wire?.total ?? 0,
    page: wire?.page ?? 1,
    limit: wire?.limit ?? 50,
    totalPages: wire?.total_pages ?? 0,
  };
}

export function parseAuditValue(raw: string): unknown {
  if (!raw) return undefined;
  try {
    return JSON.parse(raw) as unknown;
  } catch {
    return raw;
  }
}

export function auditTarget(entry: AccessAuditEntry): string {
  return entry.resourceId || '—';
}

export interface AccessAuditParams {
  page?: number;
  limit?: number;
  action?: string;
  actorId?: string;
  result?: string;
  from?: number;
  to?: number;
  q?: string;
}

export interface AccessAuditWireParams {
  page?: number;
  limit?: number;
  action?: string;
  actor_id?: string;
  result?: string;
  from?: number;
  to?: number;
  q?: string;
}

export function accessAuditWireParams(params: AccessAuditParams): AccessAuditWireParams {
  return {
    page: params.page,
    limit: params.limit,
    action: params.action,
    actor_id: params.actorId,
    result: params.result,
    from: params.from,
    to: params.to,
    q: params.q,
  };
}
