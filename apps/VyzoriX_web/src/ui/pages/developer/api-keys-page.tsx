import { useEffect, useState } from 'react';
import { css } from '@emotion/css';
import {
  Button,
  Combobox,
  ConfirmModal,
  Field,
  IconButton,
  Input,
  LoadingPlaceholder,
  Menu,
  Modal,
  useStyles2,
  type ComboboxOption,
  type VyzorixTheme,
} from '@vyzorix/ui';
import {
  useApiKeys,
  useCreateApiKey,
  useDeleteApiKeyPermanently,
  useRevokeApiKey,
  useRotateApiKey,
  useUpdateApiKey,
  type APIKey,
  type CreateAPIKeyRequest,
} from '@/hooks/apikey';
import { notifyError, notifySuccess } from '@/stores/toast-store';
import { Page } from '@/ui/components/layout';
import { ApiErrorSurface } from '@/ui/components/shared/api-error-surface';
import { EmptySurface } from '@/ui/components/shared/surface-state';
import { StatusBadge } from '@/ui/components/shared/status-badge';
import { filterTableStyles } from '@/ui/components/shared/table';
import { formatDate, formatDateTime } from '@/ui/pages/profile/profile-page';
import { ApiUsageTab } from './api-usage-tab';

const SCOPES: ComboboxOption[] = [
  { value: 'read', label: 'Read — list and inspect account and organisation resources' },
  { value: 'write', label: 'Write — read plus create and update' },
  { value: 'admin', label: 'Admin — write plus delete' },
];

export type ApiKeysTab = 'keys' | 'usage';

export function ApiKeysPage({ tab }: { tab: ApiKeysTab }) {
  return tab === 'usage' ? <ApiUsageTab /> : <ApiKeysTab />;
}

