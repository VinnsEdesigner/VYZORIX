import { useEffect, useState } from 'react';
import { Button, ConnectionBanner } from '@vyzorix/ui';
import { useConnectivity } from '@/hooks/connectivity';

const RECOVERED_VISIBLE_MS = 4000;

export function OfflineBanner() {
  const { isOnline, checked, queueSize, checkConnectivity, isChecking, flushQueue } = useConnectivity();
  const [dismissed, setDismissed] = useState(false);
  const [wasOffline, setWasOffline] = useState(false);

  useEffect(() => {
    if (!checked) return;

    if (!isOnline) {
      setWasOffline(true);
      setDismissed(false);

      return;
    }

    if (!wasOffline) return;

    void flushQueue();
    const timer = setTimeout(() => setWasOffline(false), RECOVERED_VISIBLE_MS);

    return () => clearTimeout(timer);
  }, [checked, isOnline, wasOffline, flushQueue]);

  if (dismissed || !checked) return null;

  if (!isOnline) {
    return (
      <ConnectionBanner
        tone="offline"
        title="No network — you are offline"
        detail={
          queueSize > 0
            ? `${queueSize} ${queueSize === 1 ? 'change is' : 'changes are'} waiting and will be sent when you are back online.`
            : 'Check your network connection, then retry. Nothing you have already saved is lost.'
        }
        actions={
          <Button variant="secondary" size="sm" icon="refresh-cw" onClick={() => void checkConnectivity()} loading={isChecking}>
            {isChecking ? 'Checking…' : 'Retry now'}
          </Button>
        }
        onDismiss={() => setDismissed(true)}
      />
    );
  }

  if (wasOffline) {
    return <ConnectionBanner tone="online" title="Back online" detail="Your connection was restored." />;
  }

  return null;
}
