const assert = require('node:assert/strict');
const test = require('node:test');

const { nextWalletOffset, transactionLabel, walletTransactions } = require('./walletModel.ts');
const { getPreviewWallet } = require('./previewWallet.ts');

const createdAt = '2026-11-20T08:00:00Z';
const completedAt = '2026-11-20T09:00:00Z';

test('transaction pagination follows total_transactions and stops on an empty page', () => {
  const transactions = Array.from({ length: 5 }, (_, id) => ({ id }));
  assert.equal(nextWalletOffset({ transactions, total_transactions: 12 }, 0), 5);
  assert.equal(nextWalletOffset({ transactions, total_transactions: 12 }, 5), 10);
  assert.equal(nextWalletOffset({ transactions: transactions.slice(0, 2), total_transactions: 12 }, 10), undefined);
  assert.equal(nextWalletOffset({ transactions: [], total_transactions: 12 }, 10), undefined);
});

test('keeps wallet records for purged requests and deduplicates overlapping pages', () => {
  const purged = { id: 9, request_id: null, type: 'help_completed', amount: 10, description: 'Help completed', created_at: completedAt };
  const debit = { id: 8, request_id: 41, type: 'request_created', amount: -10, description: 'Request created', created_at: createdAt };
  const earlier = { ...debit, id: 7 };
  assert.deepEqual(walletTransactions([{ transactions: [purged, debit] }, { transactions: [debit, earlier] }]), [purged, debit, earlier]);
  assert.equal(transactionLabel(purged), 'Hoàn thành hỗ trợ');
});

test('preview balance counts welcome points, submission, refund and confirmed help', () => {
  const requested = [
    { id: 10, status: 'open', created_at: createdAt, closed_at: null },
    { id: 11, status: 'cancelled', created_at: createdAt, closed_at: completedAt },
  ];
  const helped = [
    { id: 22, status: 'awaiting_confirmation', completed_at: null },
    { id: 23, status: 'completed', completed_at: completedAt },
  ];
  const wallet = getPreviewWallet(requested, helped);
  assert.equal(wallet.balance, 50);
  assert.equal(wallet.requested_count, 2);
  assert.equal(wallet.helped_count, 1);
  assert.equal(wallet.total_transactions, 5);
  assert.equal(wallet.transactions.find(({ type }) => type === 'welcome_bonus').request_id, null);
});
