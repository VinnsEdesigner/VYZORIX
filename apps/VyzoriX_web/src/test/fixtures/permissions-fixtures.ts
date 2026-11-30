export interface MemberFixture {
  id: string;
  organization_id: string;
  user_id: string;
  role: string;
  status: string;
  user_name: string;
  user_email: string;
  avatar_url?: string;
  mfa_enabled: boolean;
  last_seen?: number;
  suspended_at?: number;
}

export interface InvitationFixture {
  id: string;
  organization_id: string;
  email: string;
  role: string;
  status: string;
  invited_by: string;
  invited_at: number;
  expires_at: number;
}

export interface ActionFixture {
  action: string;
  scope: string;
  access: string;
}

export interface ActionSetFixture {
  action: string;
  members: string[];
  roles: string[];
}

export interface GrantFixture {
  action: string;
  scope: string;
}

export interface RoleDefaultsFixture {
  role: string;
  grants: GrantFixture[];
}

export interface CatalogFixture {
  roles: string[];
  actions: ActionFixture[];
  action_sets: ActionSetFixture[];
  role_defaults: RoleDefaultsFixture[];
  audit_actions: string[];
}

export interface AuditEntryFixture {
  id: string;
  created_at: number;
  actor_id: string;
  actor_email: string;
  actor_type: string;
  action: string;
  resource_type: string;
  resource_id: string;
  message: string;
  result: string;
  ip_address: string;
  old_value: string;
  new_value: string;
  metadata: Record<string, string>;
}

export const TEST_ORG_ID = 'org-a';
export const TEST_ADMIN_ID = 'user-admin';
export const TEST_OPERATOR_ID = 'user-operator';
export const TEST_VIEWER_ID = 'user-viewer';

const now = Date.now();

export function buildMember(overrides: Partial<MemberFixture> = {}): MemberFixture {
  return {
    id: 'member-operator',
    organization_id: TEST_ORG_ID,
    user_id: TEST_OPERATOR_ID,
    role: 'operator',
    status: 'active',
    user_name: 'Sam Okafor',
    user_email: 'sam@acme.io',
    mfa_enabled: true,
    last_seen: now - 2 * 60 * 60 * 1000,
    ...overrides,
  };
}

export function buildMembers(): MemberFixture[] {
  return [
    buildMember({
      id: 'member-admin',
      user_id: TEST_ADMIN_ID,
      role: 'super_admin',
      user_name: 'Oscar Porter',
      user_email: 'oscar@acme.io',
      mfa_enabled: false,
      last_seen: now - 60 * 60 * 1000,
    }),
    buildMember(),
    buildMember({
      id: 'member-viewer',
      user_id: TEST_VIEWER_ID,
      role: 'viewer',
      status: 'suspended',
      user_name: 'Dana Feld',
      user_email: 'dana@acme.io',
      mfa_enabled: false,
      suspended_at: now - 24 * 60 * 60 * 1000,
    }),
  ];
}

export function buildInvitations(): InvitationFixture[] {
  return [
    {
      id: 'invite-1',
      organization_id: TEST_ORG_ID,
      email: 'ravi@acme.io',
      role: 'operator',
      status: 'pending',
      invited_by: TEST_ADMIN_ID,
      invited_at: now - 24 * 60 * 60 * 1000,
      expires_at: now + 5 * 24 * 60 * 60 * 1000,
    },
    {
      id: 'invite-2',
      organization_id: TEST_ORG_ID,
      email: 'maya@acme.io',
      role: 'viewer',
      status: 'pending',
      invited_by: TEST_ADMIN_ID,
      invited_at: now - 48 * 60 * 60 * 1000,
      expires_at: now + 2 * 24 * 60 * 60 * 1000,
    },
  ];
}

