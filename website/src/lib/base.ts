// The base path this build is served from: '/' for the live site and
// '/versions/<id>/' for a historical copy. Every internal link the site writes
// goes through withBase, so a versioned copy never escapes into another one.
// The website's tests run in plain Node, where Vite's import.meta.env does not
// exist; a missing environment means the site is served from '/', the same as
// the dev server.
const env = (import.meta as ImportMeta & { env?: Record<string, string | undefined> }).env ?? {};
const base = (env.BASE_URL || '/').replace(/\/+$/, '');

export function withBase(path: string): string {
  const normalized = path.startsWith('/') ? path : `/${path}`;
  return base === '' ? normalized : `${base}${normalized}`;
}
