import { css } from '@emotion/css';
import { useNavigate } from '@tanstack/react-router';
import { Button, LoadingPlaceholder, Text, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { useCapabilities } from '@/hooks/_shared/use-capabilities';
import { useVyzorTranslation } from '@/hooks/i18n';
import { EmptySurface } from '@/ui/components/shared/surface-state';

export interface CapabilityGateProps {
  anyOf: string[];
  children: React.ReactNode;
}

export function CapabilityGate({ anyOf, children }: CapabilityGateProps) {
  const styles = useStyles2(getStyles);
  const capabilities = useCapabilities();
  const { t } = useVyzorTranslation();
  const navigate = useNavigate();

  if (capabilities.isLoading) {
    return <LoadingPlaceholder text={t('permissions.checkingAccess', { defaultValue: 'Checking access…' })} />;
  }

  if (capabilities.isError) {
    return (
      <EmptySurface
        illustration="access"
        title={t('permissions.accessCheckFailed', { defaultValue: 'Could not verify your access.' })}
        actions={
          <Button variant="secondary" size="sm" onClick={capabilities.refetch}>
            {t('permissions.retry', { defaultValue: 'Retry' })}
          </Button>
        }
      />
    );
  }

  if (!capabilities.canAny(anyOf)) {
    return (
      <EmptySurface
        illustration="access"
        title={t('permissions.denied.title', { defaultValue: "You don't have access to this page" })}
        detail={
          <Text color="secondary" className={styles.body}>
            {t('permissions.denied.body', {
              defaultValue:
                'Your role does not include access to this page. Ask an organisation administrator if you need it.',
            })}
          </Text>
        }
        actions={
          <Button variant="secondary" size="sm" onClick={() => void navigate({ to: '/' })}>
            {t('permissions.denied.back', { defaultValue: 'Back to home' })}
          </Button>
        }
      />
    );
  }

  return <>{children}</>;
}

const getStyles = (theme: VyzorixTheme) => ({
  body: css({ maxWidth: theme.spacing(70) }),
});
