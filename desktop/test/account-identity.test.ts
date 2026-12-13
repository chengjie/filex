import assert from 'node:assert/strict';
import test from 'node:test';
import { sameAccount } from '../src/account-identity.ts';

test('email-less accounts remain distinct and a repeat login matches by ID', () => {
  const a = { serverUrl: 'https://files.test', userId: 1, email: '' };
  assert.equal(sameAccount(a, { ...a, userId: 2 }), false);
  assert.equal(sameAccount(a, { ...a, email: 'new@example.test' }), true);
  assert.equal(sameAccount(a, { ...a, serverUrl: 'https://other.test' }), false);
});
test('different known users never match by recycled email', () => {
  const a = { serverUrl: 'https://files.test', userId: 1, email: 'same@example.test' };
  assert.equal(sameAccount(a, { ...a, userId: 2 }), false);
});
test('legacy records match nonempty emails only', () => {
  const a = { serverUrl: 'https://files.test/', email: 'User@example.test' };
  assert.equal(sameAccount(a, { ...a, serverUrl: 'https://files.test', userId: 1, email: 'user@example.test' }), true);
  assert.equal(sameAccount({ ...a, email: '' }, { ...a, email: '' }), false);
});

import { signIn, EMPTY_STATE } from '../src/account-state.ts';
test('repeat sign-in of an email-less account restarts the existing watcher', () => {
 const state = structuredClone(EMPTY_STATE);
 const input = { serverUrl: 'https://files.test', userId: 1, email: '', token: 'old', label: 'Employee' };
 const first = signIn(state, input);
 const next = signIn(state, {...input, token: 'new'});
 assert.equal(first.existed, false);
 assert.equal(next.existed, true);
 assert.equal(next.account.id, first.account.id);
 assert.equal(state.accounts.length, 1);
 assert.equal(next.account.token, 'new');
});
