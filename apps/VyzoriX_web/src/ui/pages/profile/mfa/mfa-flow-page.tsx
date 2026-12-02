import type { ReactNode } from 'react';
import { css } from '@emotion/css';
import { useNavigate } from '@tanstack/react-router';
import { Button, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { Page } from '@/ui/components/layout';

export interface MfaFlowPageProps {
  title: string;
  subtitle: string;
  step: number;
  totalSteps: number;
  children: ReactNode;
}

export function MfaFlowPage({ title, subtitle, step, totalSteps, children }: MfaFlowPageProps) {
  const styles = useStyles2(getStyles);
  const navigate = useNavigate();

  return (
    <Page
      title={title}
      subTitle={subtitle}
      actions={
        <Button
          variant="secondary"
          size="sm"
          onClick={() => void navigate({ to: '/profile', search: { tab: 'security' } as never })}
        >
          Back to security
        </Button>
      }
    >
      <div className={styles.wrap}>
        <div className={styles.steps} aria-label={`Step ${step} of ${totalSteps}`}>
          <span className={styles.stepLabel}>
            Step {step} of {totalSteps}
          </span>
          <span className={styles.track}>
            <span className={styles.fill} style={{ width: `${(step / totalSteps) * 100}%` }} />
          </span>
        </div>
        <section className={styles.card}>{children}</section>
      </div>
    </Page>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  wrap: css({
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(2),
    maxWidth: 720,
  }),
  steps: css({
    display: 'flex',
    alignItems: 'center',
    gap: theme.spacing(1.5),
  }),
  stepLabel: css({
    color: theme.colors.text.secondary,
    fontSize: theme.typography.sm.fontSize,
    whiteSpace: 'nowrap',
  }),
  track: css({
    flex: 1,
    height: 4,
    background: theme.colors.border.weak,
    borderRadius: theme.shape.radius.pill,
    overflow: 'hidden',
  }),
  fill: css({
    display: 'block',
    height: '100%',
    background: theme.colors.primary.main,
    borderRadius: theme.shape.radius.pill,
  }),
  card: css({
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(2),
    padding: theme.spacing(3),
    background: theme.colors.background.primary,
    border: `1px solid ${theme.colors.border.weak}`,
    borderRadius: theme.shape.radius.lg,
  }),
});
