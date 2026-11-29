import { Modal } from '../Modal';
import { Button } from '../Button';
import { Text } from '../Text';
import { useStyles2 } from '../../theme/ThemeContext';
import { css } from '@emotion/css';
import { type VyzorixTheme } from '../../theme/types';

export interface ConfirmModalProps {
  title: string;
  body: React.ReactNode;
  confirmText?: string;
  dismissText?: string;
  onConfirm: () => void;
  onDismiss: () => void;
  isOpen: boolean;

  destructive?: boolean;
  isConfirming?: boolean;
  /**
   * confirmDisabled blocks the confirm action without hiding it. A destructive
   * confirmation that requires the caller to type a name uses this: the button stays
   * visible, so the requirement is discoverable, and stays inert until it is met.
   */
  confirmDisabled?: boolean;
}

const getStyles = (theme: VyzorixTheme) => ({
  actions: css({ display: 'flex', justifyContent: 'flex-end', gap: theme.spacing(1), marginTop: theme.spacing(3) }),
});

export function ConfirmModal({
  title,
  body,
  confirmText = 'Confirm',
  dismissText = 'Cancel',
  onConfirm,
  onDismiss,
  isOpen,
  destructive,
  isConfirming,
  confirmDisabled,
}: ConfirmModalProps) {
  const styles = useStyles2(getStyles);

  return (

    <Modal title={title} isOpen={isOpen} onDismiss={onDismiss} width={400} hideCloseButton>
      <Text color="secondary">{body}</Text>
      <div className={styles.actions}>
        <Button variant="secondary" fill="text" onClick={onDismiss}>
          {dismissText}
        </Button>
        <Button
          variant={destructive ? 'destructive' : 'primary'}
          onClick={onConfirm}
          disabled={isConfirming || confirmDisabled}
          loading={isConfirming}
        >
          {confirmText}
        </Button>
      </div>
    </Modal>
  );
}
