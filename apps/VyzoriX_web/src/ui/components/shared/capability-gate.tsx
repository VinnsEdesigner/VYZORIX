import { css } from '@emotion/css';
import { useNavigate } from '@tanstack/react-router';
import { Button, EmptyState, LoadingPlaceholder, Text, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { useCapabilities } from '@/hooks/_shared/use-capabilities';
import { useVyzorTranslation } from '@/hooks/i18n';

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
      <EmptyState icon="lock" message={t('permissions.accessCheckFailed', { defaultValue: 'Could not verify your access.' })}>
        <Button variant="secondary" onClick={capabilities.refetch}>
          {t('permissions.retry', { defaultValue: 'Retry' })}
        </Button>
      </EmptyState>
    );
  }

  if (!capabilities.canAny(anyOf)) {
    return (
      <EmptyState icon="lock" message={t('permissions.denied.title', { defaultValue: "You don't have access to this page" })}>
        <Text color="secondary" className={styles.body}>
          {t('permissions.denied.body', {
            defaultValue: 'Opening it needs one of: {{actions}}.',
            actions: anyOf.join(', '),
          })}
        </Text>
        <Button variant="secondary" onClick={() => void navigate({ to: '/' })}>
          {t('permissions.denied.back', { defaultValue: 'Back to home' })}
        </Button>
      </EmptyState>
    );
  }

  return <>{children}</>;
}

const getStyles = (_theme: VyzorixTheme) => ({
  body: css({ maxWidth: 560 }),
});
