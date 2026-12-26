const assert = require('node:assert/strict');
const test = require('node:test');

const {
  availableReportReasons,
  buildReportPayload,
  canReportRequest,
  maxEvidenceMessages,
  reportBlocksSettlement,
  toggleEvidenceMessageId,
} = require('./reportModel.ts');
const { getSubmission } = require('./requestDraft.ts');

const requester = { id: 10 };
const helper = { id: 20 };

test('canReportRequest requires an assigned helper and rejects unassigned requests or outsiders', () => {
  assert.equal(canReportRequest(null, 10), false);
  assert.equal(canReportRequest(undefined, 10), false);
  for (const status of ['open', 'cancelled', 'expired']) {
    assert.equal(canReportRequest({ status, requester, helper: null }, 10), false);
    assert.equal(canReportRequest({ status, requester, helper: null }, 20), false);
  }
  assert.equal(canReportRequest({ status: 'in_progress', requester, helper }, 30), false);

  for (const status of ['in_progress', 'awaiting_confirmation', 'disputed', 'completed', 'cancelled']) {
    const request = { status, requester, helper };
    assert.equal(canReportRequest(request, 10), true);
    assert.equal(canReportRequest(request, 20), true);
    assert.equal(canReportRequest(request, 30), false);
  }
});

test('availableReportReasons exposes missing_confirmation only to helper and prioritizes awaiting_confirmation', () => {
  const inProgress = { status: 'in_progress', requester, helper };
  const awaiting = { status: 'awaiting_confirmation', requester, helper };

  assert.deepEqual(
    availableReportReasons(inProgress, 10).map(({ code }) => code),
    ['no_show', 'harassment', 'academic_integrity', 'other'],
  );
  assert.deepEqual(
    availableReportReasons(awaiting, 10).map(({ code }) => code),
    ['no_show', 'harassment', 'academic_integrity', 'other'],
  );
  assert.deepEqual(
    availableReportReasons(inProgress, 30).map(({ code }) => code),
    ['no_show', 'harassment', 'academic_integrity', 'other'],
  );

  const helperInProgress = availableReportReasons(inProgress, 20);
  assert.deepEqual(
    helperInProgress.map(({ code }) => code),
    ['no_show', 'missing_confirmation', 'harassment', 'academic_integrity', 'other'],
  );
  assert.equal(helperInProgress.find(({ code }) => code === 'missing_confirmation').recommended, undefined);

  const helperAwaiting = availableReportReasons(awaiting, 20);
  assert.deepEqual(
    helperAwaiting.map(({ code }) => code),
    ['missing_confirmation', 'no_show', 'harassment', 'academic_integrity', 'other'],
  );
  assert.equal(helperAwaiting[0].recommended, true);
});

test('reportBlocksSettlement matches backend blocking rules', () => {
  const open = { status: 'open', requester, helper: null };
  const inProgress = { status: 'in_progress', requester, helper };
  const awaiting = { status: 'awaiting_confirmation', requester, helper };

  assert.equal(reportBlocksSettlement(open, 10, 'no_show'), false);
  assert.equal(reportBlocksSettlement(inProgress, 10, 'no_show'), true);
  assert.equal(reportBlocksSettlement(inProgress, 20, 'no_show'), true);
  assert.equal(reportBlocksSettlement(inProgress, 30, 'no_show'), false);
  assert.equal(reportBlocksSettlement(inProgress, 20, 'missing_confirmation'), false);

  assert.equal(reportBlocksSettlement(awaiting, 20, 'missing_confirmation'), true);
  assert.equal(reportBlocksSettlement(awaiting, 10, 'missing_confirmation'), false);
  assert.equal(reportBlocksSettlement(awaiting, 10, 'no_show'), false);
  assert.equal(reportBlocksSettlement(awaiting, 20, 'no_show'), false);

  for (const reason of ['harassment', 'academic_integrity', 'other']) {
    assert.equal(reportBlocksSettlement(inProgress, 10, reason), false);
    assert.equal(reportBlocksSettlement(awaiting, 20, reason), false);
  }
  for (const status of ['completed', 'cancelled', 'expired', 'disputed']) {
    assert.equal(reportBlocksSettlement({ status, requester, helper }, 10, 'no_show'), false);
    assert.equal(reportBlocksSettlement({ status, requester, helper }, 20, 'missing_confirmation'), false);
  }
});

test('toggleEvidenceMessageId deduplicates, sorts, validates positive integers, and caps at 20', () => {
  assert.equal(maxEvidenceMessages, 20);
  assert.deepEqual(toggleEvidenceMessageId([5, 2, 5], 3), [2, 3, 5]);
  assert.deepEqual(toggleEvidenceMessageId([2, 3, 5], 3), [2, 5]);
  assert.deepEqual(toggleEvidenceMessageId([2, 5], 0), [2, 5]);
  assert.deepEqual(toggleEvidenceMessageId([2, 5], -4), [2, 5]);
  assert.deepEqual(toggleEvidenceMessageId([2, 5], 1.5), [2, 5]);
  assert.deepEqual(toggleEvidenceMessageId([2, 5], Number.MAX_SAFE_INTEGER + 1), [2, 5]);

  const full = Array.from({ length: 20 }, (_, index) => index + 1);
  assert.deepEqual(toggleEvidenceMessageId(full, 21), full);
  assert.equal(toggleEvidenceMessageId(full, 10).length, 19);
  assert.equal(toggleEvidenceMessageId(full, 10).includes(10), false);
});

test('buildReportPayload validates text, omits empty message_ids, sorts distinct IDs, and keeps idempotency stable', () => {
  assert.equal(typeof buildReportPayload('other', '  \r\n ').error, 'string');
  assert.equal(typeof buildReportPayload('other', 'a\0b').error, 'string');
  assert.equal(typeof buildReportPayload('other', '🐼'.repeat(1001)).error, 'string');

  const withoutMessages = buildReportPayload('no_show', '  Người giúp\r\nkhông đến  ');
  assert.deepEqual(withoutMessages, {
    body: {
      reason_code: 'no_show',
      reason: 'Người giúp\nkhông đến',
    },
  });
  assert.equal('message_ids' in withoutMessages.body, false);

  const firstAttempt = getSubmission(JSON.stringify(withoutMessages.body));
  const withMessagesA = buildReportPayload('missing_confirmation', '🐼'.repeat(1000), [9, 3, 9, 0, -1, 5]);
  const withMessagesB = buildReportPayload('missing_confirmation', '🐼'.repeat(1000), [5, 9, 3]);
  assert.deepEqual(withMessagesA.body.message_ids, [3, 5, 9]);
  assert.deepEqual(withMessagesB.body.message_ids, [3, 5, 9]);

  const attemptA = getSubmission(JSON.stringify(withMessagesA.body), firstAttempt);
  const attemptB = getSubmission(JSON.stringify(withMessagesB.body), attemptA);
  assert.notEqual(attemptA.key, firstAttempt.key);
  assert.equal(attemptB.key, attemptA.key);

  const differentMessages = buildReportPayload('missing_confirmation', '🐼'.repeat(1000), [3, 5, 10]);
  assert.notEqual(getSubmission(JSON.stringify(differentMessages.body), attemptA).key, attemptA.key);
});
