import { css } from '@emotion/css';
import { Link } from '@tanstack/react-router';
import {
  Icon,
  InfoBox,
  LoadingPlaceholder,
  Text,
  useStyles2,
  type VyzorixTheme,
} from '@vyzorix/ui';
import { useCapabilities } from '@/hooks/_shared/use-capabilities';
import { CAPABILITY_UI, useOrgPolicy, type CapabilitySchedule } from '@/hooks/organization';
import { PolicyLoadError } from './policy-surfaces';

export function describeSchedule(schedule: CapabilitySchedule | undefined): string {
  if (!schedule) return 'Allowed';

  if (schedule.mode === 'forever') return 'Switched off';

  const first = schedule.windows[0];
  if (!first) return 'Switched off at set times';
  const days =
    first.days.length === 7
      ? 'Every day'
      : `${first.days.length} day${first.days.length === 1 ? '' : 's'}`;

  return `Off ${days.toLowerCase()}, ${formatMinutes(first.startMinute)}–${formatMinutes(first.endMinute)}`;
}

function formatMinutes(minutes: number): string {
  const h = Math.floor(minutes / 60);
  const m = minutes % 60;

  return `${String(h).padStart(2, '0')}:${String(m).padStart(2, '0')}`;
}

function getStyles(theme: VyzorixTheme) {
  return {
    panel: css({
      display: 'flex',
      flexDirection: 'column',
      gap: theme.spacing(1),
      padding: theme.spacing(2.5),
      background: theme.colors.background.primary,
      borderRadius: theme.shape.radius.lg,
    }),
    panelTitle: css({
      margin: 0,
      fontSize: theme.typography.h6.fontSize,
      fontWeight: theme.typography.fontWeightMedium,
    }),
    rows: css({ display: 'flex', flexDirection: 'column' }),
    row: css({
      display: 'flex',
      alignItems: 'center',
      gap: theme.spacing(1.5),
      padding: theme.spacing(1.75, 1.5),
      borderRadius: theme.shape.radius.default,
      textDecoration: 'none',
      color: 'inherit',
      '&:hover': { background: theme.colors.action.hover },
      '&:focus-visible': { outline: `2px solid ${theme.colors.primary.main}`, outlineOffset: -2 },
    }),
    info: css({
      display: 'flex',
      flexDirection: 'column',
      gap: theme.spacing(0.25),
      flex: 1,
      minWidth: 0,
    }),
    summary: css({ color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
    status: css({
      flexShrink: 0,
      color: theme.colors.text.secondary,
      fontSize: theme.typography.sm.fontSize,
      whiteSpace: 'nowrap',
    }),
    off: css({ color: theme.colors.error.text }),
    chevron: css({ flexShrink: 0, color: theme.colors.text.disabled, display: 'inline-flex' }),
  };
}

export function CapabilityPolicyTab() {
  const styles = useStyles2(getStyles);
  const { disabledCapabilities, schedules, isLoading, isError, error, refetch } = useOrgPolicy();
  const { can, isLoading: capsLoading } = useCapabilities();

  const canWrite = can('settings.write', 'org:*');
  const readOnly = !capsLoading && !canWrite;

  const scheduleFor = (action: string): CapabilitySchedule | undefined => {
    if (schedules[action]) return schedules[action];
    if (disabledCapabilities.includes(action)) return { mode: 'forever', windows: [] };

    return undefined;
  };

  if (isLoading) return <LoadingPlaceholder text="Loading the organisation policy…" />;
  if (isError) return <PolicyLoadError subject="organisation policy" error={error} onRetry={() => void refetch()} />;

  return (
    <>
      {readOnly ? (
        <InfoBox title="Read only">
          You can see which capabilities this organisation switches off, and when.
        </InfoBox>
      ) : null}

      <section className={styles.panel}>
        <h3 className={styles.panelTitle}>Capabilities</h3>
        <div className={styles.rows}>
          {CAPABILITY_UI.map((capability) => {
            const schedule = scheduleFor(capability.action);
            const off = schedule !== undefined;

            return (
              <Link
                key={capability.action}
                to="/settings/capabilities/$slug"
                params={{ slug: capability.slug }}
                className={styles.row}
              >
                <span className={styles.info}>
                  <Text weight="medium">{capability.title}</Text>
                  <span className={styles.summary}>{capability.summary}</span>
                </span>
                <span className={css(styles.status, off && styles.off)}>
                  {describeSchedule(schedule)}
                </span>
                <span className={styles.chevron}>
                  <Icon name="chevron-right" size="lg" />
                </span>
              </Link>
            );
          })}
        </div>
      </section>
    </>
  );
}