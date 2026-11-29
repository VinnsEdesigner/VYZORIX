import { useMemo } from 'react';
import { css } from '@emotion/css';
import {
  Button,
  Combobox,
  LoadingPlaceholder,
  RankedBars,
  useStyles2,
  VolumeChart,
  type VyzorixTheme,
  type VolumeBucket as ChartBucket,
} from '@vyzorix/ui';
import {
  actionLabel,
  VOLUME_DIMENSIONS,
  VOLUME_DIMENSION_LABELS,
  type ActivityVolume,
  type VolumeDimension,
} from '@/hooks/logs';
import { EmptySurface, StatusSurface } from '@/ui/components/shared/surface-state';
import { describeError } from '@/lib/error';
import { formatShortDate, formatTimeOfDay } from '@/lib/preferences';
import { usePreferencesFormat } from '@/hooks/preferences/use-display-preference';
import type { TimeFormat } from '@/stores/preferences-store';

const DIMENSION_OPTIONS = VOLUME_DIMENSIONS.map((value) => ({
  value,
  label: VOLUME_DIMENSION_LABELS[value],
}));

const LEVEL_SERIES = ['error', 'warn', 'info', 'debug'] as const;

function levelFor(key: string, by: VolumeDimension): string {
  if (by !== 'result') return 'info';

  switch (key) {
    case 'failure':
      return 'error';
    case 'blocked':
      return 'warn';
    case 'success':
      return 'info';
    default:
      return 'debug';
  }
}

function seriesLabel(key: string, by: VolumeDimension): string {
  if (by === 'action') return actionLabel(key);

  return key;
}

export interface LogsVolumeViewProps {
  volume: ActivityVolume;
  isPending: boolean;
  isError: boolean;
  error: unknown;
  isFetching: boolean;
  by: VolumeDimension;
  onByChange: (by: VolumeDimension) => void;
  onRefetch: () => void;

  onSelectBucket: (start: number) => void;
}

export function LogsVolumeView({
  volume,
  isPending,
  isError,
  error,
  isFetching,
  by,
  onByChange,
  onRefetch,
  onSelectBucket,
}: LogsVolumeViewProps) {
  const styles = useStyles2(getStyles);
  const { timeFormat } = usePreferencesFormat();

  const buckets = useMemo<ChartBucket[]>(
    () =>
      volume.buckets.map((bucket) => ({
        label: bucketLabel(bucket.start, volume.bucketMs, timeFormat),
        counts: bucket.counts,
        total: bucket.total,
      })),
    [volume.buckets, volume.bucketMs, timeFormat],
  );

  const ranked = useMemo(
    () =>
      volume.series.map((key) => ({
        label: seriesLabel(key, by),
        value: volume.buckets.reduce((sum, bucket) => sum + (bucket.counts[key] ?? 0), 0),
      })),
    [volume.series, volume.buckets, by],
  );

  const levels = useMemo(() => {
    const seen = new Set(volume.series.map((key) => levelFor(key, by)));

    return LEVEL_SERIES.filter((level) => seen.has(level));
  }, [volume.series, by]);

  const toolbar = (
    <div className={styles.toolbar}>
      <label className={styles.dimensionLabel}>
        <span className={styles.dimensionText}>Split by</span>
        <Combobox
          options={DIMENSION_OPTIONS}
          value={by}
          onChange={(next) => onByChange((next ?? 'result') as VolumeDimension)}
          aria-label="Split the volume by"
        />
      </label>
      <Button variant="secondary" size="sm" icon="refresh-cw" onClick={onRefetch} loading={isFetching}>
        Reload
      </Button>
    </div>
  );

  if (isPending) {
    return (
      <>
        {toolbar}
        <LoadingPlaceholder text="Reading the activity volume…" />
      </>
    );
  }

  if (isError) {
    return (
      <>
        {toolbar}
        <StatusSurface
          icon="alert-triangle"
          tone="error"
          title="Could not read the activity volume"
          detail={describeError(error)}
          actions={
            <Button variant="secondary" size="sm" icon="refresh-cw" onClick={onRefetch}>
              Try again
            </Button>
          }
        />
      </>
    );
  }

  if (volume.total === 0) {
    return (
      <>
        {toolbar}
        <EmptySurface
          illustration="activity"
          title="Nothing to plot"
          detail="No activity in this window matches the current filters. Widen the filters on the entries tab to see a histogram here."
        />
      </>
    );
  }

  return (
    <>
      {toolbar}

      <div className={styles.summary}>
        <Stat label="Entries" value={volume.total} />
        <Stat label="Peak bucket" value={volume.max} />
        <Stat label="Buckets" value={volume.buckets.length} />
        <Stat label="Series" value={volume.series.length} />
      </div>

      <VolumeChart
        buckets={buckets}
        levels={levels}
        max={volume.max}
        onSelectBucket={(label) => {
          const bucket = volume.buckets.find((b) => bucketLabel(b.start, volume.bucketMs, timeFormat) === label);
          if (bucket) onSelectBucket(bucket.start);
        }}
        aria-label={`Activity volume split by ${VOLUME_DIMENSION_LABELS[by].toLowerCase()}`}
      />

      <div className={styles.breakdown}>
        <h3 className={styles.breakdownTitle}>Top {VOLUME_DIMENSION_LABELS[by].toLowerCase()}</h3>
        <RankedBars data={ranked.slice(0, 10)} aria-label={`Entries by ${VOLUME_DIMENSION_LABELS[by].toLowerCase()}`} />
      </div>
    </>
  );
}

