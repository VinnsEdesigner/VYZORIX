import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { css, cx } from '@emotion/css';
import { useNavigate } from '@tanstack/react-router';
import { Icon, useStyles2, type IconName, type VyzorixTheme } from '@vyzorix/ui';
import { useVyzorTranslation } from '@/hooks/i18n';
import { MIN_SEARCH_LENGTH, useSearch, type SearchResult } from '@/hooks/search';
import { useDebounce } from '@/hooks/_shared';
import { useCapabilities } from '@/hooks/_shared';
import { useDeviceSelectorStore } from '@/stores';

const RESULT_LIMIT = 12;

interface TypeMeta {
  icon: IconName;
  labelKey: string;
  to: string;
  tab?: string;
  params?: (result: SearchResult) => Record<string, string>;
}

const TYPE_META: Record<string, TypeMeta> = {
  device: { icon: 'smartphone', labelKey: 'search.typeDevice', to: '/devices' },
  member: {
    icon: 'users',
    labelKey: 'search.typeMember',
    to: '/admin/users/$userId',
    params: (result) => ({ userId: result.id }),
  },
  command: { icon: 'terminal', labelKey: 'search.typeCommand', to: '/terminal', tab: 'session' },
  event: { icon: 'activity', labelKey: 'search.typeEvent', to: '/logs', tab: 'entries' },
  update: { icon: 'box', labelKey: 'search.typeUpdate', to: '/updates', tab: 'versions' },
};

const FALLBACK_META: TypeMeta = { icon: 'search', labelKey: 'search.typeOther', to: '/' };

/**
 * Global search for the top bar. Queries `GET /v1/search`, which fans out over
 * devices, members, commands, device events and releases server-side and is
 * scoped to the active organisation by the X-Organization-ID header.
 */
