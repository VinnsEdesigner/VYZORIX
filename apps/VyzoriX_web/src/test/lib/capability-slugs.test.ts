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
    expect(capabilityBySlug('terminal')?.action).toBe('shell.execute');
    expect(capabilityBySlug('commands')?.action).toBe('command.execute');
    expect(capabilityBySlug('usb')?.action).toBe('usb.attach');
    expect(capabilityBySlug('app-hosting')?.action).toBe('device.deploy');
  });

  it('still resolves by action, because policy keys are actions', () => {
    expect(capabilityByAction('shell.execute')?.slug).toBe('terminal');
    expect(capabilityByAction('device.deploy')?.slug).toBe('app-hosting');
  });

  it('returns nothing for an unknown slug or action', () => {
    expect(capabilityBySlug('shell.execute')).toBeUndefined();
    expect(capabilityBySlug('nope')).toBeUndefined();
    expect(capabilityByAction('nope')).toBeUndefined();
  });
});
