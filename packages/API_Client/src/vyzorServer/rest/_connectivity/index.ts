export type {
  QueuedRequest,
  ConnectivityConfig,
  NetworkState,
  ConnectivityCallback,
  ConnectivityMonitor,
} from './connectivity.types';

export { DEFAULT_CONNECTIVITY_CONFIG } from './connectivity.types';

export {
  createConnectivityMonitor,
  getConnectivityMonitor,
  initConnectivityMonitor,
  resetConnectivityMonitor,
} from './connectivity-monitor';
