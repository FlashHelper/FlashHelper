const assert = require('node:assert/strict');
const test = require('node:test');

const { deletionFailure } = require('./accountActions.ts');

test('deletionFailure classifies reauthentication and session errors', () => {
  assert.equal(deletionFailure({ status: 401, data: { code: 'REAUTHENTICATION_REQUIRED' } }), 'reauthentication');
  assert.equal(deletionFailure({ status: 401 }), 'session');
});

test('deletionFailure classifies active request conflicts and unknown errors', () => {
  assert.equal(deletionFailure({ status: 409, data: { code: 'ACTIVE_REQUESTS_EXIST' } }), 'active_requests');
  assert.equal(deletionFailure({ status: 409, data: { code: 'OTHER' } }), 'unknown');
  assert.equal(deletionFailure(new Error('x')), 'unknown');
  assert.equal(deletionFailure(null), 'unknown');
  assert.equal(deletionFailure({ status: 'FETCH_ERROR' }), 'unknown');
});
