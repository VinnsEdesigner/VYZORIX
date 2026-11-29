import { useState } from 'react';
import { css } from '@emotion/css';
import { Badge, Icon, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { actionLabel, resultTone, type ActivityEntry } from '@/hooks/logs';
import { usePreferencesFormat } from '@/hooks/preferences/use-display-preference';

export function ActivityRow({ entry, onFilterAction }: { entry: ActivityEntry; onFilterAction: (action: string) => void }) {
  const styles = useStyles2(getStyles);
  const { formatTimestamp } = usePreferencesFormat();
  const [open, setOpen] = useState(false);

  return (
    <div className={styles.entry}>
      <button
        type="button"
        className={styles.row}
        aria-expanded={open}
        onClick={() => setOpen((v) => !v)}
      >
        <span className={styles.time}>{formatTimestamp(entry.createdAt.getTime())}</span>

        <span className={styles.action}>{entry.message || actionLabel(entry.action)}</span>
        <span className={styles.actor}>{entry.actor || '—'}</span>
        <span className={styles.resource}>
          {entry.resourceType ? `${entry.resourceType}${entry.resourceId ? ` · ${entry.resourceId}` : ''}` : '—'}
        </span>
        <span className={styles.result}>
          <Badge color={resultTone(entry.result)} text={entry.result || 'unknown'} />
        </span>
        <Icon name={open ? 'chevron-up' : 'chevron-down'} size="xs" className={styles.chevron} />
      </button>

      {open ? (
        <div className={styles.detail}>
          <dl className={styles.grid}>
            <dt>Action</dt>
            <dd className={styles.mono}>{entry.action}</dd>
            <dt>Actor</dt>
            <dd className={styles.mono}>{entry.actor || '—'}{entry.actorType ? ` (${entry.actorType})` : ''}</dd>
            <dt>Resource</dt>
            <dd className={styles.mono}>{entry.resourceType || '—'} {entry.resourceId}</dd>
            <dt>IP address</dt>
            <dd className={styles.mono}>{entry.ipAddress || '—'}</dd>
            <dt>Trace</dt>
            <dd className={styles.mono}>{entry.traceId || '—'}</dd>
            <dt>Time</dt>
            <dd className={styles.mono}>{entry.createdAt.toISOString()}</dd>
          </dl>

          {Object.keys(entry.metadata).length > 0 ? (
            <div className={styles.fields}>
              {Object.entries(entry.metadata).map(([key, value]) => (
                <span key={key} className={styles.field}>
                  <b>{key}</b>
                  {value}
                </span>
              ))}
            </div>
          ) : null}

          <div className={styles.actions}>
            <button type="button" className={styles.detailAction} onClick={() => void copyJson(entry)}>
              Copy JSON
            </button>
            <button type="button" className={styles.detailAction} onClick={() => onFilterAction(entry.action)}>
              Filter by this action
            </button>
          </div>
        </div>
      ) : null}
    </div>
  );
}

async function copyJson(entry: ActivityEntry): Promise<void> {
  const payload = JSON.stringify(
    {
      id: entry.id,
      action: entry.action,
      result: entry.result,
      actor: entry.actor,
      resource_type: entry.resourceType,
      resource_id: entry.resourceId,
      ip_address: entry.ipAddress,
      trace_id: entry.traceId,
      created_at: entry.createdAt.toISOString(),
      metadata: entry.metadata,
    },
    null,
    2,
  );

  try {
    await navigator.clipboard.writeText(payload);
  } catch {

    void 0;
  }
}

const GRID = '96px minmax(140px, 1.4fr) minmax(120px, 1fr) minmax(140px, 1.2fr) 96px 24px';

const getStyles = (theme: VyzorixTheme) => ({
  entry: css({ borderBottom: `1px solid ${theme.colors.border.weak}` }),
  row: css({
    display: 'grid',
    gridTemplateColumns: GRID,
    alignItems: 'center',
    gap: theme.spacing(1.5),
    width: '100%',
    padding: `${theme.spacing(1)} ${theme.spacing(2)}`,
    background: 'transparent',
    border: 'none',
    textAlign: 'left',
    font: 'inherit',
    fontSize: theme.typography.sm.fontSize,
    color: theme.colors.text.secondary,
    cursor: 'pointer',
    '&:hover': { background: theme.colors.action.hover },
    '&:focus-visible': { outline: 'none', boxShadow: `inset 0 0 0 1px ${theme.colors.primary.border}` },
    [theme.breakpoints.down('md')]: { gridTemplateColumns: '1fr auto' },
  }),
  time: css({ color: theme.colors.text.disabled, whiteSpace: 'nowrap', fontVariantNumeric: 'tabular-nums' }),
  action: css({ color: theme.colors.text.primary, fontWeight: theme.typography.fontWeightMedium, overflowWrap: 'anywhere' }),
  actor: css({ overflowWrap: 'anywhere' }),
  resource: css({ overflowWrap: 'anywhere', [theme.breakpoints.down('md')]: { display: 'none' } }),
  result: css({ justifySelf: 'start' }),
  chevron: css({ color: theme.colors.text.disabled }),
  detail: css({
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(1.5),
    padding: `${theme.spacing(1.5)} ${theme.spacing(2)} ${theme.spacing(2)}`,
    background: theme.colors.background.secondary,
  }),
  grid: css({
    display: 'grid',
    gridTemplateColumns: 'max-content 1fr',
    gap: `${theme.spacing(0.5)} ${theme.spacing(2)}`,
    margin: 0,
    fontSize: theme.typography.sm.fontSize,
    '& dt': { color: theme.colors.text.disabled },
    '& dd': { margin: 0, color: theme.colors.text.primary, overflowWrap: 'anywhere' },
  }),
  mono: css({ fontFamily: 'ui-monospace, SFMono-Regular, Menlo, monospace' }),
  fields: css({ display: 'flex', flexWrap: 'wrap', gap: theme.spacing(1) }),
  field: css({
    display: 'inline-flex',
    gap: theme.spacing(0.5),
    padding: `2px ${theme.spacing(1)}`,
    borderRadius: theme.shape.radius.default,
    border: `1px solid ${theme.colors.border.weak}`,
    fontSize: theme.typography.sm.fontSize,
    color: theme.colors.text.secondary,
    '& b': { color: theme.colors.text.primary, fontWeight: theme.typography.fontWeightMedium },
  }),
  actions: css({ display: 'flex', gap: theme.spacing(1) }),
  detailAction: css({
    background: 'none',
    border: `1px solid ${theme.colors.border.medium}`,
    borderRadius: theme.shape.radius.default,
    padding: `2px ${theme.spacing(1.5)}`,
    font: 'inherit',
    fontSize: theme.typography.sm.fontSize,
    color: theme.colors.text.secondary,
    cursor: 'pointer',
    '&:hover': { color: theme.colors.text.primary, borderColor: theme.colors.border.strong },
  }),
});
