import { css, cx } from '@emotion/css';
import {
  Area,
  AreaChart,
  Bar,
  BarChart,
  CartesianGrid,
  Cell,
  ReferenceArea,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from 'recharts';
import { type VyzorixTheme } from '../../theme/types';
import { useStyles2 } from '../../theme/ThemeContext';
import { axisTick, chartPalette, gridColor, levelColor, tooltipStyles } from './chartTokens';

export interface VolumeBucket {

  label: string;

  counts: Record<string, number>;

  total: number;
}

export interface VolumeChartProps {
  buckets: VolumeBucket[];
  levels: string[];
  height?: number;
  /**
   * Fixed y-ceiling. Without it the scale rescales as buckets arrive, so two renders of the
   * same data look different.
   */
  max?: number;
  onSelectBucket?: (label: string) => void;
  selectedBucket?: string;
  className?: string;
  'aria-label'?: string;
}

/**
 * VolumeChart is a stacked log-volume histogram.
 *
 * A filled stack shows the total silhouette and each level's share together. The legend
 * carries each series' total, and the tooltip lists every series at once so a bucket is read
 * in one hover.
 */
export function VolumeChart({
  buckets,
  levels,
  height = 150,
  max,
  onSelectBucket,
  selectedBucket,
  className,
  'aria-label': ariaLabel,
}: VolumeChartProps) {
  const styles = useStyles2(getStyles);
  const theme = useStyles2((t) => t);
  const interactive = Boolean(onSelectBucket);

  const data = buckets.map((bucket) => ({
    ...bucket,
    total: levels.reduce((sum, level) => sum + (bucket.counts[level] ?? 0), 0),
  }));

  const totals = levels.map((level) => ({
    level,
    total: data.reduce((sum, bucket) => sum + (bucket.counts[level] ?? 0), 0),
  }));

  const tickInterval = Math.max(0, Math.ceil(buckets.length / 8) - 1);
  const ceiling = max ?? Math.max(1, ...data.map((bucket) => bucket.total));

  return (
    <div className={cx(styles.volumeWrap, className)}>
      <div className={styles.volumeHead}>
        <span className={styles.volumeTitle}>Log volume</span>
        <div className={styles.legend}>
          {totals.map(({ level, total }) => (
            <span key={level} className={styles.legendItem}>
              <i className={styles.swatch} style={{ background: levelColor(theme, level) }} />
              <span className={styles.legendLabel}>{level}</span>
              <span className={styles.legendValue}>{total.toLocaleString()}</span>
            </span>
          ))}
        </div>
      </div>

      <div
        className={cx(styles.wrap, interactive && styles.interactive)}
        style={{ height }}
        role="img"
        aria-label={ariaLabel ?? 'Log volume by level'}
      >
        <ResponsiveContainer width="100%" height="100%">
          <AreaChart data={data} margin={{ top: 6, right: 6, bottom: 0, left: 0 }}>
            <CartesianGrid vertical={false} stroke={gridColor(theme)} strokeDasharray="2 4" />
            <XAxis
              dataKey="label"
              interval={tickInterval}
              tick={axisTick(theme)}
              axisLine={{ stroke: gridColor(theme) }}
              tickLine={false}
              tickMargin={6}
              minTickGap={8}
            />
            <YAxis
              width={34}
              domain={[0, ceiling]}
              tick={axisTick(theme)}
              axisLine={false}
              tickLine={false}
              allowDecimals={false}
            />
            <Tooltip
              cursor={{ stroke: theme.colors.text.secondary, strokeDasharray: '3 3', strokeWidth: 1 }}
              content={({ active, payload, label }) => {
                if (!active || !payload?.length) return null;
                const bucket = payload[0]?.payload as (VolumeBucket & { total: number }) | undefined;

                return (
                  <div className={styles.tooltip}>
                    <div className={styles.tooltipTitle}>
                      {label} · {bucket?.total ?? 0} {bucket?.total === 1 ? 'entry' : 'entries'}
                    </div>
                    {payload.map((p) => (
                      <div key={String(p.dataKey)} className={styles.tooltipRow}>
                        <span className={styles.swatch} style={{ background: String(p.color) }} />
                        <span className={styles.tooltipKey}>{String(p.dataKey)}</span>
                        <span className={styles.tooltipValue}>{p.value}</span>
                      </div>
                    ))}
                  </div>
                );
              }}
            />
            {levels.map((level) => (
              <Area
                key={level}
                type="monotone"
                dataKey={(bucket: VolumeBucket) => bucket.counts[level] ?? 0}
                name={level}
                stackId="volume"
                stroke={levelColor(theme, level)}
                strokeWidth={1}
                fill={levelColor(theme, level)}
                fillOpacity={0.85}
                isAnimationActive={false}
                cursor={interactive ? 'pointer' : undefined}
                onClick={(entry: unknown) => {
                  const bucket = entry as { label?: string } | undefined;
                  if (onSelectBucket && bucket?.label) onSelectBucket(bucket.label);
                }}
              />
            ))}
            {/* A band marks the selection; dimming the stack would muddy the level colours. */}
            {selectedBucket ? (
              <ReferenceArea
                x1={selectedBucket}
                x2={selectedBucket}
                strokeOpacity={0.35}
                fill={theme.colors.primary.main}
                fillOpacity={0.12}
              />
            ) : null}
          </AreaChart>
        </ResponsiveContainer>
      </div>
    </div>
  );
}


export interface SeriesPoint {
  label: string;
  value: number;
}

export interface TrendChartProps {
  points: SeriesPoint[];
  color?: string;
  height?: number;
  className?: string;
  'aria-label'?: string;
}

export function TrendChart({ points, color, height = 48, className, 'aria-label': ariaLabel }: TrendChartProps) {
  const styles = useStyles2(getStyles);
  const theme = useStyles2((t) => t);
  const stroke = color ?? chartPalette(theme)[0] ?? theme.colors.primary.text;
  const gradientId = `trend-${stroke.replace(/[^a-zA-Z0-9]/g, '')}`;

  return (
    <div className={cx(styles.wrap, className)} style={{ height }} role="img" aria-label={ariaLabel ?? 'Trend'}>
      <ResponsiveContainer width="100%" height="100%">
        <AreaChart data={points} margin={{ top: 2, right: 0, bottom: 0, left: 0 }}>
          <defs>
            <linearGradient id={gradientId} x1="0" y1="0" x2="0" y2="1">
              <stop offset="0%" stopColor={stroke} stopOpacity={0.35} />
              <stop offset="100%" stopColor={stroke} stopOpacity={0} />
            </linearGradient>
          </defs>
          <Tooltip
            content={({ active, payload }) => {
              if (!active || !payload?.length) return null;
              const point = payload[0]?.payload as SeriesPoint | undefined;

              return (
                <div className={styles.tooltip}>
                  <div className={styles.tooltipTitle}>{point?.label}</div>
                  <div className={styles.tooltipRow}>
                    <span className={styles.swatch} style={{ background: stroke }} />
                    <span className={styles.tooltipValue}>{point?.value}</span>
                  </div>
                </div>
              );
            }}
          />
          <Area
            type="monotone"
            dataKey="value"
            stroke={stroke}
            strokeWidth={1.6}
            fill={`url(#${gradientId})`}
            isAnimationActive={false}
          />
        </AreaChart>
      </ResponsiveContainer>
    </div>
  );
}

export interface BarDatum {
  label: string;
  value: number;
  color?: string;
}

export interface RankedBarsProps {
  data: BarDatum[];
  height?: number;
  className?: string;
  'aria-label'?: string;
}

export function RankedBars({ data, height, className, 'aria-label': ariaLabel }: RankedBarsProps) {
  const styles = useStyles2(getStyles);
  const theme = useStyles2((t) => t);
  const palette = chartPalette(theme);
  const computedHeight = height ?? Math.max(80, data.length * 26);

  return (
    <div className={cx(styles.wrap, className)} style={{ height: computedHeight }} role="img" aria-label={ariaLabel ?? 'Counts by category'}>
      <ResponsiveContainer width="100%" height="100%">
        <BarChart data={data} layout="vertical" margin={{ top: 0, right: 12, bottom: 0, left: 0 }}>
          <CartesianGrid horizontal={false} stroke={gridColor(theme)} strokeDasharray="2 3" />
          <XAxis type="number" tick={axisTick(theme)} axisLine={false} tickLine={false} allowDecimals={false} />
          <YAxis
            type="category"
            dataKey="label"
            width={120}
            tick={axisTick(theme)}
            axisLine={false}
            tickLine={false}
          />
          <Tooltip
            cursor={{ fill: theme.colors.action.hover, opacity: 0.4 }}
            content={({ active, payload }) => {
              if (!active || !payload?.length) return null;
              const datum = payload[0]?.payload as BarDatum | undefined;

              return (
                <div className={styles.tooltip}>
                  <div className={styles.tooltipTitle}>{datum?.label}</div>
                  <div className={styles.tooltipRow}>
                    <span className={styles.tooltipValue}>{datum?.value}</span>
                  </div>
                </div>
              );
            }}
          />
          <Bar dataKey="value" radius={[0, 2, 2, 0]} isAnimationActive={false}>
            {data.map((datum, index) => (
              <Cell key={datum.label} fill={datum.color ?? palette[index % palette.length]} />
            ))}
          </Bar>
        </BarChart>
      </ResponsiveContainer>
    </div>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  wrap: css({ width: '100%', minWidth: 0 }),
  volumeWrap: css({
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(1),
    padding: theme.spacing(1.5),
    background: theme.colors.background.primary,
    border: `1px solid ${theme.colors.border.weak}`,
    borderRadius: theme.shape.radius.default,
  }),
  volumeHead: css({ display: 'flex', alignItems: 'center', gap: theme.spacing(2), flexWrap: 'wrap' }),
  volumeTitle: css({
    fontSize: theme.typography.sm.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
    color: theme.colors.text.primary,
  }),
  legend: css({
    display: 'flex',
    alignItems: 'center',
    gap: theme.spacing(1.5),
    marginLeft: 'auto',
    fontSize: theme.typography.sm.fontSize,
    color: theme.colors.text.secondary,
    textTransform: 'capitalize',
  }),
  legendItem: css({ display: 'inline-flex', alignItems: 'center', gap: theme.spacing(0.5) }),
  legendLabel: css({ textTransform: 'capitalize' }),
  legendValue: css({
    fontVariantNumeric: 'tabular-nums',
    color: theme.colors.text.primary,
    fontWeight: theme.typography.fontWeightMedium,
  }),
  interactive: css({ cursor: 'pointer' }),
  tooltip: css({
    ...tooltipStyles(theme),
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(0.5),
  }),
  tooltipTitle: css({
    fontSize: theme.typography.sm.fontSize,
    color: theme.colors.text.secondary,
    marginBottom: theme.spacing(0.25),
  }),
  tooltipRow: css({
    display: 'flex',
    alignItems: 'center',
    gap: theme.spacing(0.75),
    fontSize: theme.typography.sm.fontSize,
  }),
  tooltipKey: css({ color: theme.colors.text.secondary, textTransform: 'capitalize' }),
  tooltipValue: css({
    marginLeft: 'auto',
    fontWeight: theme.typography.fontWeightMedium,
    fontVariantNumeric: 'tabular-nums',
    color: theme.colors.text.primary,
  }),
  swatch: css({ width: 8, height: 8, borderRadius: 2, flexShrink: 0 }),
});
