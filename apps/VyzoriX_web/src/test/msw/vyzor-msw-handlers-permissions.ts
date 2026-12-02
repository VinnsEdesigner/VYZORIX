import { http, HttpResponse } from 'msw';
import {
  buildAuditEntries,
  buildCatalog,
  buildInvitations,
  buildMembers,
  TEST_ADMIN_ID,
  type AuditEntryFixture,
  type InvitationFixture,
  type MemberFixture,
} from '../fixtures/permissions-fixtures';

interface ElevationFixture {
  delegable?: boolean;
  id: string;
  org_id: string;
  user_id: string;
  action: string;
  scope: string;
  granted_by: string;
  granted_at: number;
  expires_at: number;
  reason?: string;
  revoked_at?: number;
  revoked_by?: string;
}

interface Store {
  members: MemberFixture[];
  invitations: InvitationFixture[];
  audit: AuditEntryFixture[];
  elevations: ElevationFixture[];
}

let store: Store;

function seed(): Store {
  return {
    members: buildMembers(),
    invitations: buildInvitations(),
    audit: buildAuditEntries(),
    elevations: [],
  };
}

store = seed();

export function resetPermissionsStore(): void {
  store = seed();
}

function findMember(memberId: string): MemberFixture | undefined {
  return store.members.find((member) => member.id === memberId);
}

function csvCell(value: string): string {
  if (/^[=+\-@]/.test(value)) return `'${value}`;
  return `"${value.replace(/"/g, '""')}"`;
}

