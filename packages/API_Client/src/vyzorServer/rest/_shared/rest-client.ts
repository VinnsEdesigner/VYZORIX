import axios, { type AxiosInstance, type AxiosRequestConfig, type AxiosResponse, type InternalAxiosRequestConfig } from 'axios';
import { getRESTConfig, type RESTConfig } from '../../config';
import { parseApiError, type RateLimitInfo } from '../../auth/api-error';
import { getConnectivityMonitor, resetConnectivityMonitor } from '../_connectivity';
import { getRequestQueue, resetRequestQueue } from './request-queue';
import { signHttpRequestBrowser } from '../../crypto/browser-sign';

export { type RESTConfig } from '../../config';
export { parseApiError } from '../../auth/api-error';
export type { ApiError } from '../../auth/api-error';
export type { RateLimitInfo } from '../../auth/api-error';

export { initConnectivityMonitor, getConnectivityMonitor } from '../_connectivity';
export { getRequestQueue, resetRequestQueue } from './request-queue';

type RateLimitCallback = (info: RateLimitInfo) => void;

const CIRCUIT_BREAKER_CONFIG = {
  failureThreshold: 5,
  successThreshold: 2,
  windowMs: 30000,
  timeout: 60000,
  halfOpenMaxAttempts: 3,
};

enum CircuitState {
  CLOSED = 'CLOSED',
  OPEN = 'OPEN',
  HALF_OPEN = 'HALF_OPEN',
}

interface FailureEvent {
  timestamp: number;
}

interface CircuitBreaker {
  state: CircuitState;
  failures: FailureEvent[];
  successes: number;
  halfOpenAttempts: number;
  lastFailureTime: number;
  nextAttempt: number;
  cachedException: Error | null;
}

interface ClientState {
  organizationId: string | null;
  authToken: string | null;
  csrfToken: string | null;
  refreshToken: string | null;
  signingKey: string | null;
  rateLimitListeners: Set<RateLimitCallback>;
  isRefreshing: boolean;
  refreshSubscribers: ((token: string | null) => void)[];
  circuitBreaker: CircuitBreaker;
  axiosInstance: AxiosInstance | null;
}

const clientState: ClientState = {
  organizationId: null,
  authToken: null,
  csrfToken: null,
  refreshToken: null,
  signingKey: null,
  rateLimitListeners: new Set<RateLimitCallback>(),
  isRefreshing: false,
  refreshSubscribers: [],
  circuitBreaker: {
    state: CircuitState.CLOSED,
    failures: [],
    successes: 0,
    halfOpenAttempts: 0,
    lastFailureTime: 0,
    nextAttempt: 0,
    cachedException: null,
  },
  axiosInstance: null,
};

export function setOrganizationContext(orgId: string | null): void {

  resetRequestQueue();
  clientState.organizationId = orgId;
}

export function getOrganizationContext(): string | null {
  return clientState.organizationId;
}

export function setAuthToken(token: string | null): void {
  clientState.authToken = token;
}

export function getAuthToken(): string | null {
  return clientState.authToken;
}

export function setCSRFToken(token: string | null): void {
  clientState.csrfToken = token;
}

export function getCSRFToken(): string | null {
  return clientState.csrfToken;
}

export function setRefreshToken(token: string | null): void {
  clientState.refreshToken = token;
}

export function getRefreshToken(): string | null {
  return clientState.refreshToken;
}

export function setSigningKey(key: string | null): void {
  clientState.signingKey = key;
}

export function getSigningKey(): string | null {
  return clientState.signingKey;
}

export function clearAuthContext(): void {
  clientState.authToken = null;
  clientState.refreshToken = null;
  clientState.csrfToken = null;
  clientState.signingKey = null;
}

export async function fetchAndSetCSRFToken(): Promise<string> {
  const response = await axios.get<{ csrf_token: string }>(
    `${getRESTConfig().baseURL}/v1/auth/csrf-token`,
    { withCredentials: true }
  );
  const token = response.data.csrf_token;
  setCSRFToken(token);
  return token;
}

export function onRateLimitChange(callback: RateLimitCallback): () => void {
  clientState.rateLimitListeners.add(callback);
  return () => clientState.rateLimitListeners.delete(callback);
}

function notifyRateLimit(info: RateLimitInfo): void {
  clientState.rateLimitListeners.forEach((cb) => cb(info));
}

