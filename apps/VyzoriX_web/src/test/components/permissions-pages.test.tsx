import { describe, it, expect, beforeEach } from 'vitest';
import { render, screen, fireEvent, waitFor } from '@testing-library/react';
import { http, HttpResponse } from 'msw';
import { QueryClientProvider } from '@tanstack/react-query';
import { ThemeContext, getThemeById } from '@vyzorix/ui';
import { authContext } from '@vyzorix/api-client';
import { setupIntegrationTest } from '../helpers/integration-test-setup';
import { createTestQueryClient } from '../helpers/render-hook';
import { resetPermissionsStore } from '../msw/vyzor-msw-handlers-permissions';
import {
  TEST_ADMIN_ID,
  TEST_ORG_ID,
} from '../fixtures/permissions-fixtures';
import { useAuthStore } from '@/stores';
import { MembersTab } from '@/ui/pages/permissions/members-tab';
import { ReviewTab } from '@/ui/pages/permissions/review-tab';
import { AuditTab } from '@/ui/pages/permissions/audit-tab';
import { pageTabs, appNav } from '@/ui/components/layout/app-nav';

const { server } = setupIntegrationTest();

const ADMIN_GRANTS = [
  'members.read:org:*',
  'members.write:org:*',
  'members.delete:org:*',
  'audit.read:org:*',
  'device.read:devices:*',
];

function capabilitiesHandler(grants: string[] = ADMIN_GRANTS) {
  return http.get(/me\/capabilities/, () =>
    HttpResponse.json({ personal: [], instance: [], org: grants, instance_role: 'none' }),
  );
}

function seedAdmin(role = 'super_admin') {
  authContext.setFromMeResponse({
    id: TEST_ADMIN_ID,
    email: 'oscar@acme.io',
    name: 'Oscar Porter',
    organizations: [{ id: TEST_ORG_ID, name: 'Acme', role }],
    selected_organization: { id: TEST_ORG_ID, name: 'Acme', role },
  });
  useAuthStore.setState({
    isAuthenticated: true,
    organizationId: TEST_ORG_ID,
    user: {
      id: TEST_ADMIN_ID,
      name: 'Oscar Porter',
      email: 'oscar@acme.io',
      needs_organization: false,
      organizations: [{ id: TEST_ORG_ID, name: 'Acme', role }],
    },
  } as never);
}

function renderWithProviders(ui: React.ReactNode) {
  return render(
    <QueryClientProvider client={createTestQueryClient()}>
      <ThemeContext.Provider value={getThemeById('dark')}>{ui}</ThemeContext.Provider>
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  resetPermissionsStore();
  seedAdmin();
});

describe('permissions page registry', () => {
  it('has only Members, Review and Audit tabs', () => {
    expect(pageTabs['/permissions']?.map((tab) => tab.id)).toEqual(['members', 'review', 'audit']);
  });

  it('does not contain the removed invitations nav child', () => {
    const permissions = appNav.flatMap((section) => section.items).find((item) => item.id === 'permissions');
    expect(permissions?.children?.map((child) => child.id)).toEqual(['members', 'review', 'audit']);
    expect(permissions?.requires).toEqual(['members.read', 'audit.read']);
  });
});

