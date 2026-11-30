import { Button } from '@vyzorix/ui';
import { StatusSurface } from '@/ui/components/shared/surface-state';

/**
 * The shared "this policy could not be read" surface for the organisation
 * settings pages: an icon, a plain sentence saying what failed and what to do,
 * and a retry — instead of a bare alert with a title and nothing else.
 */
export function PolicyLoadError({
  subject,
  onRetry,
}: {
  /** What could not be read, e.g. "membership policy". */
  subject: string;
  onRetry?: () => void;
}) {
  return (
    <StatusSurface
      icon="alert-triangle"
      tone="error"
      title={`Could not read the ${subject}`}
      detail={`The ${subject} did not come back from the server. Nothing was changed. Check your connection and try again — if it keeps failing, the API logs will say why.`}
      actions={
        onRetry ? (
          <Button variant="secondary" size="sm" icon="refresh-cw" onClick={onRetry}>
            Try again
          </Button>
        ) : undefined
      }
    />
  );
}

/**
 * A setting that no longer exists — a stale bookmark or a renamed key. Distinct
 * from a load failure: retrying will not help, so the way out is the list.
 */
export function UnknownSettingSurface({ subject }: { subject: string }) {
  return (
    <StatusSurface
      icon="help-circle"
      tone="warning"
      title={`That ${subject} no longer exists`}
      detail={`This ${subject} is not part of the current policy. It may have been renamed or removed. Open the settings list to see what this organisation has now.`}
    />
  );
}
