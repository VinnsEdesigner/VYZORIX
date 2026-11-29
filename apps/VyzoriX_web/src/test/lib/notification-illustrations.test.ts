import { describe, it, expect } from 'vitest';
import { readFileSync } from 'node:fs';
import { emptyStateAvatar } from '@/lib/avatar';

describe('notification illustrations', () => {
  const kinds = ['notificationInbox', 'notificationDevices', 'notificationFiltered'] as const;

  it('renders a data-uri image for every notification kind', () => {
    for (const kind of kinds) {
      const uri = emptyStateAvatar(kind, 160);
      expect(uri.startsWith('data:image/svg+xml')).toBe(true);
      expect(uri.length).toBeGreaterThan(200);
    }
  });

  it('gives each kind a different picture', () => {
    const uris = kinds.map((kind) => emptyStateAvatar(kind, 160));
    expect(new Set(uris).size).toBe(uris.length);
  });

  it('does not reuse a picture from the general empty-state family', () => {
    const general = ['sources', 'resources', 'activity', 'overview'] as const;
    const notification = kinds.map((kind) => emptyStateAvatar(kind, 160));

    for (const kind of general) {
      expect(notification).not.toContain(emptyStateAvatar(kind, 160));
    }
  });

  it('uses a drawn-character style, not an abstract mark', () => {
    const humanStyles = ['adventurer', 'avataaars', 'bigSmile'];
    const source = readFileSync('src/lib/avatar/empty-state-avatar.ts', 'utf8');

    const notificationBlock = source.slice(source.indexOf('notificationInbox:'));

    for (const kind of ['notificationInbox', 'notificationDevices', 'notificationFiltered'] as const) {
      const line = notificationBlock.split('\n').find((row) => row.includes(`${kind}:`)) ?? '';
      expect(humanStyles.some((style) => line.includes(`style: ${style}`))).toBe(true);
    }
  });
});
