import { createFileRoute, Link } from '@tanstack/react-router';
import { Icon } from '@vyzorix/ui';
import { Page } from '@/ui/components/layout';
import { MembershipDetailPage } from '@/ui/pages/organization-settings/membership-detail-page';

function MembershipSettingRoute() {
  const { key } = Route.useParams();

  return (
    <Page
      title="Membership"
      subTitle="A rule this organisation applies to its members"
      actions={
        <Link to="/settings" search={{ tab: 'membership' }} className="vyz-back-link">
          <Icon name="arrow-left" size="lg" />
          Organisation settings
        </Link>
      }
    >
      <MembershipDetailPage settingKey={key} />
    </Page>
  );
}

export const Route = createFileRoute('/settings/membership/$key')({
  component: MembershipSettingRoute,
});
