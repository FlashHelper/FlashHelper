const assert = require('node:assert/strict');
const test = require('node:test');

const { MVP_ANALYTICS_EVENTS, sanitizeAnalyticsProperties } = require('./analyticsEvents.ts');

test('MVP_ANALYTICS_EVENTS lists all required MVP events', () => {
  assert.deepEqual([...MVP_ANALYTICS_EVENTS], [
    'login_success',
    'profile_completed',
    'availability_toggled',
    'request_created',
    'request_accepted',
    'request_marked_done',
    'request_completed',
    'request_cancelled',
    'chat_message_sent',
    'report_submitted',
  ]);
});

test('sanitizeAnalyticsProperties strips PII and keeps only allowlisted scalar fields', () => {
  const input = {
    category: 'borrow_item',
    available: true,
    evidence_count: 3,
    email: 'student@hcmut.edu.vn',
    real_name: 'Nguyen Van A',
    nickname: 'SecretNick',
    meeting_details: 'Room H1-202',
    text: 'hello chat',
    reason: 'private complaint',
    nested: { a: 1 },
    bad_number: Number.NaN,
  };

  assert.deepEqual(sanitizeAnalyticsProperties(input), {
    category: 'borrow_item',
    available: true,
    evidence_count: 3,
  });

  assert.equal(sanitizeAnalyticsProperties({ email: 'a@b.c' }), undefined);
  assert.equal(sanitizeAnalyticsProperties(undefined), undefined);
});
