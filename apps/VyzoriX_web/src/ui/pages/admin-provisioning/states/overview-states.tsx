import { Button, LoadingPlaceholder } from '@vyzorix/ui';
import { EmptySurface, StatusSurface } from './surface-state';
import { describeError } from '@/lib/error';

export function ActivityLoading() {
  return <LoadingPlaceholder text="Loading activity…" />;
}

export function ActivityError({ error, onRetry }: { error: unknown; onRetry: () => void }) {
  return (
    <StatusSurface
      icon="alert-triangle"
      tone="error"
      title="Could not load activity"
      detail={describeError(error)}
      actions={
        <Button variant="secondary" size="sm" icon="refresh-cw" onClick={onRetry}>
          Try again
        </Button>
      }
    />
  );
}

export function ActivityEmpty() {
  return (
    <EmptySurface
      illustration="activity"
      title="Nothing has happened yet"
      detail="Every credential, source, and sync is recorded here with who caused it — a person, a service account, the scheduler or a git push — so you can see who installed or changed an app."
    />
  );
}

export function OverviewLoading() {
  return <LoadingPlaceholder text="Loading provisioning status…" />;
}

export function OverviewError({ error, onRetry }: { error: unknown; onRetry: () => void }) {
  return (
    <StatusSurface
      icon="alert-triangle"
      tone="error"
      title="Could not load the overview"
      detail={describeError(error)}
      actions={
        <Button variant="secondary" size="sm" icon="refresh-cw" onClick={onRetry}>
          Try again
        </Button>
      }
    />
  );
}

export function OverviewEmpty({ onAdd }: { onAdd?: () => void }) {
  return (
    <EmptySurface
      illustration="overview"
      title="No applications installed from git yet"
      detail="Provisioning installs applications into the container on each device, from files in a git repository. Install a git provider first, so VYZORIX can read the repository that declares them."
      actions={
        onAdd ? (
          <Button variant="primary" size="sm" icon="plus" onClick={onAdd}>
            Add a provider
          </Button>
        ) : undefined
      }
    />
  );
}