function ApiKeysTab() {
  const styles = useStyles2(getStyles);
  const table = useStyles2(filterTableStyles);
  const keys = useApiKeys();
  const [createOpen, setCreateOpen] = useState(false);
  const [secret, setSecret] = useState<{ name: string; key: string } | null>(null);
  const [renaming, setRenaming] = useState<APIKey | null>(null);
  const [rotating, setRotating] = useState<APIKey | null>(null);
  const [revoking, setRevoking] = useState<APIKey | null>(null);
  const [deleting, setDeleting] = useState<APIKey | null>(null);
  const rotate = useRotateApiKey();
  const revoke = useRevokeApiKey();
  const remove = useDeleteApiKeyPermanently();

  const rows = keys.data?.keys ?? [];
  const monthlyLimit = keys.data?.monthly_limit ?? 0;
  const createdThisMonth = keys.data?.keys_created_this_month ?? 0;

  return (
    <Page
      title="API keys"
      subTitle="Personal credentials for scripts, CI, and integrations"
      actions={
        <Button variant="primary" onClick={() => setCreateOpen(true)}>
          Create key
        </Button>
      }
    >
      <div className={table.actionBar}>
        <span className={table.muted}>
          {monthlyLimit > 0
            ? `${createdThisMonth} of ${monthlyLimit} keys created this month`
            : `${rows.length} active keys`}
        </span>
      </div>

      {keys.isLoading ? <LoadingPlaceholder text="Loading API keys…" /> : null}

      {keys.isError ? (
        <ApiErrorSurface
          title="Could not load API keys"
          error={keys.error}
          onRetry={() => void keys.refetch()}
        />
      ) : null}

      {!keys.isLoading && !keys.isError && rows.length === 0 ? (
        <EmptySurface
          illustration="credentials"
          title="No API keys yet"
          detail="A key authenticates as you. Its read, write or admin scope caps what it can do, and organisation resources still follow your role and time-boxed grants."
          actions={
            <Button variant="primary" onClick={() => setCreateOpen(true)}>
              Create key
            </Button>
          }
        />
      ) : null}

      {rows.length > 0 ? (
        <div className={table.wrapper}>
          <table className={table.table}>
            <thead>
              <tr>
                <th className={table.headCell}>Name</th>
                <th className={table.headCell}>Key</th>
                <th className={table.headCell}>Scope</th>
                <th className={styles.hideOnNarrow}>Created</th>
                <th className={styles.hideOnNarrow}>Last used</th>
                <th className={styles.hideOnNarrow}>Expires</th>
                <th className={table.headCell}>Status</th>
                <th className={table.headCell} />
              </tr>
            </thead>
            <tbody>
              {rows.map((key) => (
                <KeyRow
                  key={key.id}
                  apiKey={key}
                  onRename={() => setRenaming(key)}
                  onRotate={() => setRotating(key)}
                  onRevoke={() => setRevoking(key)}
                  onDelete={() => setDeleting(key)}
                />
              ))}
            </tbody>
          </table>
        </div>
      ) : null}

      <CreateKeyModal
        isOpen={createOpen}
        onDismiss={() => setCreateOpen(false)}
        onCreated={(name, key) => {
          setCreateOpen(false);
          setSecret({ name, key });
        }}
      />

      <SecretModal secret={secret} onDismiss={() => setSecret(null)} />

      {renaming ? (
        <RenameKeyModal
          apiKey={renaming}
          onDismiss={() => setRenaming(null)}
          onRenamed={() => {
            setRenaming(null);
            notifySuccess('Key renamed');
          }}
        />
      ) : null}

      <ConfirmModal
        isOpen={rotating !== null}
        title="Rotate key"
        body={`Rotate ${rotating?.name ?? 'this key'}? The current secret stops working immediately and a new one is shown once.`}
        confirmText="Rotate"
        isConfirming={rotate.isPending}
        onDismiss={() => setRotating(null)}
        onConfirm={() => {
          const target = rotating;
          if (!target?.id) return;
          rotate.mutate(
            { keyId: target.id },
            {
              onSuccess: (result) => {
                setRotating(null);
                if (result.api_key) setSecret({ name: result.name ?? target.name ?? 'API key', key: result.api_key });
                notifySuccess('Key rotated');
              },
              onError: () => notifyError('Could not rotate key'),
            },
          );
        }}
      />

      <ConfirmModal
        isOpen={revoking !== null}
        title="Revoke key"
        body={`Revoke ${revoking?.name ?? 'this key'}? Any client using it stops authenticating immediately. This cannot be undone.`}
        confirmText="Revoke"
        destructive
        isConfirming={revoke.isPending}
        onDismiss={() => setRevoking(null)}
        onConfirm={() => {
          const target = revoking;
          if (!target?.id) return;
          revoke.mutate(
            { keyId: target.id },
            {
              onSuccess: () => {
                setRevoking(null);
                notifySuccess('Key revoked');
              },
              onError: () => notifyError('Could not revoke key'),
            },
          );
        }}
      />

      <ConfirmModal
        isOpen={deleting !== null}
        title="Delete key permanently"
        body={`Delete ${deleting?.name ?? 'this key'} permanently? The record is removed and cannot be restored. Use Revoke if you only want to stop it authenticating.`}
        confirmText="Delete permanently"
        destructive
        isConfirming={remove.isPending}
        onDismiss={() => setDeleting(null)}
        onConfirm={() => {
          const target = deleting;
          if (!target?.id) return;
          remove.mutate(
            { keyId: target.id },
            {
              onSuccess: () => {
                setDeleting(null);
                notifySuccess('Key deleted');
              },
              onError: () => notifyError('Could not delete key'),
            },
          );
        }}
      />
    </Page>
  );
}

