const assert = require('node:assert/strict');
const test = require('node:test');

const { notificationSections, unreadNotificationIds } = require('./notificationList.ts');

const now = new Date(2026, 11, 20, 12, 0);
const today = new Date(2026, 11, 20, 0, 0).toISOString();
const yesterday = new Date(2026, 11, 19, 23, 59).toISOString();

test('groups notifications at the local midnight boundary and keeps the first copy of a paged item', () => {
  const first = { id: 4, created_at: today, read_at: today };
  const older = { id: 3, created_at: yesterday, read_at: null };
  const duplicate = { ...first, read_at: null };
  assert.deepEqual(notificationSections([first, older, duplicate], now), [
    { key: 'today', title: 'Hôm nay', data: [first] },
    { key: 'earlier', title: 'Trước đó', data: [older] },
  ]);
  assert.deepEqual(notificationSections([], now), []);
});

test('marks only unread displayed IDs once and includes notifications with no linked request', () => {
  assert.deepEqual(unreadNotificationIds([
    { id: 1, read_at: null, request_id: null },
    { id: 1, read_at: null, request_id: null },
    { id: 2, read_at: today, request_id: 20 },
    { id: 3, read_at: null, request_id: 30 },
  ]), [1, 3]);
});
