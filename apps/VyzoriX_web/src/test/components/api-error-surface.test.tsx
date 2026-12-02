import { describe, it, expect } from 'vitest';
import { render, screen } from '@testing-library/react';
import { RouterProvider, createRouter, createRootRoute, createMemoryHistory } from '@tanstack/react-router';
import { ThemeContext, getThemeById } from '@vyzorix/ui';
import { ApiErrorSurface } from '@/ui/components/shared/api-error-surface';

function renderSurface(error: unknown) {
  const rootRoute = createRootRoute({
    component: () => <ApiErrorSurface title="Could not load the resource" error={error} />,
  });
  const router = createRouter({
    routeTree: rootRoute,
    history: createMemoryHistory({ initialEntries: ['/'] }),
  });

  return render(
    <ThemeContext.Provider value={getThemeById('dark')}>
      <RouterProvider router={router} />
    </ThemeContext.Provider>,
  );
}

describe('ApiErrorSurface', () => {
  it('shows the MFA policy surface for AUTH_MFA_REQUIRED', async () => {
    renderSurface({ code: 'AUTH_MFA_REQUIRED', statusCode: 403, message: 'multi-factor authentication must be enrolled for this organisation' });

    expect(await screen.findByText('Two-factor authentication required')).toBeInTheDocument();
    expect(await screen.findByRole('button', { name: 'Set up two-factor authentication' })).toBeInTheDocument();
  });

  it('shows the server message for a permission denial', async () => {
    renderSurface({ code: 'AUTHZ_INSUFFICIENT_PERMISSIONS', statusCode: 403, message: 'you need members.read to view the roster' });

    expect(await screen.findByText('Not permitted')).toBeInTheDocument();
    expect(await screen.findByText('you need members.read to view the roster')).toBeInTheDocument();
  });

  it('shows a connection message for a transport failure', async () => {
    renderSurface({ code: 'internal_error', statusCode: 0, message: 'Network Error' });

    expect(await screen.findByText('Could not reach the server')).toBeInTheDocument();
  });
});
