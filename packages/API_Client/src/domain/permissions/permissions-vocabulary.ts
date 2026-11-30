export const PERMISSION_ROLES = ['viewer', 'operator', 'admin', 'super_admin'] as const;
export type PermissionRole = (typeof PERMISSION_ROLES)[number];

export const PERMISSION_SCOPES = ['devices', 'org', 'updates', 'telemetry', 'diagnostics', 'inbox'] as const;
export type PermissionScope = (typeof PERMISSION_SCOPES)[number];

export const PERMISSION_ACTIONS = [
  'alert.read',
  'alert.write',
  'annotations.read',
  'annotations.write',
  'apps.read',
  'apps.write',
  'audit.read',
  'command.execute',
  'config_versions.read',
  'config_versions.write',
  'connections.read',
  'device.assign',
  'device.delete',
  'device.deploy',
  'device.read',
  'device.write',
  'diagnostics.read',
  'events.read',
  'inbox.read',
  'inbox.write',
  'keys.manage',
  'logs.read',
  'members.delete',
  'members.read',
  'members.write',
  'notifications.read',
  'notifications.write',
  'provisioning.read',
  'provisioning.write',
  'search.read',
  'service_accounts.read',
  'service_accounts.write',
  'settings.read',
  'settings.write',
  'shell.execute',
  'stats.read',
  'telemetry.read',
  'telemetry.write',
  'update.delete',
  'update.read',
  'update.write',
  'usb.attach',
] as const;
export type PermissionActionName = (typeof PERMISSION_ACTIONS)[number];

export const ACTION_SETS = [
  'apps.manage',
  'command.manage',
  'device.manage',
  'inbox.manage',
  'members.manage',
  'observability',
  'org.admin',
  'settings.manage',
  'shell.manage',
  'telemetry.manage',
  'update.manage',
  'usb.manage',
] as const;
export type PermissionActionSetName = (typeof ACTION_SETS)[number];

export const ACCESS_AUDIT_ACTIONS = [
  'member_invited',
  'member_joined',
  'member_removed',
  'member_reinstated',
  'member_role_changed',
  'member_suspended',
  'org_policy_changed',
  'org_preference_changed',
  'org_preference_enforcement_changed',
] as const;
export type AccessAuditActionName = (typeof ACCESS_AUDIT_ACTIONS)[number];

export const PERMISSION_ACTION_GROUPS = [
  'devices',
  'org',
  'telemetry',
  'diagnostics',
  'updates',
  'inbox',
] as const;

export function roleLabelKey(role: string): string {
  return `permissions.role.${role}`;
}

export function scopeLabelKey(scope: string): string {
  return `permissions.scope.${scope}`;
}

export function actionLabelKey(action: string): string {
  return `permissions.action.${action}`;
}

export function actionSetLabelKey(action: string): string {
  return `permissions.actionSet.${action}`;
}

export function auditActionLabelKey(action: string): string {
  return `permissions.audit.action.${action}`;
}

export function isAuditAction(value: string): value is AccessAuditActionName {
  return (ACCESS_AUDIT_ACTIONS as readonly string[]).includes(value);
}
