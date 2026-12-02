import { useRef } from 'react';
import { css } from '@emotion/css';
import { useStyles2, type VyzorixTheme } from '@vyzorix/ui';

export interface OtpInputProps {
  value: string;
  onChange: (value: string) => void;
  onComplete?: (value: string) => void;
  disabled?: boolean;
  autoFocus?: boolean;
  length?: number;
  ariaLabel?: string;
}

export function OtpInput({
  value,
  onChange,
  onComplete,
  disabled = false,
  autoFocus = false,
  length = 6,
  ariaLabel = 'Authentication code',
}: OtpInputProps) {
  const styles = useStyles2(getStyles);
  const refs = useRef<Array<HTMLInputElement | null>>([]);

  const digits = value.padEnd(length, ' ').slice(0, length).split('');

  const commit = (next: string) => {
    const clean = next.replace(/\D/g, '').slice(0, length);
    onChange(clean);
    if (clean.length === length) onComplete?.(clean);
  };

  const setAt = (index: number, char: string) => {
    const next = digits.map((digit) => (digit === ' ' ? '' : digit));
    next[index] = char;
    commit(next.join(''));
    if (char && index < length - 1) refs.current[index + 1]?.focus();
  };

  const onPaste = (event: React.ClipboardEvent<HTMLDivElement>) => {
    const pasted = event.clipboardData.getData('text').replace(/\D/g, '').slice(0, length);
    if (!pasted) return;
    event.preventDefault();
    commit(pasted);
    refs.current[Math.min(pasted.length, length - 1)]?.focus();
  };

  return (
    <div className={styles.root} onPaste={onPaste} role="group" aria-label={ariaLabel}>
      {Array.from({ length }, (_, index) => (
        <input
          key={index}
          ref={(node) => {
            refs.current[index] = node;
          }}
          className={styles.cell}
          value={digits[index]?.trim() ?? ''}
          onChange={(event) => {
            const char = event.target.value.replace(/\D/g, '').slice(-1);
            setAt(index, char);
          }}
          onKeyDown={(event) => {
            if (event.key === 'Backspace') {
              event.preventDefault();
              if (digits[index]?.trim()) {
                setAt(index, '');
              } else if (index > 0) {
                setAt(index - 1, '');
                refs.current[index - 1]?.focus();
              }
              return;
            }
            if (event.key === 'ArrowLeft' && index > 0) {
              event.preventDefault();
              refs.current[index - 1]?.focus();
            }
            if (event.key === 'ArrowRight' && index < length - 1) {
              event.preventDefault();
              refs.current[index + 1]?.focus();
            }
          }}
          inputMode="numeric"
          autoComplete="one-time-code"
          maxLength={1}
          disabled={disabled}
          autoFocus={autoFocus && index === 0}
          aria-label={`${ariaLabel} digit ${index + 1}`}
        />
      ))}
    </div>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  root: css({
    display: 'flex',
    gap: theme.spacing(1),
  }),
  cell: css({
    width: 48,
    height: 56,
    textAlign: 'center',
    fontSize: theme.typography.xl.fontSize,
    fontFamily: 'ui-monospace, SFMono-Regular, Menlo, monospace',
    color: theme.colors.text.primary,
    background: theme.colors.background.primary,
    border: `1px solid ${theme.colors.border.medium}`,
    borderRadius: theme.shape.radius.default,
    outline: 'none',
    '&:focus': {
      borderColor: theme.colors.primary.main,
      boxShadow: `0 0 0 2px ${theme.colors.primary.transparent}`,
    },
    '&:disabled': { opacity: 0.5 },
    [theme.breakpoints.down('sm')]: { width: 40, height: 48 },
  }),
});
