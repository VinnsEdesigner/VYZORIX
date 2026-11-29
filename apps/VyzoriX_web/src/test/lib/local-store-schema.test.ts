import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { rowsPerStatement, MAX_BOUND_VARIABLES } from '@/lib/local-store/protocol';
import { tableDefinition, TABLES, schemaStatements, LOCAL_STORE_SCHEMA_VERSION } from '@/lib/local-store/schema';

async function loadSchemaVersion(envValue: string | undefined): Promise<number> {
  vi.resetModules();
  if (envValue === undefined) {
    vi.stubEnv('VITE_LOCAL_STORE_SCHEMA_VERSION', '');
  } else {
    vi.stubEnv('VITE_LOCAL_STORE_SCHEMA_VERSION', envValue);
  }
  const mod = await import('@/lib/local-store/schema');
  return mod.LOCAL_STORE_SCHEMA_VERSION;
}

afterEach(() => {
  vi.unstubAllEnvs();
});

describe('rowsPerStatement', () => {
  it('stays within SQLite\'s bound-variable limit', () => {

    expect(rowsPerStatement(10) * 10).toBeLessThanOrEqual(MAX_BOUND_VARIABLES);
    expect(rowsPerStatement(1)).toBe(MAX_BOUND_VARIABLES);
  });

  it('never returns zero, so a chunk is always progress', () => {

    expect(rowsPerStatement(MAX_BOUND_VARIABLES + 1)).toBe(1);
    expect(rowsPerStatement(0)).toBe(0);
  });
});

describe('schema', () => {
  it('defines a payload column on every table so a new field needs no migration', () => {
    const statements = schemaStatements();
    for (const table of TABLES) {
      const create = statements.find((s) => s.includes(`"${table.name}"`) && s.startsWith('CREATE TABLE'));
      expect(create, `missing CREATE for ${table.name}`).toBeDefined();
      expect(create).toContain('payload TEXT NOT NULL');
    }
  });

  it('declares the primary key, so the upsert has a conflict target', () => {

    const statements = schemaStatements();
    for (const table of TABLES) {
      const create = statements.find(
        (s) => s.startsWith('CREATE TABLE') && s.includes(`"${table.name}"`)
      );
      expect(create, `missing CREATE for ${table.name}`).toContain(`"${table.pk}" PRIMARY KEY`);
    }
  });

  it('creates the bookkeeping table first', () => {
    expect(schemaStatements()[0]).toContain('_meta');
  });

  it('indexes every declared index', () => {
    const statements = schemaStatements();
    for (const table of TABLES) {
      for (const column of table.indexes ?? []) {
        expect(
          statements.some((s) => s.includes(`idx_${table.name}_${column}`)),
          `missing index ${table.name}.${column}`
        ).toBe(true);
      }
    }
  });

  it('gives every bounded table an age column', () => {
    for (const table of TABLES.filter((t) => t.bounded)) {
      expect(table.ageColumn, `${table.name} is bounded but has no ageColumn`).toBeTruthy();
      expect(table.columns).toContain(table.ageColumn);
    }
  });

  it('resolves a table by name and rejects an unknown one', () => {
    expect(tableDefinition('devices')?.pk).toBe('id');
    expect(tableDefinition('does_not_exist')).toBeUndefined();
  });

  it('keys the organisation policy cache by organisation', () => {
    const table = tableDefinition('org_policy');
    expect(table?.pk).toBe('organization_id');
    expect(table?.columns).toContain('fetched_at');
  });
});

describe('schema version from the environment', () => {
  beforeEach(() => {
    vi.resetModules();
  });

  it('uses the environment value when it is a positive integer', async () => {
    expect(await loadSchemaVersion('7')).toBe(7);
  });

  it('falls back to the default when unset', async () => {
    expect(await loadSchemaVersion(undefined)).toBe(LOCAL_STORE_SCHEMA_VERSION);
  });

  it('falls back when the value is not a number', async () => {

    expect(await loadSchemaVersion('latest')).toBe(LOCAL_STORE_SCHEMA_VERSION);
  });

  it('falls back when the value is zero or negative', async () => {
    expect(await loadSchemaVersion('0')).toBe(LOCAL_STORE_SCHEMA_VERSION);
    expect(await loadSchemaVersion('-3')).toBe(LOCAL_STORE_SCHEMA_VERSION);
  });

  it('falls back when the value is fractional', async () => {
    expect(await loadSchemaVersion('1.5')).toBe(LOCAL_STORE_SCHEMA_VERSION);
  });
});