export function createPermissionsHandlers() {
  return [

    http.get(/me\/capabilities/, () =>
      HttpResponse.json({
        personal: [],
        instance: [],
        org: ['audit.read:org:*'],
        instance_role: 'none',
      }),
    ),

    http.get('/v1/organizations/:id/permissions/catalog', () => HttpResponse.json(buildCatalog())),

    http.get('/v1/organizations/:id/members', ({ request }) => {
      const status = new URL(request.url).searchParams.get('status');
      const members = status ? store.members.filter((member) => member.status === status) : store.members;
      return HttpResponse.json({ members });
    }),

    http.get('/v1/organizations/:id/invitations', ({ request }) => {
      const status = new URL(request.url).searchParams.get('status');
      const invitations = status ? store.invitations.filter((invite) => invite.status === status) : store.invitations;
      return HttpResponse.json({ invitations });
    }),

    http.patch('/v1/organizations/:id/members/:memberId', async ({ params, request }) => {
      const member = findMember(String(params.memberId));
      if (!member) return HttpResponse.json({ error: 'not found' }, { status: 404 });
      const body = (await request.json()) as { role?: string };
      member.role = body.role ?? member.role;
      return HttpResponse.json(member);
    }),

    http.post('/v1/organizations/:id/members/:memberId/suspend', ({ params }) => {
      const member = findMember(String(params.memberId));
      if (!member) return HttpResponse.json({ error: 'not found' }, { status: 404 });
      member.status = 'suspended';
      member.suspended_at = Date.now();
      return HttpResponse.json({ message: 'member suspended' });
    }),

    http.post('/v1/organizations/:id/members/:memberId/reinstate', ({ params }) => {
      const member = findMember(String(params.memberId));
      if (!member) return HttpResponse.json({ error: 'not found' }, { status: 404 });
      member.status = 'active';
      delete member.suspended_at;
      return HttpResponse.json({ message: 'member reinstated' });
    }),

    http.delete('/v1/organizations/:id/members/:memberId', ({ params }) => {
      store.members = store.members.filter((member) => member.id !== String(params.memberId));
      return HttpResponse.json({ message: 'member removed' });
    }),

    http.get('/v1/organizations/:id/grantable', ({ request }) => {
      const userId = new URL(request.url).searchParams.get('user_id') ?? TEST_ADMIN_ID;
      const member = store.members.find((candidate) => candidate.user_id === userId);
      const permissions: Array<{ action: string; scope: string; source: string; expires_at?: number }> = [];

      if (member && (member.role === 'admin' || member.role === 'super_admin')) {
        permissions.push({ action: 'devices.shell.write', scope: 'devices:*', source: 'role' });
        permissions.push({ action: 'members.read', scope: 'org:*', source: 'role' });
      }
      for (const elevation of store.elevations) {
        if (
          elevation.user_id === userId &&
          elevation.delegable &&
          !elevation.revoked_at &&
          elevation.expires_at > Date.now()
        ) {
          permissions.push({
            action: elevation.action,
            scope: elevation.scope,
            source: 'delegation',
            expires_at: elevation.expires_at,
          });
        }
      }

      return HttpResponse.json({ permissions });
    }),

    http.get('/v1/organizations/:id/elevations', ({ request, params }) => {
      const userId = new URL(request.url).searchParams.get('user_id');
      const elevations = store.elevations.filter(
        (elevation) => elevation.org_id === String(params.id) && (!userId || elevation.user_id === userId),
      );
      return HttpResponse.json({ elevations });
    }),

    http.post('/v1/organizations/:id/elevations', async ({ request, params }) => {
      const body = (await request.json()) as {
        user_id: string;
        action: string;
        scope: string;
        ttl_minutes: number;
        reason?: string;
        delegable?: boolean;
      };
      const now = Date.now();
      const elevation: ElevationFixture = {
        id: `elev-${store.elevations.length + 1}`,
        org_id: String(params.id),
        user_id: body.user_id,
        action: body.action,
        scope: body.scope,
        granted_by: TEST_ADMIN_ID,
        granted_at: now,
        expires_at: now + body.ttl_minutes * 60_000,
        ...(body.reason ? { reason: body.reason } : {}),
        delegable: Boolean(body.delegable),
      };
      store.elevations.push(elevation);
      return HttpResponse.json(elevation, { status: 201 });
    }),

    http.delete('/v1/organizations/:id/elevations/:elevationId', ({ params }) => {
      const elevation = store.elevations.find(
        (candidate) => candidate.id === params.elevationId && candidate.org_id === String(params.id),
      );
      if (!elevation) return new HttpResponse(null, { status: 404 });
      elevation.revoked_at = Date.now();
      elevation.revoked_by = TEST_ADMIN_ID;
      return HttpResponse.json({ success: true });
    }),

    http.post('/v1/invitations', async ({ request }) => {
      const body = (await request.json()) as { organizationId?: string; email?: string; role?: string };
      const invitation: InvitationFixture = {
        id: `invite-${store.invitations.length + 1}`,
        organization_id: body.organizationId ?? 'org-a',
        email: body.email ?? '',
        role: body.role ?? 'viewer',
        status: 'pending',
        invited_by: 'user-admin',
        invited_at: Date.now(),
        expires_at: Date.now() + 7 * 24 * 60 * 60 * 1000,
      };
      store.invitations.push(invitation);
      return HttpResponse.json(invitation, { status: 201 });
    }),

    http.delete('/v1/invitations/:id', ({ params }) => {
      store.invitations = store.invitations.filter((invite) => invite.id !== String(params.id));
      return HttpResponse.json({ message: 'invitation deleted' });
    }),

    http.get('/v1/organizations/:id/audit', ({ request }) => {
      const url = new URL(request.url);
      const action = url.searchParams.get('action');
      const result = url.searchParams.get('result');
      const actor = url.searchParams.get('actor_id');
      const search = url.searchParams.get('q')?.toLowerCase();
      const from = Number(url.searchParams.get('from') ?? 0);
      const to = Number(url.searchParams.get('to') ?? 0);
      const page = Math.max(1, Number(url.searchParams.get('page') ?? 1));
      const limit = Math.min(200, Math.max(1, Number(url.searchParams.get('limit') ?? 50)));

      const filtered = store.audit
        .filter((entry) => !action || entry.action === action)
        .filter((entry) => !result || entry.result === result)
        .filter((entry) => !actor || entry.actor_id === actor)
        .filter((entry) => !search || entry.actor_email.toLowerCase().includes(search) || entry.resource_id.toLowerCase().includes(search))
        .filter((entry) => !from || entry.created_at >= from)
        .filter((entry) => !to || entry.created_at <= to)
        .sort((a, b) => b.created_at - a.created_at);

      const start = (page - 1) * limit;
      const entries = filtered.slice(start, start + limit);
      return HttpResponse.json({
        entries,
        total: filtered.length,
        page,
        limit,
        total_pages: Math.ceil(filtered.length / limit),
      });
    }),

    http.get('/v1/organizations/:id/audit/export', () => {
      const header = 'when,actor_email,actor_id,actor_type,action,message,resource_type,resource_id,result,ip_address,old_value,new_value,metadata_json';
      const rows = store.audit.map((entry) =>
        [
          new Date(entry.created_at).toISOString(),
          entry.actor_email,
          entry.actor_id,
          entry.actor_type,
          entry.action,
          entry.message,
          entry.resource_type,
          entry.resource_id,
          entry.result,
          entry.ip_address,
          entry.old_value,
          entry.new_value,
          JSON.stringify(entry.metadata),
        ].map(csvCell).join(','),
      );
      return HttpResponse.text([header, ...rows].join('\n'), {
        headers: { 'Content-Type': 'text/csv; charset=utf-8' },
      });
    }),
  ];
}
