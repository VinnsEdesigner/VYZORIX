import { describe, it, expect, beforeAll, afterAll, afterEach, beforeEach, vi } from 'vitest';
import { http, HttpResponse } from 'msw';
import { createVyzorMswServer } from '@/test/msw/vyzor-msw-server';
import { resetClientState, authContext, getCircuitBreakerState } from '@vyzorix/api-client';
import { getLogs } from '@/generated-rq/logs/logs';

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

async function callLogsExpectingFailure(): Promise<string> {
  try {
    await getLogs({ scope: 'personal' });

    return 'resolved';
  } catch (error) {
    return (error as { code?: string }).code ?? 'thrown';
  }
}

describe('circuit breaker failure classification', () => {
  it('does not open the circuit for repeated client errors (4xx)', async () => {
    server.use(
      http.get('/v1/logs', () => HttpResponse.json({ code: 'VALIDATION_FAILED', message: 'bad filter' }, { status: 400 })),
    );

    for (let i = 0; i < 6; i++) {
      const code = await callLogsExpectingFailure();
      expect(code).not.toBe('CIRCUIT_OPEN');
    }
  });

  it('does not extend an open circuit with the requests it blocks', async () => {
    // Regression: a CIRCUIT_OPEN rejection used to be recorded as another
    // failure, so blocked requests kept refreshing the window and the breaker
    // never left OPEN even after the API was healthy again.
    server.use(http.get('/v1/logs', () => HttpResponse.json({ code: 'INTERNAL', message: 'boom' }, { status: 500 })));

    let code = '';
    for (let i = 0; i < 12; i++) {
      code = await callLogsExpectingFailure();
      if (code === 'CIRCUIT_OPEN') break;
    }
    expect(code).toBe('CIRCUIT_OPEN');

    const failuresWhenOpen = getCircuitBreakerState().recentFailures;
    expect(failuresWhenOpen).toBeGreaterThan(0);

    for (let i = 0; i < 5; i++) {
      expect(await callLogsExpectingFailure()).toBe('CIRCUIT_OPEN');
    }

    expect(getCircuitBreakerState().recentFailures).toBe(failuresWhenOpen);
  });

  it('opens the circuit for repeated server errors (5xx)', async () => {
    server.use(http.get('/v1/logs', () => HttpResponse.json({ code: 'INTERNAL', message: 'boom' }, { status: 500 })));

    let sawCircuitOpen = false;
    for (let i = 0; i < 12; i++) {
      if ((await callLogsExpectingFailure()) === 'CIRCUIT_OPEN') {
        sawCircuitOpen = true;
        break;
      }
    }

    expect(sawCircuitOpen).toBe(true);
  });
});
