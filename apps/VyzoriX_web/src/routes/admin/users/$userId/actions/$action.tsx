import { createFileRoute, Link, notFound } from '@tanstack/react-router';
import { Icon, LoadingPlaceholder } from '@vyzorix/ui';
import { Page } from '@/ui/components/layout';
import { useAdminUser } from '@/hooks/admin';
import { useCurrentOrganizationId } from '@/hooks/_shared';
import { useOrganizationMembers } from '@/hooks/organization';
import { MemberActionPage, memberActionByKey } from '@/ui/pages/admin-users/member-actions';

function MemberActionRoute() {
  const { userId, action } = Route.useParams();
  const organizationId = useCurrentOrganizationId();
  const members = useOrganizationMembers(organizationId ?? undefined);
  const user = useAdminUser(userId);

  if (!memberActionByKey(action)) throw notFound();

  const member = members.data?.members?.find((m) => m.user_id === userId);
  const label = member?.user_email || user.data?.email || userId;
  const def = memberActionByKey(action);

  return (
    <Page
      title={def?.title ?? 'Member action'}
      subTitle="The member is notified, and told why"
      actions={
        <Link to="/admin/users/$userId" params={{ userId }} className="vyz-back-link">
          <Icon name="arrow-left" size="lg" />
          {label}
        </Link>
      }
    >
      {members.isPending ? (
        <LoadingPlaceholder text="Loading the membership…" />
      ) : (
        <MemberActionPage
          userId={userId}
          memberId={member?.id ?? userId}
          action={action}
          status={member?.status ?? 'active'}
          memberLabel={label}
        />
      )}
    </Page>
  );
}

export const Route = createFileRoute('/admin/users/$userId/actions/$action')({
  component: MemberActionRoute,
});
