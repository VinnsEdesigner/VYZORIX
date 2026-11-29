import { describe, it, expect } from 'vitest';
import { render, waitFor } from '@testing-library/react';
import { RouterProvider, createRouter, createMemoryHistory } from '@tanstack/react-router';
import { QueryClientProvider } from '@tanstack/react-query';
import { ThemeContext, getThemeById } from '@vyzorix/ui';
import { routeTree } from '@/routeTree.gen';
import { createTestQueryClient } from '@/test/helpers/render-hook';

describe('member action route', () => {
  it('renders the action page rather than the member detail page', async () => {
    const router = createRouter({
      routeTree,
      history: createMemoryHistory({ initialEntries: ['/admin/users/u-1/actions/suspend'] }),
    });

    render(
      <QueryClientProvider client={createTestQueryClient()}>
        <ThemeContext.Provider value={getThemeById('vyzorix-dark')}>
          <RouterProvider router={router} />
        </ThemeContext.Provider>
      </QueryClientProvider>,
    );

    await waitFor(() => {
      expect(router.state.matches.map((m) => m.routeId)).toContain(
        '/admin/users/$userId/actions/$action',
      );
    });

    expect(router.state.matches.map((m) => m.routeId)).not.toContain('/admin/users/$userId');
  });
});
