import { css } from '@emotion/css';
import { Alert, Card, InfoBox, LoadingPlaceholder, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { useCapabilities } from '@/hooks/_shared/use-capabilities';
import { useOrgPreferences, useUpdateOrgPreferences } from '@/hooks/preferences';
import { PreferencesForm } from '@/ui/components/preferences';

function getStyles(theme: VyzorixTheme) {
  return {
    wrap: css({ display: 'flex', flexDirection: 'column', gap: theme.spacing(2) }),
  };
}

export function PreferencesPolicyTab() {
  const styles = useStyles2(getStyles);
  const { preferences, isLoading, isError } = useOrgPreferences();
  const { save, isSaving, isError: isSaveError } = useUpdateOrgPreferences();
  const { can, isLoading: capsLoading } = useCapabilities();

  const canWrite = can('settings.write', 'org:*');
  const readOnly = !capsLoading && !canWrite;

  if (isLoading) return <LoadingPlaceholder text="Loading the organisation defaults…" />;
  if (isError) return <Alert title="Could not load the organisation defaults" severity="error" />;

  return (
    <div className={styles.wrap}>
      {readOnly ? (
        <InfoBox title="Read only">
          These are the defaults every member inherits. Changing them requires the settings.write
          permission.
        </InfoBox>
      ) : null}

      <Card heading="Defaults">
        <PreferencesForm
          scope="org"
          preferences={preferences}
          isLoading={isLoading}
          isSaving={isSaving}
          isError={isError}
          isSaveError={isSaveError}
          onSave={save}
          savedMessage="Every member now inherits these defaults until they set their own."
        />
      </Card>
    </div>
  );
}