function KeyRow({
  apiKey,
  onRename,
  onRotate,
  onRevoke,
  onDelete,
}: {
  apiKey: APIKey;
  onRename: () => void;
  onRotate: () => void;
  onRevoke: () => void;
  onDelete: () => void;
}) {
  const styles = useStyles2(getStyles);
  const table = useStyles2(filterTableStyles);
  const status = keyStatus(apiKey);

  return (
    <tr>
      <td className={table.cell}>{apiKey.name || '—'}</td>
      <td className={table.cell}>
        <code className={styles.mono}>{apiKey.key_prefix ? `${apiKey.key_prefix}…` : '—'}</code>
      </td>
      <td className={table.cell}>
        <StatusBadge label={scopeLabel(apiKey.scope)} />
      </td>
      <td className={styles.hideOnNarrow}>{formatDate(apiKey.created_at)}</td>
      <td className={styles.hideOnNarrow}>
        {apiKey.last_request_at ? formatDateTime(apiKey.last_request_at) : 'Never'}
      </td>
      <td className={styles.hideOnNarrow}>{apiKey.expires_at ? formatDate(apiKey.expires_at) : 'Never'}</td>
      <td className={table.cell}>
        <StatusBadge label={status} />
      </td>
      <td className={table.cell}>
        <div className={table.actions}>
          <Menu
            items={[
              {
                label: 'Rename',
                icon: 'pencil',
                onClick: onRename,
              },
              {
                label: 'Rotate secret',
                icon: 'refresh-cw',
                disabled: status !== 'Active',
                onClick: onRotate,
              },
              {
                label: 'Revoke key',
                icon: 'trash',
                disabled: status !== 'Active',
                onClick: onRevoke,
              },
              {
                label: 'Delete permanently',
                icon: 'trash',
                destructive: true,
                onClick: onDelete,
              },
            ]}
          >
            <IconButton
              name="more-horizontal"
              aria-label={`Actions for ${apiKey.name || 'API key'}`}
              variant="secondary"
              fill="text"
              size="sm"
            />
          </Menu>
        </div>
      </td>
    </tr>
  );
}

function CreateKeyModal({
  isOpen,
  onDismiss,
  onCreated,
}: {
  isOpen: boolean;
  onDismiss: () => void;
  onCreated: (name: string, key: string) => void;
}) {
  const create = useCreateApiKey();
  const [name, setName] = useState('');
  const [scope, setScope] = useState('read');
  const [expires, setExpires] = useState('');

  const close = () => {
    setName('');
    setScope('read');
    setExpires('');
    onDismiss();
  };

  const submit = (event: React.FormEvent) => {
    event.preventDefault();
    const trimmed = name.trim();
    if (!trimmed) return;
    const days = Number(expires);
    const request: CreateAPIKeyRequest = { name: trimmed, scope };
    if (Number.isFinite(days) && days > 0) request.expires_in_days = days;
    create.mutate(
      { data: request },
      {
        onSuccess: (result) => {
          if (result.api_key) onCreated(trimmed, result.api_key);
          else {
            close();
            notifySuccess('Key created');
          }
        },
        onError: () => notifyError('Could not create key'),
      },
    );
  };

  return (
    <Modal title="Create API key" isOpen={isOpen} onDismiss={close} hideCloseButton>
      <form onSubmit={submit} className={formStyle}>
        <Field label="Name" required description="What the key is for, e.g. “ci-pipeline”.">
          <Input value={name} onChange={(event) => setName(event.target.value)} required autoFocus />
        </Field>
        <Field label="Scope" required description="The ceiling for this key. Organisation access still follows your role and grants.">
          <Combobox options={SCOPES} value={scope} onChange={(next) => next && setScope(next)} />
        </Field>
        <Field label="Expires in days" description="Leave empty for a key that never expires.">
          <Input
            type="number"
            min={1}
            max={365}
            value={expires}
            onChange={(event) => setExpires(event.target.value)}
            placeholder="Never"
          />
        </Field>
        <div className={formActionsStyle}>
          <Button type="button" variant="secondary" onClick={close}>
            Cancel
          </Button>
          <Button type="submit" variant="primary" loading={create.isPending}>
            Create key
          </Button>
        </div>
      </form>
    </Modal>
  );
}

