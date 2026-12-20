const assert = require('node:assert/strict');
const test = require('node:test');

const { createSubmission, getSubmission, prepareRequest, validChatText } = require('./requestDraft.ts');

const draft = {
  title: '  Mượn máy tính  ',
  description: ' Dùng 10 phút\r\nTrả ngay sau đó ',
  category: 'borrow_item',
  minutes: '',
  locationId: 2,
  meetingDetails: '  Sảnh cạnh thang máy  ',
};

test('builds a create payload with a catalog ID and separate meeting details', () => {
  assert.deepEqual(prepareRequest(draft), {
    body: {
      title: 'Mượn máy tính',
      description: 'Dùng 10 phút\nTrả ngay sau đó',
      category: 'borrow_item',
      location: { location_id: 2, meeting_details: 'Sảnh cạnh thang máy' },
    },
  });
});

test('validates text, catalog selection and the optional estimate', () => {
  for (const invalid of [
    { title: ' ' }, { title: '🐼'.repeat(151) }, { description: 'a'.repeat(2001) },
    { locationId: null }, { meetingDetails: ' ' }, { meetingDetails: 'a\0b' },
    { minutes: '0' }, { minutes: '2.5' }, { minutes: '1e2' }, { minutes: '1441' },
  ]) {
    assert.equal(typeof prepareRequest({ ...draft, ...invalid }).error, 'string');
  }
  assert.equal(prepareRequest({ ...draft, title: '🐼'.repeat(150), minutes: '1440' }).body.estimated_minutes, 1440);
});

test('reuses the idempotency key on retry and changes it with the submitted payload', () => {
  const { body } = prepareRequest(draft);
  const first = createSubmission(body);
  assert.match(first.key, /^[!-~]{16,64}$/);
  assert.equal(createSubmission(body, first).key, first.key);
  assert.equal(createSubmission({ ...body, estimated_minutes: 10 }, first).key, first.key);
  assert.notEqual(createSubmission({ ...body, estimated_minutes: 15 }, first).key, first.key);
  assert.notEqual(createSubmission({ ...body, location: { ...body.location, location_id: 3 } }, first).key, first.key);
});

test('idempotency compares the exact message text', () => {
  const first = getSubmission('Mình đang ở sảnh.\n');
  assert.equal(getSubmission('Mình đang ở sảnh.\n', first).key, first.key);
  assert.notEqual(getSubmission('Mình đang ở sảnh.', first).key, first.key);
});

test('chat allows Unicode text and rejects whitespace, NUL and excess code points', () => {
  assert.equal(validChatText('  Mình đến rồi.\r\n '), true);
  assert.equal(validChatText('🐼'.repeat(2000)), true);
  assert.equal(validChatText('🐼'.repeat(2001)), false);
  assert.equal(validChatText('\t\r\n\u0085'), false);
  assert.equal(validChatText('na\0me'), false);
});
