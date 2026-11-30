import { createFileRoute } from '@tanstack/react-router';
import { CreateOrganizationPage } from '@/ui/pages/organizations/create-organization-page';

function NewOrganizationRoute() {
  return <CreateOrganizationPage />;
}

export const Route = createFileRoute('/organizations/new')({
  component: NewOrganizationRoute,
});