export function GlobalSearch() {
  const { t } = useVyzorTranslation();
  const navigate = useNavigate();
  const capabilities = useCapabilities();
  const selectDevice = useDeviceSelectorStore((s) => s.selectDevice);

  const [query, setQuery] = useState('');
  const [open, setOpen] = useState(false);
  const [activeIndex, setActiveIndex] = useState(0);

  const debouncedQuery = useDebounce(query, 250);
  const canSearch = capabilities.can('search.read');
  const { data: results = [], isFetching } = useSearch(debouncedQuery, {
    limit: RESULT_LIMIT,
    enabled: canSearch,
  });

  const styles = useStyles2(getStyles);
  const rootRef = useRef<HTMLDivElement | null>(null);
  const inputRef = useRef<HTMLInputElement | null>(null);

  const showResults = open && debouncedQuery.trim().length >= MIN_SEARCH_LENGTH;
  const options = showResults ? results : [];

  useEffect(() => {
    setActiveIndex(0);
  }, [debouncedQuery]);

  useEffect(() => {
    if (!open) return;

    const onPointerDown = (event: MouseEvent) => {
      if (rootRef.current && !rootRef.current.contains(event.target as Node)) {
        setOpen(false);
      }
    };

    document.addEventListener('mousedown', onPointerDown);
    return () => document.removeEventListener('mousedown', onPointerDown);
  }, [open]);

  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'k') {
        event.preventDefault();
        inputRef.current?.focus();
        setOpen(true);
      }
    };

    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, []);

  const openResult = useCallback(
    (result: SearchResult) => {
      const meta = TYPE_META[result.type] ?? FALLBACK_META;

      if (result.type === 'device' || result.type === 'command' || result.type === 'event') {
        selectDevice({ id: result.id, name: result.title });
      }

      setOpen(false);
      setQuery('');
      void navigate({
        to: meta.to,
        params: meta.params?.(result),
        search: meta.tab ? { tab: meta.tab } : {},
      });
    },
    [navigate, selectDevice],
  );

  const onInputKeyDown = (event: React.KeyboardEvent<HTMLInputElement>) => {
    if (event.key === 'Escape') {
      setOpen(false);
      return;
    }
    if (event.key === 'ArrowDown') {
      event.preventDefault();
      setOpen(true);
      setActiveIndex((index) => Math.min(index + 1, Math.max(options.length - 1, 0)));
      return;
    }
    if (event.key === 'ArrowUp') {
      event.preventDefault();
      setActiveIndex((index) => Math.max(index - 1, 0));
      return;
    }
    if (event.key === 'Enter') {
      const result = options[activeIndex];
      if (result) {
        event.preventDefault();
        openResult(result);
      }
    }
  };

  const grouped = useMemo(() => {
    const counts = new Map<string, number>();
    for (const result of options) {
      counts.set(result.type, (counts.get(result.type) ?? 0) + 1);
    }
    return counts;
  }, [options]);

  if (!canSearch) {
    return null;
  }

  return (
    <div className={styles.root} ref={rootRef}>
      <div className={cx(styles.field, open && styles.fieldOpen)}>
        <Icon name="search" size="sm" />
        <input
          ref={inputRef}
          className={styles.input}
          value={query}
          onChange={(event) => {
            setQuery(event.target.value);
            setOpen(true);
          }}
          onFocus={() => setOpen(true)}
          onKeyDown={onInputKeyDown}
          placeholder={t('shell.search')}
          aria-label={t('shell.search')}
          role="combobox"
          aria-expanded={showResults}
          aria-controls="global-search-results"
          aria-autocomplete="list"
          aria-activedescendant={options[activeIndex] ? `search-option-${activeIndex}` : undefined}
        />
        {query ? (
          <button
            type="button"
            className={styles.clear}
            aria-label={t('search.clear')}
            onClick={() => {
              setQuery('');
              inputRef.current?.focus();
            }}
          >
            <Icon name="x" size="sm" />
          </button>
        ) : (
          <kbd className={styles.kbd}>⌘K</kbd>
        )}
      </div>

      {showResults ? (
        <div className={styles.panel}>
          {options.length === 0 ? (
            <p className={styles.hint}>
              {isFetching
                ? t('search.searching')
                : t('search.empty', { query: debouncedQuery.trim() })}
            </p>
          ) : (
            <ul
              id="global-search-results"
              role="listbox"
              aria-label={t('search.results')}
              className={styles.list}
            >
              {options.map((result, index) => {
                const meta = TYPE_META[result.type] ?? FALLBACK_META;
                return (
                  <li key={`${result.type}-${result.id}-${index}`}>
                    <button
                      type="button"
                      id={`search-option-${index}`}
                      role="option"
                      aria-selected={index === activeIndex}
                      className={cx(styles.option, index === activeIndex && styles.optionActive)}
                      onMouseEnter={() => setActiveIndex(index)}
                      onClick={() => openResult(result)}
                    >
                      <Icon name={meta.icon} size="sm" />
                      <span className={styles.optionBody}>
                        <span className={styles.optionTitle}>{result.title || result.id}</span>
                        {result.snippet ? (
                          <span className={styles.optionSnippet}>{result.snippet}</span>
                        ) : null}
                      </span>
                      <span className={styles.optionType}>{t(meta.labelKey)}</span>
                    </button>
                  </li>
                );
              })}
            </ul>
          )}
          {options.length > 0 ? (
            <p className={styles.footer}>
              {t('search.footer', {
                total: options.length,
                types: [...grouped.keys()]
                  .map((type) => t((TYPE_META[type] ?? FALLBACK_META).labelKey))
                  .join(', '),
              })}
            </p>
          ) : null}
        </div>
      ) : null}
    </div>
  );
}

