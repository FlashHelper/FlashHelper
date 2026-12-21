export type PointTransactionType = 'welcome_bonus' | 'request_created' | 'request_refunded' | 'help_completed';

export type PointTransaction = {
  id: number;
  request_id: number | null;
  description: string;
  amount: number;
  type: PointTransactionType;
  created_at: string;
};

export type PointsWallet = {
  balance: number;
  request_cost: number;
  helped_count: number;
  requested_count: number;
  transactions: PointTransaction[];
  total_transactions: number;
};

export const walletPageSize = 5;

const transactionLabels: Record<PointTransactionType, string> = {
  welcome_bonus: 'Điểm chào mừng',
  request_created: 'Tạo yêu cầu',
  request_refunded: 'Hoàn điểm yêu cầu',
  help_completed: 'Hoàn thành hỗ trợ',
};

export function transactionLabel(transaction: PointTransaction) {
  return transactionLabels[transaction.type] ?? transaction.description;
}

export function nextWalletOffset(page: Pick<PointsWallet, 'transactions' | 'total_transactions'>, offset: number) {
  const next = offset + page.transactions.length;
  return next > offset && next < page.total_transactions ? next : undefined;
}

export function walletTransactions(pages: readonly Pick<PointsWallet, 'transactions'>[]) {
  const transactions = new Map<number, PointTransaction>();
  for (const page of pages) {
    for (const transaction of page.transactions) {
      if (!transactions.has(transaction.id)) transactions.set(transaction.id, transaction);
    }
  }
  return [...transactions.values()];
}
