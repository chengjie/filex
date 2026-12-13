import type { LoginSSO } from '@/api/types';

// These two instances share an identity provider but have different fixed
// callbacks. Keep this deployment policy outside the upstream login flow.
const instances = ['example-wecom', 'example-wecom-lan'];
const origins: Record<string, string> = {
  'https://files.example.org': instances[0],
  'http://192.0.2.10:5212': instances[1],
};

export function filexnasWecomChoices(
  choices: LoginSSO[],
  origin: string,
  networkHint?: unknown,
): LoginSSO[] {
  // The entry page's hint is informational, never permission to choose a
  // different callback origin. Bookmarks and direct visits work without it.
  void networkHint;
  const selected = origins[origin];
  return choices.flatMap((choice) => {
    if (!instances.includes(choice.id)) return [choice];
    return choice.id === selected ? [{ ...choice, label: '企业微信登录' }] : [];
  });
}
