import { PERMISSION_ROLES } from './permissions-vocabulary';

export const ROLE_RANK: Record<string, number> = {
  viewer: 1,
  operator: 2,
  admin: 3,
  super_admin: 4,
};

export function roleRank(role: string | null | undefined): number {
  return ROLE_RANK[role ?? ''] ?? 0;
}

export function canManageRole(actorRole: string | null | undefined, targetRole: string | null | undefined): boolean {
  return roleRank(actorRole) > roleRank(targetRole);
}

export function assignableRoles(actorRole: string | null | undefined): string[] {
  const rank = roleRank(actorRole);
  return PERMISSION_ROLES.filter((role) => role !== 'super_admin' && roleRank(role) < rank);
}

export function isSelf(actorUserId: string | null | undefined, memberUserId: string | null | undefined): boolean {
  return Boolean(actorUserId && memberUserId && actorUserId === memberUserId);
}
