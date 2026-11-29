import { createFileRoute, Link } from '@tanstack/react-router';
import { Icon } from '@vyzorix/ui';
import { Page } from '@/ui/components/layout';
import { NotificationHistoryPage } from '@/ui/pages/profile/notification-history-page';

function NotificationsRoute() {
  return (
    <Page
      title="Notification history"
      subTitle="Every notification sent to you, and whether it was delivered"
      actions={

        <Link to="/notifications/devices" className="vyz-back-link">
          <Icon name="smartphone" size="lg" />
          Device notifications
        </Link>
      }
    >
      <NotificationHistoryPage />
    </Page>
  );
}

export const Route = createFileRoute('/notifications/')({
  component: NotificationsRoute,
});
