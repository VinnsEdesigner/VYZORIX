import { describe, it, expect, beforeEach } from 'vitest';
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { QueryClientProvider } from '@tanstack/react-query';
import { ThemeContext, getThemeById } from '@vyzorix/ui';
import { http, HttpResponse } from 'msw';
import { setupIntegrationTest } from '../helpers/integration-test-setup';
import { createTestQueryClient } from '../helpers/render-hook';
import { useAuthStore } from '@/stores';
import { InviteMemberModal } from '@/ui/components/shared/invite-member-modal';

const { server } = setupIntegrationTest();

function renderModal() {
  return render(
    <QueryClientProvider client={createTestQueryClient()}>
      <ThemeContext.Provider value={getThemeById('dark')}>
        <InviteMemberModal organizationId="org-1" onDismiss={() => undefined} />
      </ThemeContext.Provider>
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  useAuthStore.setState({ isAuthenticated: true, organizationId: 'org-1' } as never);
});

describe('invite member modal', () => {
  it('requires a note before an invitation can be sent', async () => {
    renderModal();

    const submit = screen.getByRole('button', { name: 'Send invitation' });
    expect(submit).toBeDisabled();

    fireEvent.change(screen.getAllByRole('textbox')[0]!, { target: { value: 'new@example.com' } });
    expect(submit).toBeDisabled();

    fireEvent.change(screen.getByPlaceholderText('Why are you inviting them?'), {
      target: { value: 'They are joining the platform team.' },
    });
    expect(submit).not.toBeDisabled();
  });

  it('sends the note with the invitation', async () => {
    let body: Record<string, unknown> | null = null;
    server.use(
      http.post(/\/invitations$/, async ({ request }) => {
        body = (await request.json()) as Record<string, unknown>;
        return HttpResponse.json({ id: 'invite-1' }, { status: 201 });
      }),
    );

    renderModal();

    fireEvent.change(screen.getAllByRole('textbox')[0]!, { target: { value: 'new@example.com' } });
    fireEvent.change(screen.getByPlaceholderText('Why are you inviting them?'), {
      target: { value: 'They are joining the platform team.' },
    });

    await act(async () => {
      fireEvent.click(screen.getByRole('button', { name: 'Send invitation' }));
    });

    await waitFor(() => expect(body).not.toBeNull());
    expect(body).toMatchObject({
      organizationId: 'org-1',
      email: 'new@example.com',
      notes: 'They are joining the platform team.',
    });
  });
});
