import { css } from '@emotion/css';
import { useEffect, useState } from 'react';
import {
  Alert,
  Button,
  ConfirmModal,
  Field,
  InfoBox,
  Input,
  LoadingPlaceholder,
  RadioButtonGroup,
  Text,
  useStyles2,
  type VyzorixTheme,
} from '@vyzorix/ui';
import { useCapabilities } from '@/hooks/_shared/use-capabilities';
import { useUserPreferences } from '@/hooks/preferences';
import {
  capabilityByAction,
  useOrgPolicy,
  useUpdateOrgCapabilities,
  type CapabilitySchedule,
  type ScheduleWindow,
} from '@/hooks/organization';
import { notifyError, notifySuccess } from '@/stores/toast-store';
import { describeError } from '@/lib/error';
import { PolicyLoadError, UnknownSettingSurface } from './policy-surfaces';

const DAY_LABELS = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'];

type Mode = 'allowed' | 'forever' | 'windowed';

function toMode(schedule: CapabilitySchedule | undefined): Mode {
  if (!schedule) return 'allowed';

  return schedule.mode === 'forever' ? 'forever' : 'windowed';
}

function parseTime(value: string): number | null {
  const match = /^(\d{1,2}):(\d{2})$/.exec(value.trim());
  if (!match) return null;

  const hours = Number(match[1]);
  const minutes = Number(match[2]);
  if (hours > 23 || minutes > 59) return null;

  return hours * 60 + minutes;
}

function formatTime(minutes: number): string {
  return `${String(Math.floor(minutes / 60)).padStart(2, '0')}:${String(minutes % 60).padStart(2, '0')}`;
}

// scheduleSummary renders the plain sentence under the time pickers, so the reader
// can check what they are about to save without parsing the controls back.
function scheduleSummary(start: string, end: string, days: number[]): string {
  const dayCount =
    days.length === 7 ? 'Every day' : `${days.length} day${days.length === 1 ? '' : 's'}`;

  const startMinute = parseTime(start);
  const endMinute = parseTime(end);
  const crossesMidnight = startMinute !== null && endMinute !== null && startMinute > endMinute;

  return `${dayCount}, ${start}–${end}${crossesMidnight ? ' (crosses midnight)' : ''}`;
}

function getStyles(theme: VyzorixTheme) {
  return {
    // The same soft surface the profile tabs use: a filled panel with a large
    // radius and no outline.
    panel: css({
      display: 'flex',
      flexDirection: 'column',
      padding: theme.spacing(2.5),
      background: theme.colors.background.primary,
      borderRadius: theme.shape.radius.lg,
    }),
    panelTitle: css({
      margin: 0,
      marginBottom: theme.spacing(2),
      fontSize: theme.typography.h6.fontSize,
      fontWeight: theme.typography.fontWeightMedium,
    }),
    section: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(2) }),
    // A filled track with borderless pills, the same shape as the profile tab's
    // segmented control. Outlined pills read as a grid of boxes.
    days: css({
      display: 'inline-flex',
      flexWrap: 'wrap',
      gap: 2,
      padding: 2,
      borderRadius: theme.shape.radius.default,
      background: theme.colors.background.secondary,
    }),
    day: css({
      border: 0,
      padding: `${theme.spacing(0.5)} ${theme.spacing(1.25)}`,
      borderRadius: theme.shape.radius.sm,
      background: 'transparent',
      color: theme.colors.text.secondary,
      fontFamily: 'inherit',
      fontSize: theme.typography.sm.fontSize,
      cursor: 'pointer',
      '&[aria-pressed="true"]': {
        background: theme.colors.accent.main,
        color: theme.colors.accent.contrastText,
      },
      '&:disabled': { cursor: 'not-allowed', opacity: theme.colors.action.disabledOpacity },
    }),
    times: css({
      display: 'flex',
      gap: theme.spacing(2),
      alignItems: 'flex-end',
      flexWrap: 'wrap',
    }),
    actions: css({ display: 'flex', gap: theme.spacing(1), marginTop: theme.spacing(1) }),
    intro: css({ color: theme.colors.text.secondary, margin: 0, lineHeight: 1.5 }),
  };
}

export interface CapabilityDetailPageProps {
  action: string;
}

/**
 * CapabilityDetailPage sets when one capability is switched off: allowed, off
 * forever, or off during recurring hours on chosen days.
 *
 * A schedule is a real refusal at request time — the server evaluates the window
 * against its own clock — so this page is not a reminder, it is the policy.
 */