async function handleTokenRefresh(): Promise<boolean> {
  if (!clientState.refreshToken) {
    return false;
  }

  if (clientState.isRefreshing) {
    return new Promise((resolve) => {
      clientState.refreshSubscribers.push((token) => {
        resolve(token !== null);
      });
    });
  }

  clientState.isRefreshing = true;

  try {
    const response = await axios.post(`${getRESTConfig().baseURL}/v1/auth/refresh`, {
      refresh_token: clientState.refreshToken,
    });

    const { access_token: newAccessToken, refresh_token: newRefreshToken } = response.data;
    if (newAccessToken) {
      setAuthToken(newAccessToken);
      if (newRefreshToken) {
        setRefreshToken(newRefreshToken);
      }
      clientState.refreshSubscribers.forEach((cb) => cb(newAccessToken));
      clientState.refreshSubscribers = [];
      return true;
    }
    return false;
  } catch {
    clientState.refreshSubscribers.forEach((cb) => cb(null));
    clientState.refreshSubscribers = [];
    return false;
  } finally {
    clientState.isRefreshing = false;
  }
}

const RETRY_CONFIG = {
  maxRetries: 3,
  baseDelay: 1000,
  maxDelay: 10000,
  retryableStatuses: [502, 503, 504],
};

function getRecentFailures(): FailureEvent[] {
  const now = Date.now();
  const cutoff = now - CIRCUIT_BREAKER_CONFIG.windowMs;
  clientState.circuitBreaker.failures = clientState.circuitBreaker.failures.filter((f) => f.timestamp > cutoff);
  return clientState.circuitBreaker.failures;
}

/**
 * isServerFailure reports whether a response is evidence the server is unhealthy.
 *
 * The breaker exists to stop hammering a server that is failing. A 5xx or a transport
 * failure is that evidence; a 4xx is the server working correctly and rejecting a bad
 * request, so it must not count.
 */
function isServerFailure(status: number): boolean {
  return status === 0 || status >= 500;
}

function shouldRetry(error: unknown): boolean {
  if (axios.isAxiosError(error)) {
    const status = error.response?.status ?? 0;
    if (RETRY_CONFIG.retryableStatuses.includes(status)) {
      return true;
    }
    if (error.code === 'ECONNRESET' || error.code === 'ETIMEDOUT' || error.code === 'NETWORK_ERROR') {
      return true;
    }
  }
  if (!axios.isAxiosError(error) && error instanceof Error) {
    if (error.message.includes('Network Error') || error.message.includes('timeout')) {
      return true;
    }
  }
  return false;
}

function calculateBackoff(retryCount: number): number {
  const exponentialDelay = RETRY_CONFIG.baseDelay * Math.pow(2, retryCount);
  const jitter = (Math.random() * 0.4 - 0.2) * exponentialDelay;
  return Math.min(Math.max(exponentialDelay + jitter, RETRY_CONFIG.baseDelay), RETRY_CONFIG.maxDelay);
}

function generateUUIDv4(): string {
  return 'xxxxxxxx-xxxx-4xxx-yxxx-xxxxxxxxxxxx'.replace(/[xy]/g, (c) => {
    const r = (Math.random() * 16) | 0;
    const v = c === 'x' ? r : (r & 0x3) | 0x8;
    return v.toString(16);
  });
}

const AUTH_ENDPOINT_PATTERNS = [
  '/v1/auth/login',
  '/v1/auth/refresh',
  '/v1/auth/csrf-token',
  '/v1/auth/register',
  '/v1/auth/mfa',
];

function isAuthEndpoint(url: string | undefined): boolean {
  if (!url) return false;
  return AUTH_ENDPOINT_PATTERNS.some((p) => url.includes(p));
}

function extractRequestPath(url: string | undefined, baseURL: string | undefined): string {
  if (!url) return '/';

  if (url.startsWith('http://') || url.startsWith('https://')) {
    try {
      const parsed = new URL(url);
      return parsed.pathname + parsed.search;
    } catch {
      return url;
    }
  }

  if (baseURL) {
    try {
      const resolved = new URL(url, baseURL);
      return resolved.pathname + resolved.search;
    } catch {

    }
  }

  return url;
}