function getStyles(theme: VyzorixTheme) {
  return {
    root: css({
      position: 'relative',
      flex: '1 1 240px',
      minWidth: 0,
      maxWidth: 520,
      [theme.breakpoints.down('sm')]: {
        flexBasis: 0,
      },
    }),
    field: css({
      display: 'flex',
      alignItems: 'center',
      gap: theme.spacing(1),
      height: 34,
      padding: `0 ${theme.spacing(1.5)}`,
      borderRadius: theme.shape.radius.default,
      border: `1px solid ${theme.colors.border.weak}`,
      background: theme.colors.background.secondary,
      color: theme.colors.text.secondary,
    }),
    fieldOpen: css({
      borderColor: theme.colors.border.strong,
      background: theme.colors.background.primary,
    }),
    input: css({
      flex: 1,
      minWidth: 0,
      border: 'none',
      outline: 'none',
      background: 'transparent',
      color: theme.colors.text.primary,
      font: 'inherit',
      '&::placeholder': { color: theme.colors.text.disabled },
    }),
    clear: css({
      display: 'inline-flex',
      alignItems: 'center',
      border: 'none',
      background: 'transparent',
      color: theme.colors.text.secondary,
      cursor: 'pointer',
      padding: 0,
    }),
    kbd: css({
      fontSize: theme.typography.size.sm,
      color: theme.colors.text.disabled,
      border: `1px solid ${theme.colors.border.weak}`,
      borderRadius: theme.shape.radius.sm,
      padding: '0 4px',
      [theme.breakpoints.down('md')]: {
        display: 'none',
      },
    }),
    panel: css({
      position: 'absolute',
      top: 'calc(100% + 4px)',
      left: 0,
      right: 0,
      zIndex: theme.zIndex.dropdown,
      background: theme.colors.background.primary,
      border: `1px solid ${theme.colors.border.weak}`,
      borderRadius: theme.shape.radius.default,
      boxShadow: theme.shadows.z2,
      overflow: 'hidden',
      // On a phone the field itself is only a few dozen pixels wide (the org
      // picker and the account button share the row), so anchor the panel to the
      // viewport instead of the field or the results are unreadable.
      [theme.breakpoints.down('sm')]: {
        position: 'fixed',
        top: 56,
        left: theme.spacing(1),
        right: theme.spacing(1),
        maxHeight: '60vh',
        overflowY: 'auto',
      },
    }),
    list: css({
      listStyle: 'none',
      margin: 0,
      padding: theme.spacing(0.5),
      maxHeight: 360,
      overflowY: 'auto',
    }),
    option: css({
      display: 'flex',
      alignItems: 'center',
      gap: theme.spacing(1.5),
      width: '100%',
      padding: theme.spacing(1),
      border: 'none',
      borderRadius: theme.shape.radius.sm,
      background: 'transparent',
      color: theme.colors.text.primary,
      textAlign: 'left',
      cursor: 'pointer',
    }),
    optionActive: css({
      background: theme.colors.background.secondary,
    }),
    optionBody: css({
      display: 'flex',
      flexDirection: 'column',
      minWidth: 0,
      flex: 1,
    }),
    optionTitle: css({
      overflow: 'hidden',
      textOverflow: 'ellipsis',
      whiteSpace: 'nowrap',
    }),
    optionSnippet: css({
      fontSize: theme.typography.size.sm,
      color: theme.colors.text.secondary,
      overflow: 'hidden',
      textOverflow: 'ellipsis',
      whiteSpace: 'nowrap',
    }),
    optionType: css({
      fontSize: theme.typography.size.sm,
      color: theme.colors.text.disabled,
      textTransform: 'uppercase',
      letterSpacing: '0.04em',
    }),
    hint: css({
      margin: 0,
      padding: theme.spacing(2),
      textAlign: 'center',
      color: theme.colors.text.secondary,
      fontSize: theme.typography.size.sm,
    }),
    footer: css({
      margin: 0,
      padding: `${theme.spacing(1)} ${theme.spacing(2)}`,
      borderTop: `1px solid ${theme.colors.border.weak}`,
      color: theme.colors.text.disabled,
      fontSize: theme.typography.size.sm,
    }),
  };
}
