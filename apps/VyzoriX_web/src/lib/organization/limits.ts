/**
 * Organisation limits, mirroring the server constants in
 * internal/application/organization/organization_service.go. The server is the
 * authority; these exist so the UI can hide actions that would be rejected.
 */

/** MaxCreatedOrgsPerUser — how many organisations one user may create. */
export const MAX_CREATED_ORGS = 2;

/** MaxActiveMembershipsPerUser — how many organisations a user may be in. */
export const MAX_ACTIVE_MEMBERSHIPS = 5;
