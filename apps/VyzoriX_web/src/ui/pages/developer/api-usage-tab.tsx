import { css } from '@emotion/css';
import { useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { Page } from '@/ui/components/layout';
import { CodeBlock } from '@/ui/components/shared/code-block';
import { SectionCard } from '@/ui/components/shared/section';

export function ApiUsageTab() {
  const styles = useStyles2(getStyles);
  const origin = typeof window === 'undefined' ? 'https://your-vyzorix-host' : window.location.origin;

  return (
    <Page title="API" subTitle="How a personal key reaches your account and an organisation">
      <div className={styles.usage}>
        <SectionCard title="Account access" subTitle="A key authenticates as its owner.">
          <p className={styles.bodyText}>
            Read account endpoints with the key, and use a write key for profile and settings updates. Key
            management, sessions, MFA and Slack link-up stay session-only.
          </p>
          <CodeBlock
            language="shellscript"
            code={`# Account profile
curl -H "X-API-Key: $VYZORIX_API_KEY" \\
  ${origin}/v1/auth/me

# Organisations the owner belongs to
curl -H "X-API-Key: $VYZORIX_API_KEY" \\
  ${origin}/v1/organizations`}
          />
        </SectionCard>

        <SectionCard title="Organisation resources" subTitle="Name the organisation per request.">
          <p className={styles.bodyText}>
            A personal key carries no organisation. Send <code>X-Organization-ID</code> (or{' '}
            <code>?organization_id=</code>) and the server checks the owner's membership, role and time-boxed
            grants. A viewer with a granted <code>members.read</code> elevation can read the roster; without the
            grant the same key receives 403.
          </p>
          <CodeBlock
            language="shellscript"
            code={`curl -H "X-API-Key: $VYZORIX_API_KEY" \\
  -H "X-Organization-ID: $VYZORIX_ORG_ID" \\
  ${origin}/v1/devices`}
          />
        </SectionCard>

        <SectionCard title="Request signing" subTitle="API-key requests carry an HMAC signature.">
          <p className={styles.bodyText}>
            Sign each request with the key's signing secret: the SHA-512 hex digest of the full key. The
            canonical string is method, path, nonce, epoch-millis timestamp and body, joined by newlines.
          </p>
          <CodeBlock
            language="text"
            code={`X-Vyzorix-Timestamp: <epoch-ms>
X-Vyzorix-Nonce: <uuid>
X-Vyzorix-Signature: base64(HMAC-SHA512(signing_secret, canonical))

canonical = METHOD + "\\n" + PATH + "\\n" + NONCE + "\\n" + TIMESTAMP + "\\n" + BODY`}
          />
        </SectionCard>

        <SectionCard title="Scopes" subTitle="The key is a ceiling, not a role.">
          <p className={styles.bodyText}>
            Read allows GET and HEAD. Write adds POST, PUT and PATCH. Admin adds DELETE. The key never widens what
            the owner may do: organisation routes still require the role default or a live grant.
          </p>
        </SectionCard>
      </div>
    </Page>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  usage: css({
    display: 'flex',
    flexDirection: 'column',
    gap: theme.spacing(3),
    '& h2': {
      fontSize: theme.typography.xl.fontSize,
      fontWeight: 600,
    },
    '& header span': {
      fontSize: theme.typography.base.fontSize,
      fontWeight: theme.typography.fontWeightMedium,
    },
  }),
  bodyText: css({
    margin: 0,
    color: theme.colors.text.primary,
    fontSize: theme.typography.base.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
    lineHeight: 1.7,
  }),
});
