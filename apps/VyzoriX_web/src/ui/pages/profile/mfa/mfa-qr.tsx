import { useEffect, useState } from 'react';
import { css } from '@emotion/css';
import { LoadingPlaceholder, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import QRCode from 'qrcode';

export function MfaQr({ uri }: { uri: string }) {
  const styles = useStyles2(getStyles);
  const [svg, setSvg] = useState('');
  const [error, setError] = useState(false);

  useEffect(() => {
    let cancelled = false;
    setSvg('');
    setError(false);

    void QRCode.toString(uri, { type: 'svg', margin: 1, width: 240, errorCorrectionLevel: 'M' })
      .then((result) => {
        if (!cancelled) setSvg(result);
      })
      .catch(() => {
        if (!cancelled) setError(true);
      });

    return () => {
      cancelled = true;
    };
  }, [uri]);

  if (error) {
    return (
      <div className={styles.frame} role="img" aria-label="QR code could not be rendered">
        <span className={styles.error}>Use the setup key below instead.</span>
      </div>
    );
  }

  if (!svg) {
    return (
      <div className={styles.frame}>
        <LoadingPlaceholder text="Drawing QR code…" />
      </div>
    );
  }

  return (
    <div
      className={styles.frame}
      role="img"
      aria-label="QR code for authenticator setup"
      dangerouslySetInnerHTML={{ __html: svg }}
    />
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  frame: css({
    display: 'flex',
    alignItems: 'center',
    justifyContent: 'center',
    width: 272,
    height: 272,
    padding: theme.spacing(2),
    background: '#ffffff',
    borderRadius: theme.shape.radius.lg,
    border: `1px solid ${theme.colors.border.weak}`,
    '& svg': { width: '100%', height: '100%' },
  }),
  error: css({
    color: theme.colors.text.secondary,
    fontSize: theme.typography.sm.fontSize,
    textAlign: 'center',
  }),
});
