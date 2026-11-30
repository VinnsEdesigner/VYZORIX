import { OrgPreferencesSurface } from './org-preferences-surface';

/**
 * Organisation settings → Preferences. The panel itself lives in
 * `OrgPreferencesSurface`, which the standalone defaults page renders too, so the
 * two cannot drift.
 */
export function PreferencesPolicyTab() {
  return <OrgPreferencesSurface />;
}