function serializeBody(data: unknown): string {
  if (data === undefined || data === null) {
    return '';
  }
  if (typeof data === 'string') {
    return data;
  }
  if (data instanceof ArrayBuffer) {
    return new TextDecoder().decode(data);
  }
  if (typeof ArrayBuffer !== 'undefined' && data instanceof ArrayBuffer) {
    return new TextDecoder().decode(data);
  }
  try {
    return JSON.stringify(data);
  } catch {
    return String(data);
  }
}

function recordSuccess(): void {
  clientState.circuitBreaker.lastFailureTime = 0;
  clientState.circuitBreaker.cachedException = null;

  if (clientState.circuitBreaker.state === CircuitState.HALF_OPEN) {
    clientState.circuitBreaker.successes++;

    if (clientState.circuitBreaker.successes >= CIRCUIT_BREAKER_CONFIG.successThreshold) {
      console.log('[CircuitBreaker] Recovery successful, closing circuit');
      clientState.circuitBreaker.state = CircuitState.CLOSED;
      clientState.circuitBreaker.failures = [];
      clientState.circuitBreaker.successes = 0;
      clientState.circuitBreaker.halfOpenAttempts = 0;
      clientState.circuitBreaker.cachedException = null;
    }
  } else if (clientState.circuitBreaker.state === CircuitState.CLOSED) {
    clientState.circuitBreaker.failures = [];
  }
}

function recordFailure(error: Error): void {
  clientState.circuitBreaker.lastFailureTime = Date.now();
  clientState.circuitBreaker.failures.push({ timestamp: Date.now() });
  clientState.circuitBreaker.cachedException = error;

  const recentFailures = getRecentFailures();

  if (clientState.circuitBreaker.state === CircuitState.HALF_OPEN) {
    clientState.circuitBreaker.halfOpenAttempts++;

    if (clientState.circuitBreaker.halfOpenAttempts >= CIRCUIT_BREAKER_CONFIG.halfOpenMaxAttempts) {
      console.log('[CircuitBreaker] Half-open test failed, reopening circuit');
      clientState.circuitBreaker.state = CircuitState.OPEN;
      clientState.circuitBreaker.nextAttempt = Date.now() + CIRCUIT_BREAKER_CONFIG.timeout;
      clientState.circuitBreaker.halfOpenAttempts = 0;
      clientState.circuitBreaker.successes = 0;
    }
  } else if (clientState.circuitBreaker.state === CircuitState.CLOSED) {
    if (recentFailures.length >= CIRCUIT_BREAKER_CONFIG.failureThreshold) {
      console.log(`[CircuitBreaker] ${recentFailures.length} failures in ${CIRCUIT_BREAKER_CONFIG.windowMs}ms window, opening circuit`);
      clientState.circuitBreaker.state = CircuitState.OPEN;
      clientState.circuitBreaker.nextAttempt = Date.now() + CIRCUIT_BREAKER_CONFIG.timeout;
    }
  }
}

function canAttempt(): boolean {
  if (clientState.circuitBreaker.state === CircuitState.CLOSED) {
    return true;
  }

  if (clientState.circuitBreaker.state === CircuitState.HALF_OPEN) {
    return clientState.circuitBreaker.halfOpenAttempts < CIRCUIT_BREAKER_CONFIG.halfOpenMaxAttempts;
  }

  if (clientState.circuitBreaker.state === CircuitState.OPEN) {
    if (Date.now() >= clientState.circuitBreaker.nextAttempt) {
      console.log('[CircuitBreaker] Timeout elapsed, entering half-open state');
      clientState.circuitBreaker.state = CircuitState.HALF_OPEN;
      clientState.circuitBreaker.halfOpenAttempts = 0;
      clientState.circuitBreaker.successes = 0;
      return true;
    }
    return false;
  }

  return true;
}

function getCircuitBreakerError(): Error {
  if (clientState.circuitBreaker.cachedException) {
    const err = new Error(`Circuit OPEN: ${clientState.circuitBreaker.cachedException.message}`) as Error & { code: string; originalError?: Error };
    err.code = 'CIRCUIT_OPEN';
    err.originalError = clientState.circuitBreaker.cachedException;
    return err;
  }
  const err = new Error('Circuit breaker is OPEN - request blocked') as Error & { code: string };
  err.code = 'CIRCUIT_OPEN';
  return err;
}

