import { useState } from 'react';
import { css } from '@emotion/css';
import { Button, Checkbox, InfoBox, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { useCurrentUser } from '@/hooks/_shared';
import { notifyError, notifySuccess } from '@/stores/toast-store';

export interface BackupCodesPanelProps {
  codes: string[];
  onDone: () => void;
}

export function BackupCodesPanel({ codes, onDone }: BackupCodesPanelProps) {
  const styles = useStyles2(getStyles);
  const user = useCurrentUser();
  const [saved, setSaved] = useState(false);

  const text = () =>
    [
      'Vyzorix backup codes',
      `Account: ${user.email ?? user.name ?? 'account'}`,
      `Generated: ${new Date().toLocaleString()}`,
      '',
      ...codes,
    ].join('\n');

  const copy = async () => {
    try {
      await navigator.clipboard.writeText(codes.join('\n'));
      notifySuccess('Backup codes copied');
    } catch {
      notifyError('Could not copy backup codes');
    }
  };

  const download = () => {
    const blob = new Blob([text()], { type: 'text/plain;charset=utf-8' });
    const url = URL.createObjectURL(blob);
    const link = document.createElement('a');
    link.href = url;
    link.download = 'vyzorix-backup-codes.txt';
    document.body.appendChild(link);
    link.click();
    link.remove();
    URL.revokeObjectURL(url);
  };

  const print = () => {
    const win = window.open('', '_blank', 'width=480,height=640');
    if (!win) return;
    win.document.write('<!doctype html><title>Vyzorix backup codes</title><pre id="codes"></pre>');
    win.document.close();
    const pre = win.document.getElementById('codes');
    if (pre) pre.textContent = text();
    win.print();
  };

  return (
    <div className={styles.stack}>
      <InfoBox title="Shown only once">
        Each code works once if you lose your authenticator. Store them somewhere safe; this is the only
        time they are shown.
      </InfoBox>

      <ul className={styles.codes} aria-label="Backup codes">
        {codes.map((entry) => (
          <li key={entry}>
            <code>{entry}</code>
          </li>
        ))}
      </ul>

      <div className={styles.tools}>
        <Button variant="secondary" size="sm" onClick={() => void copy()}>
          Copy all
        </Button>
        <Button variant="secondary" size="sm" onClick={download}>
          Download .txt
        </Button>
        <Button variant="secondary" size="sm" onClick={print}>
          Print
        </Button>
      </div>

      <Checkbox
        checked={saved}
        onChange={(event) => setSaved(event.currentTarget.checked)}
        label="I have saved these codes"
      />

      <div className={styles.actions}>
        <Button variant="primary" onClick={onDone} disabled={!saved}>
          Done
        </Button>
      </div>
    </div>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  stack: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(2) }),
  codes: css({
    display: 'grid',
    gridTemplateColumns: 'repeat(2, minmax(0, 1fr))',
    gap: theme.spacing(1),
    margin: 0,
    padding: theme.spacing(2),
    listStyle: 'none',
    border: `1px solid ${theme.colors.border.weak}`,
    borderRadius: theme.shape.radius.default,
    background: theme.colors.background.secondary,
    '& code': {
      fontFamily: theme.typography.fontFamilyMonospace,
      fontSize: theme.typography.md.fontSize,
      letterSpacing: '0.08em',
      color: theme.colors.text.primary,
    },
  }),
  tools: css({ display: 'flex', gap: theme.spacing(1), flexWrap: 'wrap' }),
  actions: css({ display: 'flex', justifyContent: 'flex-end' }),
});
