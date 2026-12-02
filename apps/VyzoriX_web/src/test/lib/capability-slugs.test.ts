import { describe, it, expect } from 'vitest';
import { CAPABILITY_UI, capabilityByAction, capabilityBySlug } from '@/hooks/organization';

describe('capability slugs', () => {
  it('gives every capability a slug', () => {
    for (const capability of CAPABILITY_UI) {
      expect(capability.slug.length).toBeGreaterThan(0);
    }
  });

  it('keeps slugs unique, so a route resolves to one capability', () => {
    const slugs = CAPABILITY_UI.map((capability) => capability.slug);
    expect(new Set(slugs).size).toBe(slugs.length);
  });

  it('never puts a dot in a slug, because a dot reads as a file extension', () => {
    for (const capability of CAPABILITY_UI) {
      expect(capability.slug).not.toContain('.');
    }
  });

  it('resolves a slug to the capability whose action it guards', () => {
    expect(capabilityBySlug('terminal')?.action).toBe('devices.shell.write');
    expect(capabilityBySlug('commands')?.action).toBe('devices.commands.write');
    expect(capabilityBySlug('usb')?.action).toBe('devices.usb.write');
    expect(capabilityBySlug('device-notifications')?.action).toBe('devices.notifications.read');
  });

  it('still resolves by action, because policy keys are actions', () => {
    expect(capabilityByAction('devices.shell.write')?.slug).toBe('terminal');
    expect(capabilityByAction('devices.notifications.read')?.slug).toBe('device-notifications');
  });

  it('returns nothing for an unknown slug or action', () => {
    expect(capabilityBySlug('shell.execute')).toBeUndefined();
    expect(capabilityBySlug('nope')).toBeUndefined();
    expect(capabilityByAction('nope')).toBeUndefined();
  });
});
