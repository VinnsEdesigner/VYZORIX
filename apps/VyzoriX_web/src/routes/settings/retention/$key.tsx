import { createFileRoute, Link } from '@tanstack/react-router';
import { Icon } from '@vyzorix/ui';
import { Page } from '@/ui/components/layout';
import { RetentionDetailPage } from '@/ui/pages/organization-settings/retention-detail-page';

function RetentionSettingRoute() {
  const { key } = Route.useParams();

  return (
    <Page
      title="Retention"
      subTitle="How long this organisation keeps its data"
      actions={
        <Link to="/settings" search={{ tab: 'retention' }} className="vyz-back-link">
          <Icon name="arrow-left" size="lg" />
          Organisation settings
        </Link>
      }
    >
      <RetentionDetailPage settingKey={key} />
    </Page>
  );
}

export const Route = createFileRoute('/settings/retention/$key')({
  component: RetentionSettingRoute,
});
