const assert = require('node:assert/strict');
const test = require('node:test');

const {
  clearGoogleSessionWithSdk,
  requestGoogleIdTokenWithSdk,
} = require('./googleSignInFlow.ts');

function createFakeGoogleSdk({
  initialCachedToken = null,
  pickerResults = [],
  signOutError = null,
} = {}) {
  let cachedToken = initialCachedToken;
  const calls = [];
  const queue = [...pickerResults];

  const sdk = {
    configure(options) {
      calls.push(['configure', options]);
    },
    async hasPlayServices(options) {
      calls.push(['hasPlayServices', options]);
      return true;
    },
    hasPreviousSignIn() {
      calls.push(['hasPreviousSignIn']);
      return cachedToken !== null;
    },
    async signOut() {
      calls.push(['signOut']);
      if (signOutError) throw signOutError;
      cachedToken = null;
      return null;
    },
    async signIn() {
      calls.push(['signIn']);
      // Mimics Android GoogleSignInClient: skips account picker if an account is cached.
      if (cachedToken !== null) {
        return { type: 'success', data: { idToken: cachedToken } };
      }
      const next = queue.shift();
      if (!next || next.type === 'cancelled') {
        return { type: 'cancelled', data: null };
      }
      cachedToken = next.idToken;
      return { type: 'success', data: { idToken: next.idToken } };
    },
  };

  return {
    sdk,
    calls,
    getCachedToken: () => cachedToken,
  };
}

const androidConfig = { platformOs: 'android', webClientId: 'web-client-id' };

test('clearing rejected Google session lets user pick a different account on retry', async () => {
  const fake = createFakeGoogleSdk({
    pickerResults: [
      { type: 'success', idToken: 'wrong-gmail-token' },
      { type: 'success', idToken: 'hcmut-token' },
    ],
  });

  const first = await requestGoogleIdTokenWithSdk(async () => fake.sdk, androidConfig);
  assert.equal(first, 'wrong-gmail-token');
  assert.equal(fake.getCachedToken(), 'wrong-gmail-token');

  // Simulate backend 403 rejection cleanup.
  await clearGoogleSessionWithSdk(async () => fake.sdk, androidConfig);
  assert.equal(fake.getCachedToken(), null);

  const second = await requestGoogleIdTokenWithSdk(async () => fake.sdk, androidConfig);
  assert.equal(second, 'hcmut-token');
});

test('requestGoogleIdTokenWithSdk defaults to reauthenticate so a pre-stuck cached account is cleared', async () => {
  const fake = createFakeGoogleSdk({
    initialCachedToken: 'stale-wrong-gmail-token',
    pickerResults: [{ type: 'success', idToken: 'hcmut-token' }],
  });

  const token = await requestGoogleIdTokenWithSdk(async () => fake.sdk, androidConfig);
  assert.equal(token, 'hcmut-token');
  const signOutIndex = fake.calls.findIndex(([name]) => name === 'signOut');
  const signInIndex = fake.calls.findIndex(([name]) => name === 'signIn');
  assert.ok(signOutIndex >= 0 && signOutIndex < signInIndex);
});

test('signOut failure is ignored only when no previous sign-in exists, and clearGoogleSession never throws', async () => {
  const noCache = createFakeGoogleSdk({
    initialCachedToken: null,
    pickerResults: [{ type: 'success', idToken: 'hcmut-token' }],
    signOutError: new Error('not signed in'),
  });
  const token = await requestGoogleIdTokenWithSdk(async () => noCache.sdk, androidConfig);
  assert.equal(token, 'hcmut-token');

  const stuck = createFakeGoogleSdk({
    initialCachedToken: 'wrong-gmail-token',
    signOutError: new Error('play services error'),
  });
  await assert.rejects(
    () => requestGoogleIdTokenWithSdk(async () => stuck.sdk, androidConfig),
    /play services error/,
  );

  await assert.doesNotReject(() => clearGoogleSessionWithSdk(async () => stuck.sdk, androidConfig));
  assert.equal(stuck.getCachedToken(), 'wrong-gmail-token');
});

test('validates OAuth config, cancelled picker, and missing idToken', async () => {
  const fake = createFakeGoogleSdk({
    pickerResults: [
      { type: 'cancelled' },
      { type: 'success', idToken: null },
    ],
  });

  await assert.rejects(
    () => requestGoogleIdTokenWithSdk(async () => fake.sdk, { platformOs: 'android', webClientId: '   ' }),
    /Thiếu Web OAuth client ID/,
  );
  await assert.rejects(
    () => requestGoogleIdTokenWithSdk(async () => fake.sdk, { platformOs: 'ios', webClientId: 'web-id' }),
    /Thiếu iOS OAuth client ID/,
  );

  const cancelled = await requestGoogleIdTokenWithSdk(async () => fake.sdk, androidConfig);
  assert.equal(cancelled, null);

  await assert.rejects(
    () => requestGoogleIdTokenWithSdk(async () => fake.sdk, androidConfig),
    /Google chưa trả về ID token/,
  );
});
