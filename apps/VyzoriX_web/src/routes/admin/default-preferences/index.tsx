import { createFileRoute } from '@tanstack/react-router';
import { Page } from '@/ui/components/layout';
import { OrgPreferencesSurface } from '@/ui/pages/organization-settings/org-preferences-surface';

function DefaultPreferencesRoute() {
  return (
    <Page
      title="Organisation defaults"
      subTitle="The defaults every member inherits. A member's own preference wins; anything they leave unset falls back to these, and anything left unset here falls back to the system default. Changes apply to the whole organisation."
    >
      <OrgPreferencesSurface />
    </Page>
  );
}

export const Route = createFileRoute('/admin/default-preferences/')({
  component: DefaultPreferencesRoute,
});
