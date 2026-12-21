const assert = require('node:assert/strict');
const test = require('node:test');

const { canSendChat, chatCompletionAction, chatPeer, helperActions, remainingMinutes, requesterActions } = require('./requestProgress.ts');

test('cancel and complete appear only in applicable requester states', () => {
  assert.deepEqual(requesterActions('open'), { cancel: true, complete: false });
  for (const status of ['in_progress', 'awaiting_confirmation']) {
    assert.deepEqual(requesterActions(status), { cancel: true, complete: true });
  }
  for (const status of ['completed', 'cancelled', 'expired', 'disputed']) {
    assert.deepEqual(requesterActions(status), { cancel: false, complete: false });
  }
});

test('deadline rounds up and never shows negative time', () => {
  const expiresAt = '2026-12-20T08:30:00Z';
  const deadline = Date.parse(expiresAt);
  assert.equal(remainingMinutes(expiresAt, deadline - 61_000), 2);
  assert.equal(remainingMinutes(expiresAt, deadline - 1_000), 1);
  assert.equal(remainingMinutes(expiresAt, deadline), 0);
  assert.equal(remainingMinutes(expiresAt, deadline + 1_000), 0);
});

test('only other users can accept and only the assigned helper can mark done or withdraw', () => {
  const requester = { id: 10 };
  const helper = { id: 20 };
  const open = { status: 'open', requester, helper: null };
  assert.deepEqual(helperActions(open, 20), { accept: true, 'mark-done': false, withdraw: false });
  assert.equal(helperActions(open, 10).accept, false);

  const active = { status: 'in_progress', requester, helper };
  const disabled = { accept: false, 'mark-done': false, withdraw: false };
  assert.deepEqual(helperActions(active, 20), { accept: false, 'mark-done': true, withdraw: true });
  assert.deepEqual(helperActions(active, 30), disabled);
  for (const status of ['awaiting_confirmation', 'completed', 'cancelled', 'expired', 'disputed']) {
    assert.deepEqual(helperActions({ ...active, status }, 20), disabled);
  }
});

test('chat identifies the opposite participant and allows either role to send only during active work', () => {
  const requester = { id: 10 };
  const helper = { id: 20 };
  const active = { status: 'awaiting_confirmation', requester, helper };
  assert.equal(chatPeer(active, 10), helper);
  assert.equal(chatPeer(active, 20), requester);
  assert.equal(chatPeer(active, 30), null);
  assert.equal(canSendChat(active, 10), true);
  assert.equal(canSendChat(active, 20), true);
  assert.equal(canSendChat(active, 30), false);
  assert.equal(canSendChat({ ...active, status: 'completed' }, 20), false);
  assert.equal(chatPeer({ ...active, status: 'open', helper: null }, 20), null);
});

test('chat exposes the matching completion action for the current role and state', () => {
  const active = { status: 'in_progress', requester: { id: 10 }, helper: { id: 20 } };
  const waiting = { ...active, status: 'awaiting_confirmation' };
  assert.equal(chatCompletionAction(active, 10), 'complete');
  assert.equal(chatCompletionAction(active, 20), 'mark-done');
  assert.equal(chatCompletionAction(active, 30), undefined);
  assert.equal(chatCompletionAction(waiting, 10), 'complete');
  assert.equal(chatCompletionAction(waiting, 20), undefined);
  assert.equal(chatCompletionAction({ ...active, status: 'disputed' }, 10), undefined);
  assert.equal(chatCompletionAction({ ...active, status: 'completed' }, 20), undefined);
});
