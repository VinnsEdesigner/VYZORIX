import { Button, LoadingPlaceholder } from '@vyzorix/ui';
import { EmptySurface, StatusSurface } from './surface-state';
import { ApiErrorSurface } from '@/ui/components/shared/api-error-surface';

export function SourceListLoading() {
  return <LoadingPlaceholder text="Loading sources…" />;
}

export function SourceListError({ error, onRetry }: { error: unknown; onRetry: () => void }) {
  return (
    <ApiErrorSurface title="Could not load sources" error={error} onRetry={onRetry} />
  );
}

export function SourceListEmpty({ onAdd }: { onAdd?: () => void }) {
  return (
    <EmptySurface
      illustration="sources"
      title="No sources yet"
      detail="A source is a git repository whose files install applications into your device containers. Add one to stop installing apps into each container by hand."
      actions={
        onAdd ? (
          <Button variant="primary" size="sm" icon="plus" onClick={onAdd}>
            Add a source
          </Button>
        ) : undefined
      }
    />
  );
}

export function SourceListNoMatches({ onClear }: { onClear: () => void }) {
  return (
    <StatusSurface
      icon="search"
      tone="progress"
      title="No sources match that filter"
      detail="Clear the filter to see every source."
      actions={
        <Button variant="secondary" size="sm" onClick={onClear}>
          Clear filter
        </Button>
      }
    />
  );
}
