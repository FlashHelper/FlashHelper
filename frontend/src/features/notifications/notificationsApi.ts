import { api } from '@/services/api';

export type NotificationType = 'nearby_request' | 'request_accepted' | 'new_message' | 'helper_done' | 'request_completed' | 'points_received' | 'request_cancelled' | 'helper_withdrew' | 'report_updated';

export type AppNotification = {
  id: number;
  type: NotificationType;
  title: string;
  body: string;
  request_id: number | null;
  read_at: string | null;
  created_at: string;
};

type NotificationPage = { items: AppNotification[]; total: number; unread_count: number };

export const notificationsApi = api.injectEndpoints({
  endpoints: (build) => ({
    getNotifications: build.infiniteQuery<NotificationPage, void, number>({
      infiniteQueryOptions: {
        initialPageParam: 0,
        getNextPageParam: (page, _pages, offset) => {
          const next = offset + page.items.length;
          return next > offset && next < page.total ? next : undefined;
        },
      },
      query: ({ pageParam }) => ({ url: 'notifications', params: { limit: 20, offset: pageParam } }),
      providesTags: ['Notifications'],
    }),
    getUnreadCount: build.query<number, void>({
      query: () => ({ url: 'notifications', params: { limit: 1 } }),
      transformResponse: (page: NotificationPage) => page.unread_count,
      providesTags: ['Notifications'],
    }),
    markNotificationsRead: build.mutation<null, number[]>({
      query: (ids) => ({ url: 'notifications/read', method: 'PATCH', body: { ids } }),
      invalidatesTags: (_result, error) => error ? [] : ['Notifications'],
    }),
  }),
});
