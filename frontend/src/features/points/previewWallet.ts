import type { HelpRequest } from '@/features/requests/requestsApi';
import type { PointsWallet, PointTransaction } from './walletModel';

const requestCost = 10;
const welcomePoints = 50;

export function getPreviewWallet(requested: HelpRequest[], helped: HelpRequest[]): PointsWallet {
  const transactions: PointTransaction[] = [];
  for (const request of requested) {
    transactions.push({
      id: request.id * 4, request_id: request.id, amount: -requestCost,
      type: 'request_created', description: 'Request created', created_at: request.created_at,
    });
    if ((request.status === 'cancelled' || request.status === 'expired') && request.closed_at) {
      transactions.push({
        id: request.id * 4 + 1, request_id: request.id, amount: requestCost,
        type: 'request_refunded', description: 'Request refunded', created_at: request.closed_at,
      });
    }
  }
  let helpedCount = 0;
  for (const request of helped) {
    if (request.status !== 'completed' || !request.completed_at) continue;
    helpedCount++;
    transactions.push({
      id: request.id * 4 + 2, request_id: request.id, amount: requestCost,
      type: 'help_completed', description: 'Help completed', created_at: request.completed_at,
    });
  }
  const oldest = transactions.reduce((date, transaction) => Math.min(date, Date.parse(transaction.created_at)), Date.now());
  transactions.push({
    id: 1, request_id: null, amount: welcomePoints,
    type: 'welcome_bonus', description: 'Welcome bonus', created_at: new Date(oldest - 60_000).toISOString(),
  });
  transactions.sort((left, right) => Date.parse(right.created_at) - Date.parse(left.created_at) || right.id - left.id);

  return {
    balance: transactions.reduce((balance, transaction) => balance + transaction.amount, 0),
    request_cost: requestCost,
    helped_count: helpedCount,
    requested_count: requested.length,
    transactions,
    total_transactions: transactions.length,
  };
}
