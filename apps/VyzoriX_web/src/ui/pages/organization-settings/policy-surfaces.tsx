import { StatusSurface } from '@/ui/components/shared/surface-state';
import { ApiErrorSurface } from '@/ui/components/shared/api-error-surface';

export function PolicyLoadError({
  subject,
  error,
  onRetry,
}: {
  subject: string;
  error?: unknown;
  onRetry?: () => void;
}) {
  return (
    <ApiErrorSurface
      title={`Could not read the ${subject}`}
      error={error ?? new Error(`The ${subject} could not be loaded.`)}
      onRetry={onRetry}
    />
  );
}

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