function createAxiosInstance(config: RESTConfig): AxiosInstance {
  const instance = axios.create({
    baseURL: config.baseURL,
    timeout: config.timeout,
    withCredentials: config.withCredentials,
    headers: {
      'Content-Type': 'application/json',
    },
  });

  instance.interceptors.request.use(
    async (config: InternalAxiosRequestConfig) => {
      if (!canAttempt()) {
        throw getCircuitBreakerError();
      }

      if (clientState.organizationId) {
        config.headers.set('X-Organization-ID', clientState.organizationId);
      }

      if (clientState.authToken) {
        config.headers.set('Authorization', `Bearer ${clientState.authToken}`);
      }

      const requestMethod = config.method?.toUpperCase();
      const requestPath = extractRequestPath(config.url, config.baseURL);
      if (
        !clientState.csrfToken &&
        requestMethod &&
        ['POST', 'PUT', 'PATCH', 'DELETE'].includes(requestMethod) &&
        requestPath.startsWith('/v1/auth/')
      ) {
        await fetchAndSetCSRFToken();
      }

      if (clientState.csrfToken) {
        config.headers.set('X-CSRF-Token', clientState.csrfToken);
      }

      const method = config.method?.toUpperCase();
      if (method && ['POST', 'PUT', 'PATCH', 'DELETE'].includes(method)) {
        const retryConfig = config as InternalAxiosRequestConfig & { __idempotencyKey?: string };
        if (!retryConfig.__idempotencyKey) {
          retryConfig.__idempotencyKey = generateUUIDv4();
        }
        config.headers.set('X-Idempotency-Key', retryConfig.__idempotencyKey);
      }

      if (clientState.signingKey && !isAuthEndpoint(config.url)) {
        const signMethod = (config.method || 'GET').toUpperCase();
        const signPath = extractRequestPath(config.url, config.baseURL);
        const bodyStr = serializeBody(config.data);
        const signHeaders = await signHttpRequestBrowser(
          signMethod,
          signPath,
          bodyStr,
          clientState.signingKey,
        );
        config.headers.set('X-Vyzorix-Timestamp', signHeaders['X-Vyzorix-Timestamp']);
        config.headers.set('X-Vyzorix-Nonce', signHeaders['X-Vyzorix-Nonce']);
        config.headers.set('X-Vyzorix-Signature', signHeaders['X-Vyzorix-Signature']);
      }

      console.debug(`[REST] ${method} ${config.url}`);
      return config;
    },
    (error) => {
      console.error('[REST] Request error:', error);
      return Promise.reject(error);
    }
  );

  instance.interceptors.response.use(
    (response: AxiosResponse) => {
      recordSuccess();
      // A completed response is the strongest evidence the server is reachable, so it also
      // clears an offline state the moment any real request succeeds.
      getConnectivityMonitor().reportRequestSucceeded();

      const rateLimit = response.headers['x-rate-limit'];
      if (rateLimit) {
        const rateLimitInfo: RateLimitInfo = {
          limit: parseInt(response.headers['x-ratelimit-limit'] as string) || 0,
          remaining: parseInt(response.headers['x-ratelimit-remaining'] as string) || 0,
          resetAt: parseInt(response.headers['x-ratelimit-reset'] as string) || 0,
          retryAfter: parseInt(response.headers['retry-after'] as string) || 0,
        };
        notifyRateLimit(rateLimitInfo);
      }
      return response;
    },
    async (error) => {
      // A rejection raised by the request interceptor (the breaker is already
      // open) is not new evidence that the server is unhealthy. Counting it
      // would let every blocked request add another failure, so the breaker
      // could never leave OPEN and the UI would show "Circuit OPEN" for ever
      // even after the API recovered.
      if ((error as { code?: string })?.code === 'CIRCUIT_OPEN') {
        throw error;
      }

      // A cancelled request is the app's own doing (an unmounted screen, a query
      // cache clear, a sign-out). It says nothing about the network, and treating
      // it as a transport failure made the login page report "offline" right
      // after the user signed out.
      if (axios.isCancel(error) || (error as { code?: string })?.code === 'ERR_CANCELED') {
        throw error;
      }

      if (!axios.isAxiosError(error) || !error.config) {
        const parsedError = parseApiError(error);
        recordFailure(parsedError);
        console.error('[REST] Unexpected error:', error);
        throw parsedError;
      }

      const status = error.response?.status ?? 0;
      const retryCount = (error.config as { __retryCount?: number }).__retryCount ?? 0;

      // status 0 means no HTTP response at all: the request never reached the server. That
      // is the one error that means "offline". Any real status, even a 500, proves the server
      // is reachable, so it must not raise the offline banner.
      const monitor = getConnectivityMonitor();
      if (status === 0) {
        monitor.reportRequestFailed();
      } else {
        monitor.reportRequestSucceeded();
      }

      if (status === 401 && !error.config.headers?.['X-Retry']) {
        const refreshed = await handleTokenRefresh();
        if (refreshed) {
          error.config.headers['X-Retry'] = 'true';
          const response = await instance.request(error.config);
          return response;
        }
      }

      if (shouldRetry(error) && retryCount < RETRY_CONFIG.maxRetries) {
        const delay = calculateBackoff(retryCount);
        console.warn(`[REST] Retry ${retryCount + 1}/${RETRY_CONFIG.maxRetries} after ${Math.round(delay)}ms (status ${status})`);

        (error.config as { __retryCount?: number }).__retryCount = retryCount + 1;

        await new Promise((resolve) => setTimeout(resolve, delay));

        try {
          const response = await instance.request(error.config);
          recordSuccess();
          return response;
        } catch (retryError) {
          if ((retryError as { code?: string })?.code === 'CIRCUIT_OPEN') {
            throw retryError;
          }
          const parsed = parseApiError(retryError);
          recordFailure(parsed);
          throw retryError;
        }
      }

      const apiError = parseApiError(error);
      // A client error is not a signal that the server is down. Counting a 4xx (a bad
      // filter, a validation failure, a missing record) toward the breaker would let five
      // such responses in a row take every other request offline for a minute, which is
      // exactly what made a filtered Logs query look like an outage.
      if (isServerFailure(status)) {
        recordFailure(apiError);
      }

      if (!canAttempt()) {
        throw getCircuitBreakerError();
      }

      console.error(`[REST] Error ${status}:`, apiError.message);
      throw apiError;
    }
  );

  return instance;
}

