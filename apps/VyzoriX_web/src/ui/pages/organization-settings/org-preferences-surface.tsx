import { Card, InfoBox, LoadingPlaceholder } from '@vyzorix/ui';
import { useCapabilities } from '@/hooks/_shared/use-capabilities';
import { useOrgPreferences, useUpdateOrgPreferences } from '@/hooks/preferences';
import { PreferencesForm } from '@/ui/components/preferences';
import { PolicyLoadError } from './policy-surfaces';

/**
 * The organisation's inheritable preference defaults.
 *
 * There used to be three copies of this panel — the organisation settings tab,
 * a standalone "Organisation defaults" page, and the account-menu entry that
 * pointed at it. They drifted. This is now the only implementation; both routes
 * render it, so a change lands everywhere or nowhere.
 */
export function OrgPreferencesSurface() {
  const { preferences, isLoading, isError, refetch } = useOrgPreferences();
  const { save, isSaving, isError: isSaveError } = useUpdateOrgPreferences();
  const { can, isLoading: capsLoading } = useCapabilities();

  const canWrite = can('settings.write', 'org:*');
  const readOnly = !capsLoading && !canWrite;

  if (isLoading) return <LoadingPlaceholder text="Loading the organisation defaults…" />;
  if (isError) return <PolicyLoadError subject="organisation defaults" onRetry={() => void refetch()} />;

  return (
    <>
      {readOnly ? <InfoBox title="Read only">You can only see the defaults every member inherits.</InfoBox> : null}

      <Card heading="Defaults">
        <PreferencesForm
          scope="org"
          readOnly={readOnly}
          preferences={preferences}
          isLoading={isLoading}
          isSaving={isSaving}
          isError={isError}
          isSaveError={isSaveError}
          onSave={save}
          savedMessage="Every member now inherits these defaults until they set their own."
        />
      </Card>
    </>
  );
}
