import { campus } from '@/features/locations/locationsApi';
import { api } from '@/services/api';
import type { Category, CreateRequest } from './requestDraft';

export type RequestStatus = 'open' | 'in_progress' | 'awaiting_confirmation' | 'completed' | 'cancelled' | 'expired' | 'disputed';
export type RequesterAction = 'cancel' | 'complete';
export type HelperAction = 'accept' | 'mark-done' | 'withdraw';
export type RequestHistoryScope = 'requested' | 'helped';
export type MyRequestsFilter = RequestHistoryScope | 'in_progress' | 'awaiting_confirmation';
export type PublicUser = { id: number; display_name: string; is_verified: boolean };

export type HelpRequest = {
  id: number;
  title: string;
  description: string;
  category: Category;
  status: RequestStatus;
  estimated_minutes: number;
  requester: PublicUser;
  helper: PublicUser | null;
  location: { approximate_label: string; meeting_details?: string };
  distance_m?: number;
  reward_points: number;
  created_at: string;
  expires_at: string;
  accepted_at: string | null;
  helper_done_at: string | null;
  completed_at: string | null;
  closed_at: string | null;
  notified_helper_count?: number;
};

type Page<T> = { items: T[]; total: number };
export type RequestMessage = { id: number; request_id: number; text: string; sender: PublicUser; created_at: string };

export type ReportReason = 'no_show' | 'missing_confirmation' | 'harassment' | 'academic_integrity' | 'other';
export type ReportBody = { reason_code: ReportReason; reason: string; message_ids?: number[] };
type Report = { id: number; reason: string; status: 'open' | 'under_review' | 'resolved' | 'dismissed'; created_at: string; resolution: string | null };

const pageOptions = {
  initialPageParam: 0,
  getNextPageParam: (page: Page<unknown>, _pages: Page<unknown>[], offset: number) => {
    const next = offset + page.items.length;
    return next > offset && next < page.total ? next : undefined;
  },
};

export const requestsApi = api.injectEndpoints({
  endpoints: (build) => ({
    getNearbyRequests: build.infiniteQuery<Page<HelpRequest>, { locationId: number; category?: Category }, number>({
      infiniteQueryOptions: pageOptions,
      query: ({ queryArg: { locationId, category }, pageParam }) => ({
        url: 'requests',
        params: { scope: 'nearby', campus, location_id: locationId, limit: 10, offset: pageParam, ...(category && { category }) },
      }),
      providesTags: [{ type: 'Request', id: 'NEARBY' }],
    }),
    getMyRequests: build.infiniteQuery<Page<HelpRequest>, MyRequestsFilter, number>({
      infiniteQueryOptions: pageOptions,
      query: ({ queryArg, pageParam }) => ({
        url: 'requests',
        params: {
          scope: queryArg === 'requested' ? 'requested' : 'helped',
          limit: 20,
          offset: pageParam,
          ...(queryArg === 'in_progress' || queryArg === 'awaiting_confirmation' ? { status: queryArg } : {}),
        },
      }),
      transformResponse: (page: Page<HelpRequest>): Page<HelpRequest> => ({
        ...page,
        items: page.items.map((item) => ({ ...item, location: { approximate_label: item.location.approximate_label } })),
      }),
      providesTags: (_result, _error, filter) => [{ type: 'Request', id: filter === 'requested' ? 'REQUESTED' : 'HELPED' }],
    }),
    getRequest: build.query<HelpRequest, number>({
      query: (id) => `requests/${id}`,
      keepUnusedDataFor: 0,
      providesTags: (_result, _error, id) => [{ type: 'Request', id }],
    }),
    createRequest: build.mutation<HelpRequest, { body: CreateRequest; key: string }>({
      query: ({ body, key }) => ({ url: 'requests', method: 'POST', body, headers: { 'Idempotency-Key': key } }),
      invalidatesTags: [{ type: 'Request', id: 'REQUESTED' }, 'Points'],
    }),
    settleRequest: build.mutation<HelpRequest, { id: number; action: RequesterAction }>({
      query: ({ id, action }) => ({ url: `requests/${id}/${action}`, method: 'POST' }),
      invalidatesTags: (_result, _error, { id }) => [{ type: 'Request', id }, { type: 'Request', id: 'REQUESTED' }, { type: 'Messages', id }, 'Points'],
    }),
    actAsHelper: build.mutation<HelpRequest | null, { id: number; action: HelperAction }>({
      query: ({ id, action }) => ({ url: `requests/${id}/${action}`, method: 'POST' }),
      invalidatesTags: (_result, _error, { id, action }) => [
        { type: 'Request', id },
        { type: 'Request', id: 'HELPED' },
        ...(action !== 'mark-done' ? [{ type: 'Request' as const, id: 'NEARBY' }] : []),
        { type: 'Messages', id },
      ],
      async onQueryStarted({ id, action }, { dispatch, queryFulfilled }): Promise<void> {
        try {
          const { data } = await queryFulfilled;
          dispatch(requestsApi.util.updateQueryData('getRequest', id, (cached) => {
            if (action === 'withdraw') {
              delete cached.location.meeting_details;
              return;
            }
            if (data) return data;
          }));
        } catch {
          // The detail query is invalidated after a failure to display the latest server state.
        }
      },
    }),
    getMessages: build.infiniteQuery<Page<RequestMessage>, number, number>({
      infiniteQueryOptions: pageOptions,
      query: ({ queryArg, pageParam }) => ({ url: `requests/${queryArg}/messages`, params: { limit: 30, offset: pageParam } }),
      keepUnusedDataFor: 0,
      providesTags: (_result, _error, id) => [{ type: 'Messages', id }],
    }),
    sendMessage: build.mutation<RequestMessage, { id: number; text: string; key: string }>({
      query: ({ id, text, key }) => ({ url: `requests/${id}/messages`, method: 'POST', body: { text }, headers: { 'Idempotency-Key': key } }),
      invalidatesTags: (_result, _error, { id }) => [{ type: 'Messages', id }, { type: 'Request', id }],
    }),
    getReports: build.infiniteQuery<Page<Report>, number, number>({
      infiniteQueryOptions: pageOptions,
      query: ({ queryArg, pageParam }) => ({ url: `requests/${queryArg}/reports`, params: { limit: 20, offset: pageParam } }),
      keepUnusedDataFor: 0,
      providesTags: (_result, _error, id) => [{ type: 'Reports', id }],
    }),
    reportRequest: build.mutation<Report, { id: number; body: ReportBody; key: string }>({
      query: ({ id, body, key }) => ({ url: `requests/${id}/reports`, method: 'POST', body, headers: { 'Idempotency-Key': key } }),
      invalidatesTags: (_result, _error, { id }) => [
        { type: 'Reports', id },
        { type: 'Request', id },
        { type: 'Request', id: 'REQUESTED' },
        { type: 'Request', id: 'HELPED' },
      ],
    }),
  }),
});
