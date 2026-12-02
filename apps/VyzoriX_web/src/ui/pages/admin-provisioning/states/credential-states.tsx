import { Button, LoadingPlaceholder } from '@vyzorix/ui';
import { EmptySurface } from './surface-state';
import { ApiErrorSurface } from '@/ui/components/shared/api-error-surface';

export function CredentialListLoading() {
  return <LoadingPlaceholder text="Loading credentials…" />;
}

export function CredentialListError({ error, onRetry }: { error: unknown; onRetry: () => void }) {
  return (
    <ApiErrorSurface title="Could not load credentials" error={error} onRetry={onRetry} />
  );
}

export function CredentialListEmpty({ onAdd }: { onAdd?: () => void }) {
  return (
    <EmptySurface
      illustration="credentials"
      title="No credentials yet"
      detail="A credential is the git token VYZORIX reads your sources with, to find the files that install apps. It is stored encrypted and never shown again after you save it."
      actions={
        onAdd ? (
          <Button variant="primary" size="sm" icon="plus" onClick={onAdd}>
            Add a credential
          </Button>
        ) : undefined
      }
    />
  );
}
