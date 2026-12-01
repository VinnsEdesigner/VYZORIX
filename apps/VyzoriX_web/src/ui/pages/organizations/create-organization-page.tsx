import { useState } from 'react';
import { css } from '@emotion/css';
import { Button, Field, Input, TextArea, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { useNavigate } from '@tanstack/react-router';
import { Page } from '@/ui/components/layout';
import { useCreateOrganization, useOrganizations } from '@/hooks/organization';
import { useSelectOrganization } from '@/hooks/auth';
import { useVyzorTranslation } from '@/hooks/i18n';
import { useAuthStore } from '@/stores';
import { notifyError, notifySuccess } from '@/stores/toast-store';

import { MAX_CREATED_ORGS } from '@/lib/organization/limits';

export function CreateOrganizationPage() {
  const { t } = useVyzorTranslation();
  const navigate = useNavigate();
  const create = useCreateOrganization();
  const { data } = useOrganizations();
  const userId = useAuthStore((s) => s.user?.id);
  const selectOrganization = useSelectOrganization();

  const [name, setName] = useState('');
  const [description, setDescription] = useState('');
  const [touched, setTouched] = useState(false);

  const owned = (data?.organizations ?? []).filter((org) => org.created_by && org.created_by === userId);
  const atCap = owned.length >= MAX_CREATED_ORGS;
  const nameTooShort = name.trim().length < 2;
  // The API rejects an empty description (handler binding + trim check), so the
  // form requires one rather than letting the request fail.
  const descriptionMissing = description.trim().length === 0;
  const styles = useStyles2(getStyles);

  const submit = (event: React.FormEvent) => {
    event.preventDefault();
    setTouched(true);
    if (nameTooShort || descriptionMissing || atCap) return;

    create.mutate(
      { data: { name: name.trim(), description: description.trim(), role: 'super_admin' } },
      {
        onSuccess: (org) => {
          notifySuccess(
            t('organizations.create.created', { defaultValue: 'Organisation created' }),
            org?.name ?? name.trim(),
          );
          if (org?.id) {
            // Switch into the organisation we just made: creating it and then
            // staying on another tenant's data would be confusing. The session
            // has to move first — the header alone is rejected by the server.
            selectOrganization.mutate(
              { data: { organization_id: org.id } },
              { onSettled: () => void navigate({ to: '/' }) },
            );
            return;
          }
          void navigate({ to: '/' });
        },
        onError: (error) => {
          notifyError(
            t('organizations.create.failed', { defaultValue: 'Could not create the organisation' }),
            (error as { message?: string })?.message ?? '',
          );
        },
      },
    );
  };

  return (
    <Page
      title={t('organizations.create.title', { defaultValue: 'Create organisation' })}
      subTitle={t('organizations.create.subtitle', {
        defaultValue: 'An organisation holds devices, members and their permissions. You can create two.',
      })}
    >
      {atCap ? (
        <p className={styles.notice} role="status">
          {t('organizations.create.atCap', {
            defaultValue:
              'You already created two organisations. You can still join others by invitation, up to five active memberships.',
          })}
        </p>
      ) : (
        <form className={styles.form} onSubmit={submit} noValidate>
          <Field
            label={t('organizations.create.name', { defaultValue: 'Name' })}
            required
            description={t('organizations.create.nameHint', {
              defaultValue: 'At least 2 characters. Must be unique among your organisations.',
            })}
            error={touched && nameTooShort ? t('organizations.create.nameTooShort', { defaultValue: 'Enter at least 2 characters' }) : undefined}
          >
            <Input
              value={name}
              onChange={(event) => setName(event.target.value)}
              autoFocus
              maxLength={255}
              placeholder={t('organizations.create.namePlaceholder', { defaultValue: 'e.g. Fleet Operations' })}
            />
          </Field>

          <Field
            label={t('organizations.create.description', { defaultValue: 'Description' })}
            required
            description={t('organizations.create.descriptionHint', {
              defaultValue: 'A sentence about what this organisation is for. Shown in the switcher.',
            })}
            error={touched && descriptionMissing ? t('organizations.create.descriptionRequired', { defaultValue: 'Add a short description' }) : undefined}
          >
            <TextArea
              value={description}
              onChange={(event) => setDescription(event.target.value)}
              rows={3}
              placeholder={t('organizations.create.descriptionPlaceholder', {
                defaultValue: 'What is this organisation for?',
              })}
            />
          </Field>

          <p className={styles.hint}>
            {t('organizations.create.roleHint', {
              defaultValue: 'You become the organisation’s super admin. Invite others from Permissions once it exists.',
            })}
          </p>

          <div className={styles.actions}>
            <Button type="button" variant="secondary" onClick={() => void navigate({ to: '/' })}>
              {t('cancel', { defaultValue: 'Cancel' })}
            </Button>
            <Button
              type="submit"
              variant="primary"
              loading={create.isPending}
              disabled={nameTooShort || descriptionMissing || create.isPending}
            >
              {t('organizations.create.submit', { defaultValue: 'Create organisation' })}
            </Button>
          </div>
        </form>
      )}
    </Page>
  );
}

function getStyles(theme: VyzorixTheme) {
  return {
    form: css({
      display: 'flex',
      flexDirection: 'column',
      gap: theme.spacing(2.5),
      maxWidth: 560,
    }),
    actions: css({
      display: 'flex',
      justifyContent: 'flex-end',
      gap: theme.spacing(1),
      paddingTop: theme.spacing(1),
    }),
    hint: css({
      margin: 0,
      color: theme.colors.text.secondary,
      fontSize: theme.typography.sm.fontSize,
    }),
    notice: css({
      margin: 0,
      maxWidth: 560,
      padding: theme.spacing(2),
      borderRadius: theme.shape.radius.default,
      border: `1px solid ${theme.colors.border.weak}`,
      background: theme.colors.background.secondary,
      color: theme.colors.text.secondary,
    }),
  };
}