export function CapabilityDetailPage({ action }: CapabilityDetailPageProps) {
  const styles = useStyles2(getStyles);
  const capability = capabilityByAction(action);
  const { disabledCapabilities, schedules, isLoading, isError, error, refetch } = useOrgPolicy();
  const { saveCapability, isSaving } = useUpdateOrgCapabilities();
  const { can, isLoading: capsLoading } = useCapabilities();
  // The schedule is read in the time zone the person actually works in, which the
  // cascade resolves (their own preference, else the organisation's, else the
  // system default). The browser zone is only a last resort when the cascade has no
  // answer at all — relying on it would make "18:00" mean a different moment for
  // two administrators looking at the same policy.
  const { effective } = useUserPreferences();
  const zone = effective.timezone || Intl.DateTimeFormat().resolvedOptions().timeZone;

  const canWrite = can('settings.write', 'org:*');
  const readOnly = !capsLoading && !canWrite;

  const current: CapabilitySchedule | undefined =
    schedules[action] ??
    (disabledCapabilities.includes(action) ? { mode: 'forever', windows: [] } : undefined);

  const [mode, setMode] = useState<Mode>(toMode(current));
  const [days, setDays] = useState<number[]>(current?.windows[0]?.days ?? [1, 2, 3, 4, 5]);
  const [start, setStart] = useState(formatTime(current?.windows[0]?.startMinute ?? 18 * 60));
  const [end, setEnd] = useState(formatTime(current?.windows[0]?.endMinute ?? 6 * 60));
  const [confirming, setConfirming] = useState(false);

  // Adopt the server value once it loads, so a reload shows what is stored rather
  // than the defaults the form started with.
  useEffect(() => {
    setMode(toMode(current));
    if (current?.windows[0]) {
      setDays(current.windows[0].days);
      setStart(formatTime(current.windows[0].startMinute));
      setEnd(formatTime(current.windows[0].endMinute));
    }
  }, [isLoading, JSON.stringify(current)]);

  if (!capability) {
    return <UnknownSettingSurface subject="capability" />;
  }

  if (isLoading) return <LoadingPlaceholder text="Loading the capability…" />;
  if (isError) return <PolicyLoadError subject="organisation policy" error={error} onRetry={() => void refetch()} />;

  const windowed = (): ScheduleWindow | null => {
    const startMinute = parseTime(start);
    const endMinute = parseTime(end);
    if (
      startMinute === null ||
      endMinute === null ||
      startMinute === endMinute ||
      days.length === 0
    ) {
      return null;
    }

    return { days: [...days].sort(), startMinute, endMinute };
  };

  const buildSchedule = (): CapabilitySchedule | null => {
    if (mode === 'allowed') return null;
    if (mode === 'forever') return { mode: 'forever', windows: [] };

    const window = windowed();
    if (!window) return null;

    return {
      mode: 'windowed',
      windows: [window],
      zone,
    };
  };

  const invalidWindow = mode === 'windowed' && (days.length === 0 || windowed() === null);

  const save = async () => {
    const schedule = buildSchedule();

    try {
      await saveCapability(action, schedule, schedules);
      notifySuccess(
        'Capability policy saved',
        `${capability.title} now follows the schedule you set.`,
      );
    } catch (error) {
      notifyError('Could not save the policy', describeError(error));
    } finally {
      setConfirming(false);
    }
  };

  return (
    <>
      <section className={styles.panel}>
        <h3 className={styles.panelTitle}>{capability.title}</h3>
        <div className={styles.section}>
          <p className={styles.intro}>{capability.description}</p>

          {readOnly ? (
            <InfoBox title="Read only">
              You can only see this capability’s schedule.
            </InfoBox>
          ) : null}

          <Field label="Availability" description="Who may use this capability, and when.">
            <RadioButtonGroup<Mode>
              aria-label="Availability"
              value={mode}
              onChange={setMode}
              options={[
                { value: 'allowed', label: 'Always allowed' },
                { value: 'windowed', label: 'Off on a schedule' },
                { value: 'forever', label: 'Switched off' },
              ]}
            />
          </Field>

          {mode === 'windowed' ? (
            <>
              <Field
                label="Days"
                description="The days the window opens. A window past midnight also covers the next morning."
              >
                <div className={styles.days}>
                  {DAY_LABELS.map((label, index) => (
                    <button
                      key={label}
                      type="button"
                      aria-pressed={days.includes(index)}
                      disabled={readOnly || isSaving}
                      className={styles.day}
                      onClick={() =>
                        setDays((current) =>
                          current.includes(index)
                            ? current.filter((d) => d !== index)
                            : [...current, index],
                        )
                      }
                    >
                      {label}
                    </button>
                  ))}
                </div>
              </Field>

              <div className={styles.times}>
                <Field label="From">
                  <Input
                    type="time"
                    value={start}
                    onChange={(event) => setStart(event.target.value)}
                    disabled={readOnly || isSaving}
                  />
                </Field>
                <Field label="Until">
                  <Input
                    type="time"
                    value={end}
                    onChange={(event) => setEnd(event.target.value)}
                    disabled={readOnly || isSaving}
                  />
                </Field>
              </div>

              {invalidWindow ? (
                <Alert title="This schedule is incomplete" severity="warning">
                  Choose at least one day, and a start time that differs from the end time.
                </Alert>
              ) : (
                <Text variant="sm">
                  {scheduleSummary(start, end, days)} — evaluated in {zone}.
                </Text>
              )}
            </>
          ) : null}

          {readOnly ? null : (
            <div className={styles.actions}>
              <Button
                variant="primary"
                disabled={isSaving || invalidWindow}
                loading={isSaving}
                onClick={() => setConfirming(true)}
              >
                Save
              </Button>
            </div>
          )}
        </div>
      </section>

      <ConfirmModal
        isOpen={confirming}
        title="Apply this to the whole organisation?"
        body={`${capability.title} will follow this setting for every member, whatever their role.`}
        confirmText="Save"
        isConfirming={isSaving}
        onConfirm={() => void save()}
        onDismiss={() => setConfirming(false)}
      />
    </>
  );
}