function RenameKeyModal({ apiKey, onDismiss, onRenamed }: { apiKey: APIKey; onDismiss: () => void; onRenamed: () => void }) {
  const update = useUpdateApiKey();
  const [name, setName] = useState(apiKey.name ?? '');

  useEffect(() => setName(apiKey.name ?? ''), [apiKey]);

  const submit = (event: React.FormEvent) => {
    event.preventDefault();
    const trimmed = name.trim();
    if (!trimmed || !apiKey.id) return;
    update.mutate({ keyId: apiKey.id, data: { name: trimmed } }, {
      onSuccess: onRenamed,
      onError: () => notifyError('Could not rename key'),
    });
  };

  return (
    <Modal title="Rename API key" isOpen onDismiss={onDismiss} hideCloseButton>
      <form onSubmit={submit} className={formStyle}>
        <Field label="Name" required description="A name you will recognise later.">
          <Input value={name} onChange={(event) => setName(event.target.value)} required autoFocus />
        </Field>
        <div className={formActionsStyle}>
          <Button type="button" variant="secondary" onClick={onDismiss}>
            Cancel
          </Button>
          <Button type="submit" variant="primary" loading={update.isPending}>
            Save
          </Button>
        </div>
      </form>
    </Modal>
  );
}

function SecretModal({
  secret,
  onDismiss,
}: {
  secret: { name: string; key: string } | null;
  onDismiss: () => void;
}) {
  const styles = useStyles2(getStyles);

  const copy = async () => {
    if (!secret) return;
    try {
      await navigator.clipboard.writeText(secret.key);
      notifySuccess('Key copied');
    } catch {
      notifyError('Could not copy the key');
    }
  };

  return (
    <Modal title="Your new API key" isOpen={secret !== null} onDismiss={onDismiss} hideCloseButton>
      {secret ? (
        <div className={styles.secret}>
          <p className={styles.secretText}>
            Copy <strong>{secret.name}</strong> now. The full key is shown once and cannot be recovered.
          </p>
          <div className={styles.secretRow}>
            <Input readOnly value={secret.key} onFocus={(event) => event.currentTarget.select()} />
            <Button variant="primary" onClick={() => void copy()}>
              Copy
            </Button>
          </div>
          <p className={styles.secretHint}>
            Store it in your secret manager. A read key cannot write, and organisation resources remain limited by
            your role and time-boxed grants.
          </p>
          <div className={formActionsStyle}>
            <Button variant="secondary" onClick={onDismiss}>
              Done
            </Button>
          </div>
        </div>
      ) : null}
    </Modal>
  );
}

function scopeLabel(scope: string | undefined): string {
  if (scope === 'write') return 'Write';
  if (scope === 'admin') return 'Admin';
  return 'Read';
}

function keyStatus(key: APIKey): 'Active' | 'Revoked' | 'Expired' {
  if (!key.is_active) return 'Revoked';
  if (key.expires_at && key.expires_at <= Date.now()) return 'Expired';
  return 'Active';
}

const formStyle = css({ display: 'flex', flexDirection: 'column', gap: 16 });
const formActionsStyle = css({ display: 'flex', justifyContent: 'flex-end', gap: 8, marginTop: 8 });

const getStyles = (theme: VyzorixTheme) => ({
  hideOnNarrow: css({
    [theme.breakpoints.down('md')]: { display: 'none' },
  }),
  mono: css({
    fontFamily: theme.typography.fontFamilyMonospace,
    fontSize: theme.typography.sm.fontSize,
  }),
  secret: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(2) }),
  secretText: css({ margin: 0, color: theme.colors.text.primary }),
  secretHint: css({ margin: 0, color: theme.colors.text.secondary, fontSize: theme.typography.sm.fontSize }),
  secretRow: css({ display: 'flex', gap: theme.spacing(1), alignItems: 'center' }),
});
