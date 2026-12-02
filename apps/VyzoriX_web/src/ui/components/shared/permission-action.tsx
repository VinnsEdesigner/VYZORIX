import type { ComponentProps, ReactNode } from 'react';
import { Button } from '@vyzorix/ui';
import { useCapabilities } from '@/hooks/_shared/use-capabilities';

export interface PermissionActionState {
  allowed: boolean;
  isLoading: boolean;
}

export function usePermissionAction(action: string, scope = 'org:*'): PermissionActionState {
  const capabilities = useCapabilities();

  return {
    allowed: capabilities.can(action, scope),
    isLoading: capabilities.isLoading,
  };
}

export interface PermissionActionProps {
  action: string;
  scope?: string;
  children: ReactNode;
  fallback?: ReactNode;
}

export function PermissionAction({ action, scope, children, fallback = null }: PermissionActionProps) {
  const { allowed, isLoading } = usePermissionAction(action, scope);

  if (isLoading) return null;
  return allowed ? <>{children}</> : <>{fallback}</>;
}

export type PermissionButtonProps = ComponentProps<typeof Button> & {
  action: string;
  scope?: string;
};

export function PermissionButton({ action, scope = 'org:*', ...props }: PermissionButtonProps) {
  const { allowed, isLoading } = usePermissionAction(action, scope);

  if (isLoading || !allowed) return null;
  return <Button {...props} />;
}
