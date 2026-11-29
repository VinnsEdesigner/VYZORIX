export interface QueuedRequest {
  id: string;
  method: string;
  url: string;
  data?: unknown;
  params?: Record<string, unknown>;
  headers?: Record<string, string>;
  timestamp: number;
  resolve: (value: unknown) => void;
  reject: (error: Error) => void;
}

export interface ConnectivityConfig {
  enableOfflineQueue: boolean;
  maxQueueSize: number;
  maxRequestAge: number;
  reconnectDelay: number;
  enableStaleDetection: boolean;
}

export interface NetworkState {
  isOnline: boolean;
  wasOnline: boolean;
  lastChecked: number;
  /**
   * checked is false until the reachability probe has actually decided.
   *
   * `isOnline` alone cannot be trusted before that: it is seeded from `navigator.onLine`,
   * which is true behind a captive portal and false in some headless browsers. A banner
   * driven by the seed alone flashes a false "offline" on every cold load, so a consumer
   * must wait for `checked` before it claims anything.
   */
  checked: boolean;
  effectiveType?: string;
  downlink?: number;
  rtt?: number;
}

export type ConnectivityCallback = (state: NetworkState) => void;

export interface ConnectivityMonitor {
  getState(): NetworkState;
  isOnline(): boolean;
  subscribe(callback: ConnectivityCallback): () => void;
  queueRequest(request: Omit<QueuedRequest, 'id' | 'timestamp' | 'resolve' | 'reject'>): Promise<unknown>;
  getQueuedRequests(): QueuedRequest[];
  clearQueue(): void;
  flushQueue(): Promise<void>;
  getQueueSize(): number;
  checkConnectivity(): Promise<boolean>;
  /**
   * reportRequestFailed marks the connection offline after a request failed at the transport
   * level. It exists because a probe is not enough: the server can die while the page is open
   * and, without a request saying so, nothing would notice until the next poll.
   */
  reportRequestFailed(): void;
  /**
   * reportRequestSucceeded marks the connection online after a request reached the server,
   * which is the strongest evidence available — better than a probe, because it is real work
   * that completed.
   */
  reportRequestSucceeded(): void;
  /** startHeartbeat probes on an interval so an idle page still notices a lost server. */
  startHeartbeat(intervalMs?: number): () => void;
  /**
   * reset returns the monitor to a fresh state — online, empty queue — while keeping the
   * same instance, so existing subscribers stay bound. Replacing the singleton instead
   * would silently orphan every subscription, which is how the offline banner stopped
   * reacting after a client reset.
   */
  reset(): void;
}

export const DEFAULT_CONNECTIVITY_CONFIG: ConnectivityConfig = {
  enableOfflineQueue: true,
  maxQueueSize: 100,
  maxRequestAge: 5 * 60 * 1000,
  reconnectDelay: 300,
  enableStaleDetection: true,
};
