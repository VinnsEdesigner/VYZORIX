import { Button, LoadingPlaceholder } from '@vyzorix/ui';
import { EmptySurface } from './surface-state';
import { ApiErrorSurface } from '@/ui/components/shared/api-error-surface';

export function ResourceListLoading() {
  return <LoadingPlaceholder text="Loading resources…" />;
}

export function ResourceListError({ error, onRetry }: { error: unknown; onRetry: () => void }) {
  return (
    <ApiErrorSurface title="Could not load resources" error={error} onRetry={onRetry} />
  );
}

export function ResourceListEmpty() {
  return (
    <EmptySurface
      illustration="resources"
      title="This source owns nothing yet"
      detail="Run a sync and every device file the repository declares becomes a resource here — the record of which applications this source installed into which container."
    />
  );
}

export function ResourceListNoMatches({ onClear }: { onClear: () => void }) {

  return (
    <EmptySurface
      illustration="resources"
      title="No resources match that filter"
      detail="This source has resources, but none of that kind. Clear the filter to see them all."
      actions={
        <Button variant="secondary" size="sm" onClick={onClear}>
          Clear filter
        </Button>
      }
    />
  );
}
