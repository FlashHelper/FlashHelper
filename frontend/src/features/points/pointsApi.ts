import { api } from '@/services/api';
import { nextWalletOffset, walletPageSize, type PointsWallet } from './walletModel';

export const pointsApi = api.injectEndpoints({
  endpoints: (build) => ({
    getWallet: build.infiniteQuery<PointsWallet, void, number>({
      infiniteQueryOptions: {
        initialPageParam: 0,
        getNextPageParam: (page, _pages, offset) => nextWalletOffset(page, offset),
      },
      query: ({ pageParam }) => ({ url: 'me/points', params: { limit: walletPageSize, offset: pageParam } }),
      providesTags: ['Points'],
    }),
  }),
});
