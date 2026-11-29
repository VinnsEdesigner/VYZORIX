import { getGetAuthGithubUrl } from '@/generated-rq/auth/auth-session';

export function useAuthorizeProvider() {
  const authorizeGithub = (redirectUrl?: string) => {
    window.location.assign(getGetAuthGithubUrl(redirectUrl ? { redirect_url: redirectUrl } : undefined));
  };

  return { authorizeGithub };
}