function Stat({ label, value }: { label: string; value: number }) {
  const styles = useStyles2(getStyles);

  return (
    <div className={styles.stat}>
      <span className={styles.statValue}>{value.toLocaleString()}</span>
      <span className={styles.statLabel}>{label}</span>
    </div>
  );
}

function bucketLabel(start: number, bucketMs: number, timeFormat: TimeFormat): string {
  if (bucketMs >= 24 * 60 * 60 * 1000) {
    return formatShortDate(start);
  }

  return formatTimeOfDay(start, timeFormat);
}

const getStyles = (theme: VyzorixTheme) => ({
  toolbar: css({
    display: 'flex',
    alignItems: 'center',
    gap: theme.spacing(1.5),
    flexWrap: 'wrap',
    marginBottom: theme.spacing(2),
  }),
  dimensionLabel: css({
    display: 'inline-flex',
    alignItems: 'center',
    gap: theme.spacing(1),
    minWidth: 220,
  }),
  dimensionText: css({ fontSize: theme.typography.sm.fontSize, color: theme.colors.text.secondary }),
  summary: css({
    display: 'grid',
    gridTemplateColumns: 'repeat(auto-fit, minmax(120px, 1fr))',
    gap: theme.spacing(1.5),
    marginBottom: theme.spacing(2),
  }),
  stat: css({
    display: 'flex',
    flexDirection: 'column',
    gap: 2,
    padding: theme.spacing(1.5),
    background: theme.colors.background.primary,
    border: `1px solid ${theme.colors.border.weak}`,
    borderRadius: theme.shape.radius.default,
  }),
  statValue: css({
    fontSize: theme.typography.xl.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
    fontVariantNumeric: 'tabular-nums',
    color: theme.colors.text.primary,
  }),
  statLabel: css({
    fontSize: theme.typography.sm.fontSize,
    color: theme.colors.text.disabled,
    textTransform: 'uppercase',
    letterSpacing: '0.04em',
  }),
  breakdown: css({ marginTop: theme.spacing(3) }),
  breakdownTitle: css({
    margin: `0 0 ${theme.spacing(1.5)}`,
    fontSize: theme.typography.sm.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
    color: theme.colors.text.secondary,
    textTransform: 'uppercase',
    letterSpacing: '0.04em',
  }),
});
