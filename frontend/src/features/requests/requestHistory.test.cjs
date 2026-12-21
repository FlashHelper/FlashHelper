const assert = require('node:assert/strict');
const test = require('node:test');

const { requestHistorySections } = require('./requestHistory.ts');

function request(id, date, status) {
  return { id, created_at: date.toISOString(), status };
}

test('groups request history by local month and year without dropping active or closed statuses', () => {
  const january = request(4, new Date(2027, 0, 1, 0, 1), 'awaiting_confirmation');
  const december = request(3, new Date(2026, 11, 31, 23, 59), 'completed');
  const earlier = request(2, new Date(2026, 11, 1, 9), 'cancelled');
  const duplicate = { ...december, status: 'cancelled' };
  assert.deepEqual(requestHistorySections([january, december, duplicate, earlier]), [
    { key: '2027-1', title: 'Tháng 1/2027', data: [january] },
    { key: '2026-12', title: 'Tháng 12/2026', data: [december, earlier] },
  ]);
  assert.deepEqual(requestHistorySections([]), []);
});
