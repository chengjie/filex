// Server user IDs remain stable when contact details change or are absent.
export interface AccountIdentity {
  serverUrl: string;
  userId?: number;
  email: string;
}
export function sameAccount(a: AccountIdentity, b: AccountIdentity): boolean {
  const norm = (s: string) => s.replace(/\/+$/, '').toLowerCase();
  if (norm(a.serverUrl) !== norm(b.serverUrl)) return false;
  if (a.userId != null && b.userId != null) return a.userId === b.userId;
  // Compatibility with saved accounts/servers predating user_id. Never match
  // two missing emails, which would replace a different employee's token.
  return !!a.email && !!b.email && a.email.toLowerCase() === b.email.toLowerCase();
}