function getAxios(): AxiosInstance {
  if (!clientState.axiosInstance) {
    clientState.axiosInstance = createAxiosInstance(getRESTConfig());
  }
  return clientState.axiosInstance;
}

/**
 * mustNotQueue reports whether a request has to be attempted now even while offline.
 *
 * Queueing is right for ordinary work: it is replayed when the connection returns and the
 * person's edit is not lost. It is wrong for the session endpoints. A queued `POST /auth/logout`
 * never settles, so sign-out hangs and the session is never cleared; a queued login or token
 * refresh never settles either, so the app sits on a spinner instead of saying it cannot reach
 * the server. These must fail fast, and the caller decides what to show.
 */
function mustNotQueue(url: string): boolean {
  return url.startsWith('/auth/') || url.startsWith('/v1/auth/');
}

export const restClient = {
  async get<T>(url: string, config?: AxiosRequestConfig): Promise<T> {
    if (!canAttempt()) {
      throw getCircuitBreakerError();
    }
    const monitor = getConnectivityMonitor();
    if (!monitor.isOnline()) {
      console.warn(`[REST] Offline GET: ${url}`);
    }

    return getRequestQueue().execute(
      'GET',
      url,
      config?.params,
      async () => {
        const response = await getAxios().get<T>(url, config);
        return response.data;
      },
      clientState.organizationId ?? undefined,
      config?.signal ?? undefined,
    );
  },

  async post<T>(url: string, data?: unknown, config?: AxiosRequestConfig): Promise<T> {
    if (!canAttempt()) {
      throw getCircuitBreakerError();
    }

    const monitor = getConnectivityMonitor();
    // Session endpoints are always attempted. The monitor's flag can lag behind
    // recovery (it only probes on a heartbeat), and a stale "offline" must never
    // stop a sign-in once the network is back.
    if (!monitor.isOnline() && !mustNotQueue(url)) {
      console.warn(`[REST] Offline POST: ${url} - queueing`);
      return monitor.queueRequest({
        method: 'POST',
        url,
        data,
        params: config?.params as Record<string, unknown>,
        headers: config?.headers as Record<string, string>,
      }) as Promise<T>;
    }

    return getRequestQueue().execute(
      'POST',
      url,
      data,
      async () => {
        const result = await getAxios().post<T>(url, data, config);
        return result.data as T;
      },
      clientState.organizationId ?? undefined,
      config?.signal ?? undefined,
    );
  },

  async put<T>(url: string, data?: unknown, config?: AxiosRequestConfig): Promise<T> {
    if (!canAttempt()) {
      throw getCircuitBreakerError();
    }

    const monitor = getConnectivityMonitor();
    if (!monitor.isOnline() && !mustNotQueue(url)) {
      console.warn(`[REST] Offline PUT: ${url} - queueing`);
      return monitor.queueRequest({
        method: 'PUT',
        url,
        data,
        params: config?.params as Record<string, unknown>,
        headers: config?.headers as Record<string, string>,
      }) as Promise<T>;
    }

    return getRequestQueue().execute(
      'PUT',
      url,
      data,
      async () => {
        const result = await getAxios().put<T>(url, data, config);
        return result.data as T;
      },
      clientState.organizationId ?? undefined,
      config?.signal ?? undefined,
    );
  },

  async patch<T>(url: string, data?: unknown, config?: AxiosRequestConfig): Promise<T> {
    if (!canAttempt()) {
      throw getCircuitBreakerError();
    }

    const monitor = getConnectivityMonitor();
    if (!monitor.isOnline() && !mustNotQueue(url)) {
      console.warn(`[REST] Offline PATCH: ${url} - queueing`);
      return monitor.queueRequest({
        method: 'PATCH',
        url,
        data,
        params: config?.params as Record<string, unknown>,
        headers: config?.headers as Record<string, string>,
      }) as Promise<T>;
    }

    return getRequestQueue().execute(
      'PATCH',
      url,
      data,
      async () => {
        const result = await getAxios().patch<T>(url, data, config);
        return result.data as T;
      },
      clientState.organizationId ?? undefined,
      config?.signal ?? undefined,
    );
  },

  async delete<T>(url: string, config?: AxiosRequestConfig): Promise<T> {
    if (!canAttempt()) {
      throw getCircuitBreakerError();
    }

    const monitor = getConnectivityMonitor();
    if (!monitor.isOnline() && !mustNotQueue(url)) {
      console.warn(`[REST] Offline DELETE: ${url} - queueing`);
      return monitor.queueRequest({
        method: 'DELETE',
        url,
        params: config?.params as Record<string, unknown>,
        headers: config?.headers as Record<string, string>,
      }) as Promise<T>;
    }

    return getRequestQueue().execute(
      'DELETE',
      url,
      config?.data,
      async () => {
        const result = await getAxios().delete<T>(url, config);
        return result.data as T;
      },
      clientState.organizationId ?? undefined,
      config?.signal ?? undefined,
    );
  },
};