export function buildCatalog(): CatalogFixture {
  const viewerGrants: GrantFixture[] = [
    { action: 'device.read', scope: 'devices:*' },
    { action: 'settings.read', scope: 'org:*' },
    { action: 'stats.read', scope: 'org:*' },
  ];
  const operatorGrants: GrantFixture[] = [
    ...viewerGrants,
    { action: 'device.write', scope: 'devices:*' },
    { action: 'command.execute', scope: 'devices:*' },
    { action: 'apps.write', scope: 'devices:*' },
  ];
  const adminGrants: GrantFixture[] = [
    ...operatorGrants,
    { action: 'device.delete', scope: 'devices:*' },
    { action: 'members.read', scope: 'org:*' },
    { action: 'members.write', scope: 'org:*' },
    { action: 'members.delete', scope: 'org:*' },
    { action: 'audit.read', scope: 'org:*' },
    { action: 'settings.write', scope: 'org:*' },
    { action: 'shell.execute', scope: 'devices:*' },
  ];

  return {
    roles: ['viewer', 'operator', 'admin', 'super_admin'],
    actions: [
      { action: 'device.read', scope: 'devices', access: 'read' },
      { action: 'device.write', scope: 'devices', access: 'write' },
      { action: 'device.delete', scope: 'devices', access: 'admin' },
      { action: 'command.execute', scope: 'devices', access: 'write' },
      { action: 'apps.write', scope: 'devices', access: 'write' },
      { action: 'shell.execute', scope: 'devices', access: 'admin' },
      { action: 'settings.read', scope: 'org', access: 'read' },
      { action: 'settings.write', scope: 'org', access: 'admin' },
      { action: 'stats.read', scope: 'org', access: 'read' },
      { action: 'members.read', scope: 'org', access: 'read' },
      { action: 'members.write', scope: 'org', access: 'write' },
      { action: 'members.delete', scope: 'org', access: 'admin' },
      { action: 'audit.read', scope: 'org', access: 'admin' },
    ],
    action_sets: [
      {
        action: 'device.manage',
        members: ['device.read', 'device.write', 'device.delete', 'device.assign'],
        roles: ['admin', 'super_admin'],
      },
      {
        action: 'members.manage',
        members: ['members.read', 'members.write', 'members.delete'],
        roles: ['admin', 'super_admin'],
      },
    ],
    role_defaults: [
      { role: 'viewer', grants: viewerGrants },
      { role: 'operator', grants: operatorGrants },
      { role: 'admin', grants: adminGrants },
      { role: 'super_admin', grants: adminGrants },
    ],
    audit_actions: [
      'member_invited',
      'member_joined',
      'member_removed',
      'member_reinstated',
      'member_role_changed',
      'member_suspended',
      'org_policy_changed',
      'org_preference_changed',
      'org_preference_enforcement_changed',
    ],
  };
}

export function buildAuditEntry(overrides: Partial<AuditEntryFixture> = {}): AuditEntryFixture {
  return {
    id: 'audit-1',
    created_at: now - 60 * 60 * 1000,
    actor_id: TEST_ADMIN_ID,
    actor_email: 'oscar@acme.io',
    actor_type: 'user',
    action: 'member_role_changed',
    message: 'Changed the role of sam@acme.io',
    resource_type: 'organization_member',
    resource_id: 'sam@acme.io',
    result: 'success',
    ip_address: '203.0.113.7',
    old_value: '{"role":"operator"}',
    new_value: '{"role":"admin"}',
    metadata: { target_name: 'Sam Okafor', target_user_id: TEST_OPERATOR_ID },
    ...overrides,
  };
}

export function buildAuditEntries(): AuditEntryFixture[] {
  return [
    buildAuditEntry(),
    buildAuditEntry({
      id: 'audit-2',
      created_at: now - 2 * 60 * 60 * 1000,
      action: 'member_suspended',
      message: 'Suspended dana@acme.io',
      old_value: '{"status":"active"}',
      new_value: '{"status":"suspended"}',
      resource_id: 'dana@acme.io',
      metadata: { target_name: 'Dana Feld', target_user_id: TEST_VIEWER_ID },
    }),
    buildAuditEntry({
      id: 'audit-3',
      created_at: now - 3 * 60 * 60 * 1000,
      action: 'member_invited',
      message: 'Invited ravi@acme.io',
      resource_type: 'organization_member',
      resource_id: 'ravi@acme.io',
      old_value: '',
      new_value: '{"status":"pending"}',
      metadata: { role: 'operator' },
    }),
  ];
}
