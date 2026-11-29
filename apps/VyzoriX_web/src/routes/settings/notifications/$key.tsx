import { createFileRoute, Link } from '@tanstack/react-router';
import { Icon } from '@vyzorix/ui';
import { Page } from '@/ui/components/layout';
import { NotificationDetailPage } from '@/ui/pages/organization-settings/notification-detail-page';

function NotificationSettingRoute() {
  const { key } = Route.useParams();

  return (
    <Page
      title="Notifications"
      subTitle="What this organisation delivers, and on which channels"
      actions={
        <Link to="/settings" search={{ tab: 'notifications' }} className="vyz-back-link">
          <Icon name="arrow-left" size="lg" />
          Organisation settings
        </Link>
      }
    >
      <NotificationDetailPage settingKey={key} />
    </Page>
  );
}

export const Route = createFileRoute('/settings/notifications/$key')({
  component: NotificationSettingRoute,
});
