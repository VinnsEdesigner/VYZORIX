import { http, HttpResponse } from 'msw';
import type { InstanceUser, InstanceUserListResult } from '@vyzorix/api-client';

export function buildInstanceUser(overrides: Partial<InstanceUser> = {}): InstanceUser {
  return {
    id: 'u-1',
    email: 'admin@example.test',
    name: 'Admin',
    instance_role: 'instance_admin',
    disabled: false,
    ...overrides,
  };
}

const ADMIN = buildInstanceUser({ id: 'op-dev-0001', email: 'dev@vyzorix.local', name: 'Vinns', instance_role: 'instance_admin' });
const PLAIN = buildInstanceUser({ id: 'u-plain', email: 'plain@vyzorix.local', name: 'Plain', instance_role: 'none' });

export function createInstanceHandlers() {
  return [

    http.get('/v1/instance/admins', () => {
      const body: InstanceUserListResult = { users: [ADMIN] };

      return HttpResponse.json(body);
    }),

    http.get('/v1/instance/users/lookup', ({ request }) => {
      const url = new URL(request.url);
      const email = url.searchParams.get('email') ?? '';
      const name = url.searchParams.get('name') ?? '';
      const found = [ADMIN, PLAIN].find((u) => u.email === email && u.name === name);

      if (!found) {
        return HttpResponse.json(
          { error: { code: 'RESOURCE_NOT_FOUND', message: 'no verified account matches that email and name' } },
          { status: 404 },
        );
      }

      return HttpResponse.json(found);
    }),

    http.post('/v1/instance/admins', async ({ request }) => {
      const body = (await request.json()) as { user_id?: string; role?: string };
      if (!body.user_id || !body.role) {
        return HttpResponse.json(
          { error: { code: 'VALIDATION_FAILED', message: 'user_id and role are required' } },
          { status: 400 },
        );
      }

      return HttpResponse.json({ success: true, message: 'instance authority granted' });
    }),

    http.put('/v1/instance/users/:id/instance-role', async ({ request }) => {
      const body = (await request.json()) as { role?: string };
      if (body.role !== 'instance_admin' && body.role !== 'none') {
        return HttpResponse.json(
          { error: { code: 'VALIDATION_FAILED', message: 'role must be instance_admin or none' } },
          { status: 400 },
        );
      }

      return HttpResponse.json({ success: true, message: 'instance role updated' });
    }),
  ];
}
