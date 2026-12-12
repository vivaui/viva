// The versions this build offers in the header. A release build writes
// PUBLIC_SITE_VERSIONS as JSON ({id, label, href} per version) and
// PUBLIC_SITE_VERSION as the one it is; a local build sets neither and shows
// no selector.
export interface SiteVersion {
  id: string;
  label: string;
  href: string;
}

const env = (import.meta as ImportMeta & { env?: Record<string, string | undefined> }).env ?? {};

export function siteVersions(): SiteVersion[] {
  const raw = env.PUBLIC_SITE_VERSIONS;
  if (!raw) return [];
  try {
    const parsed: unknown = JSON.parse(raw);
    if (!Array.isArray(parsed)) return [];
    return parsed.filter((entry): entry is SiteVersion =>
      entry !== null && typeof entry === 'object'
      && typeof (entry as SiteVersion).id === 'string'
      && typeof (entry as SiteVersion).label === 'string'
      && typeof (entry as SiteVersion).href === 'string');
  } catch {
    return [];
  }
}

export const currentSiteVersion: string = env.PUBLIC_SITE_VERSION ?? '';
