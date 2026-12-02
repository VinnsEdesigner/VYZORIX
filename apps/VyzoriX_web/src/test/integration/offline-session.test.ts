import { describe, it, expect, beforeAll, afterAll, afterEach, beforeEach, vi } from 'vitest';
import { http, HttpResponse } from 'msw';
import { resetClientState, authContext } from '@vyzorix/api-client';
import { getAuth } from '@vyzorix/api-client';
import { getConnectivityMonitor } from '@vyzorix/api-client';
import { createVyzorMswServer } from '@/test/msw/vyzor-msw-server';

const server = createVyzorMswServer();

beforeAll(() => server.listen({ onUnhandledRequest: 'error' }));
afterEach(() => server.resetHandlers());
afterAll(() => server.close());

beforeEach(() => {
  vi.stubEnv('VITE_API_URL', '');
  vi.stubEnv('VITE_REST_WITH_CREDENTIALS', 'false');
  resetClientState();
  authContext.clear();
});

function markOffline() {
  getConnectivityMonitor().reportRequestFailed();
}

describe('offline behaviour of the session endpoints', () => {
  it('fails logout fast instead of queueing it forever', async () => {
    markOffline();
    server.use(http.post('/v1/auth/logout', () => HttpResponse.error()));

    await expect(
      Promise.race([
        getAuth().postAuthLogout().catch((error: unknown) => error),
        new Promise((resolve) => setTimeout(() => resolve('timed-out'), 2000)),
      ]),
    ).resolves.not.toBe('timed-out');
  });

  it('attempts sign-in even when the monitor still reports offline', async () => {
    markOffline();

    const result = await getAuth().postAuthLogin({
      email: 'test@vyzorix.com',
      password: 'password123',
    });

    expect(result.user_id).toBe('user-test-1');
    expect(getConnectivityMonitor().isOnline()).toBe(true);
  });

  it('still queues ordinary work while offline, so an edit is not lost', async () => {
    markOffline();
    const monitor = getConnectivityMonitor();

    void monitor.queueRequest({ method: 'POST', url: '/v1/devices/dev-1/tags', data: {} });

    expect(monitor.getQueueSize()).toBe(1);
  });
});
