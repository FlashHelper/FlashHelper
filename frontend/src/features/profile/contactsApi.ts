import { api } from '@/services/api';
import type { PublicUser } from '@/features/requests/requestsApi';

export type Contact = PublicUser & { rating_average: number | null; rating_count: number };
type ContactPage = { items: Contact[]; total: number };

export const contactsApi = api.injectEndpoints({
  endpoints: (build) => ({
    getContacts: build.infiniteQuery<ContactPage, void, number>({
      infiniteQueryOptions: {
        initialPageParam: 0,
        getNextPageParam: (page, _pages, offset) => {
          const next = offset + page.items.length;
          return next > offset && next < page.total ? next : undefined;
        },
      },
      query: ({ pageParam }) => ({ url: 'me/contacts', params: { limit: 20, offset: pageParam } }),
    }),
  }),
});
