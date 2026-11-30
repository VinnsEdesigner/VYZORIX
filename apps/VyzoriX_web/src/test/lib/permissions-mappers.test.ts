import { describe, expect, it } from 'vitest';
import {
  assignableRoles,
  auditPageFromWire,
  canManageRole,
  catalogFromWire,
  isSelf,
  parseAuditValue,
} from '@vyzorix/api-client';

describe('permissions catalog mapper', () => {
  it('falls back to the fixed role ladder and empty collections', () => {
    const catalog = catalogFromWire(undefined);
    expect(catalog.roles).toEqual(['viewer', 'operator', 'admin', 'super_admin']);
    expect(catalog.actions).toEqual([]);
    expect(catalog.actionSets).toEqual([]);
    expect(catalog.roleDefaults).toEqual([]);
    expect(catalog.auditActions).toEqual([]);
  });

  it('preserves unknown action and scope values instead of dropping them', () => {
    const catalog = catalogFromWire({
      roles: ['viewer'],
      actions: [{ action: 'future.read', scope: 'future', access: 'read' }],
      action_sets: [{ action: 'future.manage', members: ['future.read'], roles: ['viewer'] }],
      role_defaults: [{ role: 'viewer', grants: [{ action: 'future.read', scope: 'future:*' }] }],
      audit_actions: ['future_event'],
    });

    expect(catalog.roles).toEqual(['viewer']);
    expect(catalog.actions[0]).toEqual({ action: 'future.read', scope: 'future', access: 'read' });
    expect(catalog.actionSets[0]?.members).toEqual(['future.read']);
    expect(catalog.roleDefaults[0]?.grants[0]).toEqual({ action: 'future.read', scope: 'future:*' });
    expect(catalog.auditActions).toEqual(['future_event']);
  });
});

describe('access audit mapper', () => {
  it('normalizes missing fields and keeps timestamps numeric', () => {
    const page = auditPageFromWire({
      entries: [
        {
          id: 'a1',
          created_at: 1_700_000_000_000,
          action: 'member_role_changed',
          result: 'success',
          metadata: { target_name: 'Sam' },
        },
      ],
      total: 1,
      page: 1,
      limit: 50,
      total_pages: 1,
    });

    expect(page.entries[0]?.actorEmail).toBe('');
    expect(page.entries[0]?.createdAt).toBe(1_700_000_000_000);
    expect(page.entries[0]?.metadata).toEqual({ target_name: 'Sam' });
    expect(page.totalPages).toBe(1);
  });

  it('parses structured values and falls back to raw text', () => {
    expect(parseAuditValue('{"role":"admin"}')).toEqual({ role: 'admin' });
    expect(parseAuditValue('plain text')).toBe('plain text');
    expect(parseAuditValue('')).toBeUndefined();
  });
});

describe('permission validators', () => {
  it('only offers roles strictly below the actor', () => {
    expect(assignableRoles('super_admin')).toEqual(['viewer', 'operator', 'admin']);
    expect(assignableRoles('admin')).toEqual(['viewer', 'operator']);
    expect(assignableRoles('operator')).toEqual(['viewer']);
    expect(assignableRoles(undefined)).toEqual([]);
  });

  it('never treats self as manageable', () => {
    expect(canManageRole('super_admin', 'admin')).toBe(true);
    expect(canManageRole('admin', 'admin')).toBe(false);
    expect(canManageRole('admin', 'super_admin')).toBe(false);
    expect(isSelf('u1', 'u1')).toBe(true);
    expect(isSelf('u1', 'u2')).toBe(false);
  });
});
