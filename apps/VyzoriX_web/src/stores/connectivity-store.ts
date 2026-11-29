import { createVyzorStore } from '@/lib/state';
import {
  getConnectivityMonitor,
  type NetworkState,
  type QueuedRequest,
} from '@vyzorix/api-client';

export interface ConnectivityStoreState extends NetworkState {
  queueSize: number;
  queuedRequests: QueuedRequest[];
  isChecking: boolean;
  isFlushing: boolean;
  checkConnectivity: () => Promise<boolean>;
  flushQueue: () => Promise<void>;
  clearQueue: () => void;
}

const monitor = getConnectivityMonitor();

export const useConnectivityStore = createVyzorStore<ConnectivityStoreState>('ConnectivityStore', (set) => {
  const sync = (state: NetworkState) => {
    const m = getConnectivityMonitor();
    set({
      isOnline: state.isOnline,
      checked: state.checked,
      wasOnline: state.wasOnline,
      lastChecked: state.lastChecked,
      effectiveType: state.effectiveType,
      downlink: state.downlink,
      rtt: state.rtt,
      queueSize: m.getQueueSize(),
      queuedRequests: m.getQueuedRequests(),
    });
  };

  monitor.subscribe(sync);

  return {
    isOnline: monitor.getState().isOnline,
    checked: monitor.getState().checked,
    wasOnline: monitor.getState().wasOnline,
    lastChecked: monitor.getState().lastChecked,
    effectiveType: monitor.getState().effectiveType,
    downlink: monitor.getState().downlink,
    rtt: monitor.getState().rtt,
    queueSize: monitor.getQueueSize(),
    queuedRequests: monitor.getQueuedRequests(),
    isChecking: false,
    isFlushing: false,
    checkConnectivity: async () => {
      set({ isChecking: true });
      try {
        return await monitor.checkConnectivity();
      } finally {
        set({ isChecking: false });
      }
    },
    flushQueue: async () => {
      set({ isFlushing: true });
      try {
        await monitor.flushQueue();
      } finally {
        set({ isFlushing: false });
      }
    },
    clearQueue: () => {
      monitor.clearQueue();
    },
  };
});
