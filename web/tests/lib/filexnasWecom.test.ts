import { describe, expect, it } from 'vitest';
import { filexnasWecomChoices } from '@/lib/filexnasWecom';

const choices = [
  { id: 'example-wecom', label: '公网' },
  { id: 'example-wecom-lan', label: '局域网' },
];

describe('FileXNAS enterprise login callback selection', () => {
  it.each([
    ['https://files.example.org', 'example-wecom'],
    ['http://192.0.2.10:5212', 'example-wecom-lan'],
  ])('uses the current origin %s even with conflicting hints', (origin, id) => {
    for (const hint of [undefined, 'lan', 'public', 'unknown', ['lan', 'public']]) {
      expect(filexnasWecomChoices(choices, origin, hint)).toEqual([
        { id, label: '企业微信登录' },
      ]);
    }
  });
  it.each([
    'https://files.example.org.evil.test',
    'http://files.example.org',
    'http://192.0.2.10:5213',
    'http://198.51.100.10:5212',
  ])('does not offer a mismatched fixed callback on %s', (origin) => {
    expect(filexnasWecomChoices(choices, origin, 'lan')).toEqual([]);
  });
  it('preserves unrelated providers and never invents an unavailable instance', () => {
    const other = { id: 'another-idp', label: 'Other' };
    expect(filexnasWecomChoices([choices[0], other], 'http://192.0.2.10:5212'))
      .toEqual([other]);
    expect(choices[0].label).toBe('公网');
  });
});
