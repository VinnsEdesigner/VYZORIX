import { Button } from '@vyzorix/ui';
import { parseApiError } from '@/lib/error';
import { StatusSurface } from '@/ui/components/shared/surface-state';
import { MfaRequiredSurface } from '@/ui/components/shared/mfa-required-surface';

export function isMfaRequiredError(error: unknown): boolean {
  return (error as { code?: string } | null)?.code === 'AUTH_MFA_REQUIRED';
}

export interface ApiErrorSurfaceProps {
  title: string;
  error: unknown;
  onRetry?: () => void;
}

interface ErrorCopy {
  title?: string;
  detail: string;
}

function copyFor(error: unknown): ErrorCopy {
  const parsed = parseApiError(error);
  const code = String(parsed.code ?? '');
  const message = parsed.message ?? '';

  if (code === 'AUTH_MFA_REQUIRED') {
    return { detail: message };
  }

  if (code === 'AUTH_SESSION_EXPIRED' || code === 'AUTH_SESSION_REVOKED' || code === 'AUTH_TOKEN_EXPIRED' || code === 'AUTH_TOKEN_INVALID') {
    return {
      title: 'Your session has ended',
      detail: 'Sign in again to continue. Nothing was changed.',
    };
  }

  if (code === 'AUTHZ_INSUFFICIENT_PERMISSIONS' || code === 'AUTHZ_SCOPE_FORBIDDEN' || code === 'AUTHZ_ORG_MEMBERSHIP_REQUIRED' || code === 'AUTHZ_ORG_OWNERSHIP_REQUIRED' || code === 'AUTHZ_DEVICE_ACCESS_DENIED') {
    return {
      title: 'Not permitted',
      detail:
        message && message !== 'insufficient permissions' && message !== 'Access denied'
          ? message
          : 'You do not have permission to do that. Ask an organisation administrator if you need access.',
    };
  }

  if (code === 'RATE_LIMIT_EXCEEDED' || parsed.statusCode === 429) {
    return {
      title: 'Too many requests',
      detail: 'Wait a moment, then try again.',
    };
  }

  if (parsed.statusCode === 0) {
    return {
      title: 'Could not reach the server',
      detail: 'Check your connection and try again.',
    };
  }

  if (message.startsWith('this capability is disabled by organisation policy')) {
    return {
      title: 'Turned off by policy',
      detail: 'This action is turned off by your organisation’s policy. Ask an administrator if it should be enabled.',
    };
  }

  if (parsed.statusCode >= 500) {
    return { detail: 'The server could not complete the request. Try again in a moment. Nothing was changed.' };
  }

  if (parsed.statusCode === 403) {
    return {
      title: 'Not permitted',
      detail: message || 'You do not have permission to do that.',
    };
  }

  return { detail: message || 'The request could not be completed.' };
}

export function ApiErrorSurface({ title, error, onRetry }: ApiErrorSurfaceProps) {
  if (isMfaRequiredError(error)) {
    return <MfaRequiredSurface />;
  }

  const copy = copyFor(error);

  return (
    <StatusSurface
      icon="alert-triangle"
      tone="error"
      title={copy.title ?? title}
      detail={copy.detail}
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