export { axios };

export function getCircuitBreakerState(): { state: CircuitState; recentFailures: number; cachedException?: string } {
  return {
    state: clientState.circuitBreaker.state,
    recentFailures: getRecentFailures().length,
    cachedException: clientState.circuitBreaker.cachedException?.message,
  };
}

export function resetCircuitBreaker(): void {
  clientState.circuitBreaker.state = CircuitState.CLOSED;
  clientState.circuitBreaker.failures = [];
  clientState.circuitBreaker.successes = 0;
  clientState.circuitBreaker.halfOpenAttempts = 0;
  clientState.circuitBreaker.lastFailureTime = 0;
  clientState.circuitBreaker.nextAttempt = 0;
  clientState.circuitBreaker.cachedException = null;
  console.log('[CircuitBreaker] Manually reset');
}

export function getInFlightRequestCount(): number {
  return getRequestQueue().getInFlightCount();
}

export function clearInFlightRequests(): void {
  getRequestQueue().clear();
  console.log('[REST] Cleared all in-flight requests');
}

export function resetClientState(): void {
  clientState.organizationId = null;
  clientState.authToken = null;
  clientState.csrfToken = null;
  clientState.refreshToken = null;
  clientState.signingKey = null;
  clientState.rateLimitListeners.clear();
  clientState.isRefreshing = false;
  clientState.refreshSubscribers = [];
  clientState.circuitBreaker.state = CircuitState.CLOSED;
  clientState.circuitBreaker.failures = [];
  clientState.circuitBreaker.successes = 0;
  clientState.circuitBreaker.halfOpenAttempts = 0;
  clientState.circuitBreaker.lastFailureTime = 0;
  clientState.circuitBreaker.nextAttempt = 0;
  clientState.circuitBreaker.cachedException = null;
  clientState.axiosInstance = null;
  resetRequestQueue();
  // Connectivity is part of the client's state, not a separate concern: a stale offline flag
  // would make the next request queue instead of sending, so it resets with everything else.
  resetConnectivityMonitor();
}
