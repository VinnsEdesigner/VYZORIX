import { createFileRoute, Link, notFound } from '@tanstack/react-router';
import { Icon } from '@vyzorix/ui';
import { Page } from '@/ui/components/layout';
import { capabilityBySlug } from '@/hooks/organization';
import { CapabilityDetailPage } from '@/ui/pages/organization-settings/capability-detail-page';

function CapabilityRoute() {
  const { slug } = Route.useParams();
  const capability = capabilityBySlug(slug);

  if (!capability) throw notFound();

  return (
    <Page
      title="Capability"
      subTitle="When this capability is available to the organisation"
      actions={
        <Link to="/settings" search={{ tab: 'capabilities' }} className="vyz-back-link">
          <Icon name="arrow-left" size="lg" />
          Organisation settings
        </Link>
      }
    >
      <CapabilityDetailPage action={capability.action} />
    </Page>
  );
}

export const Route = createFileRoute('/settings/capabilities/$slug')({
  params: {
    parse: (params) => {
      if (!capabilityBySlug(params.slug)) throw notFound();
      return { slug: params.slug };
    },
  },
  component: CapabilityRoute,
});
