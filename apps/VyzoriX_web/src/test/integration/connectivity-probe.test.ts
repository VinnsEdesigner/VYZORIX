import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest';
import { createConnectivityMonitor } from '@vyzorix/api-client';

describe('connectivity probe', () => {
  const realFetch = globalThis.fetch;

  beforeEach(() => {
    vi.restoreAllMocks();
  });

  afterEach(() => {
    globalThis.fetch = realFetch;
  });

  function stubFetch(impl: (url: string, init?: RequestInit) => Promise<Response>) {
    globalThis.fetch = vi.fn((input: RequestInfo | URL, init?: RequestInit) =>
      impl(String(input), init),
    ) as unknown as typeof fetch;
  }

  it('probes /health with GET, the method the endpoint supports', async () => {
    const seen: Array<{ url: string; method?: string }> = [];
    stubFetch((url, init) => {
      seen.push({ url, method: init?.method });

      return Promise.resolve(new Response('{"status":"ok"}', { status: 200 }));
    });

    const monitor = createConnectivityMonitor();
    await monitor.checkConnectivity();

    expect(seen).toHaveLength(1);
    expect(seen[0]?.url).toContain('/health');
    expect(seen[0]?.method).toBe('GET');
  });

  it('reports online when the server answers', async () => {
    stubFetch(() => Promise.resolve(new Response('{"status":"ok"}', { status: 200 })));

    expect(await createConnectivityMonitor().checkConnectivity()).toBe(true);
  });

  it('reports online when the server answers with a client error, since the host is reachable', async () => {
    stubFetch(() => Promise.resolve(new Response('nope', { status: 404 })));

    expect(await createConnectivityMonitor().checkConnectivity()).toBe(true);
  });

  it('reports offline when the server answers 5xx', async () => {
    stubFetch(() => Promise.resolve(new Response('boom', { status: 503 })));

    expect(await createConnectivityMonitor().checkConnectivity()).toBe(false);
  });

  it('notifies subscribers and records checked when the probe confirms the seed state', async () => {
    stubFetch(() => Promise.resolve(new Response('{"status":"ok"}', { status: 200 })));

    const monitor = createConnectivityMonitor();
    const seen: Array<{ isOnline: boolean; checked: boolean }> = [];
    monitor.subscribe((s) => seen.push({ isOnline: s.isOnline, checked: s.checked }));

    await monitor.checkConnectivity();

    expect(monitor.getState().checked).toBe(true);
    expect(seen.length).toBeGreaterThanOrEqual(2);
    expect(seen[seen.length - 1]).toEqual({ isOnline: true, checked: true });
  });

  it('records a decided state when a request failure arrives while already offline', () => {
    const monitor = createConnectivityMonitor();
    const seen: boolean[] = [];
    monitor.subscribe((s) => seen.push(s.checked));

    monitor.reportRequestFailed();

    expect(monitor.getState().checked).toBe(true);
    expect(seen[seen.length - 1]).toBe(true);
  });

  it('reports offline when the probe cannot reach the server, regardless of navigator.onLine', async () => {
    stubFetch(() => Promise.reject(new TypeError('Failed to fetch')));
    Object.defineProperty(navigator, 'onLine', { configurable: true, value: true });

    const monitor = createConnectivityMonitor();
    expect(await monitor.checkConnectivity()).toBe(false);
    expect(monitor.getState().isOnline).toBe(false);
    expect(monitor.getState().checked).toBe(true);
  });

  it('reports offline when the probe times out', async () => {
    vi.useFakeTimers();
    stubFetch(
      (_url, init) =>
        new Promise((_resolve, reject) => {
          init?.signal?.addEventListener('abort', () => reject(new Error('aborted')));
        }),
    );

    try {
      const monitor = createConnectivityMonitor();
      const pending = monitor.checkConnectivity();
      await vi.advanceTimersByTimeAsync(6000);

      expect(await pending).toBe(false);
    } finally {
      vi.useRealTimers();
    }
  });
});