describe('MembersTab', () => {
  it('renders members, MFA state, suspended state and stats', async () => {
    server.use(capabilitiesHandler());
    renderWithProviders(<MembersTab organizationId={TEST_ORG_ID} />);

    expect(await screen.findByText('Sam Okafor')).toBeInTheDocument();
    expect(screen.getByText('Oscar Porter')).toBeInTheDocument();
    expect(screen.getByText('Dana Feld')).toBeInTheDocument();
    expect(screen.getByText('Suspended')).toBeInTheDocument();
    expect(screen.getByText('Without MFA')).toBeInTheDocument();
    expect(screen.getByText('Pending invites')).toBeInTheDocument();
  });

  it('filters by status and by search', async () => {
    server.use(capabilitiesHandler());
    renderWithProviders(<MembersTab organizationId={TEST_ORG_ID} />);
    await screen.findByText('Sam Okafor');

    fireEvent.click(screen.getByRole('radio', { name: 'Suspended' }));
    expect(screen.queryByText('Sam Okafor')).not.toBeInTheDocument();
    expect(screen.getByText('Dana Feld')).toBeInTheDocument();

    fireEvent.click(screen.getByRole('radio', { name: 'All' }));
    fireEvent.change(screen.getByRole('searchbox'), { target: { value: 'oscar' } });
    await waitFor(() => expect(screen.queryByText('Dana Feld')).not.toBeInTheDocument());
    expect(screen.getByText('Oscar Porter')).toBeInTheDocument();
  });

  it('disables member actions on the caller and on equal-or-higher roles', async () => {
    server.use(capabilitiesHandler());
    renderWithProviders(<MembersTab organizationId={TEST_ORG_ID} />);
    await screen.findByText('Sam Okafor');

    const buttons = screen.getAllByRole('button', { name: 'Change role' });
    expect(buttons[0]).toBeDisabled();
    expect(buttons[1]).not.toBeDisabled();
  });

  it('opens the change-role dialog for a manageable member', async () => {
    server.use(capabilitiesHandler());
    renderWithProviders(<MembersTab organizationId={TEST_ORG_ID} />);
    await screen.findByText('Sam Okafor');

    fireEvent.click(screen.getAllByRole('button', { name: 'Change role' })[1]);
    expect(await screen.findByRole('dialog', { name: 'Change role' })).toBeInTheDocument();
    expect(screen.getByText('The new role takes effect immediately.')).toBeInTheDocument();
  });

  it('hides the invite action without members.write', async () => {
    server.use(capabilitiesHandler(['members.read:org:*', 'audit.read:org:*']));
    renderWithProviders(<MembersTab organizationId={TEST_ORG_ID} />);
    await screen.findByText('Sam Okafor');
    expect(screen.queryByRole('button', { name: 'Invite member' })).not.toBeInTheDocument();
  });
});

describe('ReviewTab', () => {
  it('renders the server-derived role matrix and action sets', async () => {
    server.use(capabilitiesHandler());
    renderWithProviders(<ReviewTab organizationId={TEST_ORG_ID} />);

    expect(await screen.findByText('Role capabilities')).toBeInTheDocument();
    expect(screen.getByRole('columnheader', { name: 'Super admin' })).toBeInTheDocument();
    expect(screen.getByLabelText('device.read granted admin')).toBeInTheDocument();
    expect(screen.getByLabelText('device.delete not granted viewer')).toBeInTheDocument();
    expect(screen.getByText('Manage devices')).toBeInTheDocument();
    expect(screen.getByText('Manage members')).toBeInTheDocument();
  });
});

describe('AuditTab', () => {
  it('renders access entries and opens the detail drawer', async () => {
    server.use(capabilitiesHandler());
    renderWithProviders(<AuditTab organizationId={TEST_ORG_ID} />);

    expect(await screen.findByText('Changed the role of sam@acme.io')).toBeInTheDocument();
    expect(screen.getByText('Suspended dana@acme.io')).toBeInTheDocument();
    expect(screen.getByText('Invited ravi@acme.io')).toBeInTheDocument();

    fireEvent.click(screen.getAllByRole('button', { name: 'View' })[0]);
    expect(await screen.findByRole('dialog', { name: 'Changed the role of sam@acme.io' })).toBeInTheDocument();
    expect(screen.getByText('203.0.113.7')).toBeInTheDocument();
    expect(screen.getByText('sam@acme.io')).toBeInTheDocument();
  });

  it('filters audit entries by actor search', async () => {
    server.use(capabilitiesHandler());
    renderWithProviders(<AuditTab organizationId={TEST_ORG_ID} />);
    await screen.findByText('Changed the role of sam@acme.io');

    fireEvent.change(screen.getByRole('searchbox'), { target: { value: 'dana' } });
    await waitFor(() => expect(screen.queryByText('Member role changed')).not.toBeInTheDocument());
    expect(screen.getByText('Suspended dana@acme.io')).toBeInTheDocument();
  });
});
