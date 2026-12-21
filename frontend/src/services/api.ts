import { createApi, fetchBaseQuery } from '@reduxjs/toolkit/query/react';

import { apiBaseUrl, apiConfigError } from '@/config/env';
import { currentAccessToken } from '@/features/auth/accessToken';

export const api = createApi({
  baseQuery: apiBaseUrl
    ? fetchBaseQuery({
      baseUrl: apiBaseUrl,
      timeout: 15000,
      prepareHeaders: (headers) => {
        const token = currentAccessToken();
        if (token) headers.set('Authorization', `Bearer ${token}`);
        return headers;
      },
    })
    : async () => ({ error: { status: 'CUSTOM_ERROR', error: apiConfigError } }),
  endpoints: () => ({}),
  tagTypes: ['Request', 'Messages', 'Reports', 'Notifications', 'Points'],
});

export function isUnauthorized(error: unknown) {
  return typeof error === 'object' && error !== null && 'status' in error && error.status === 401;
}

export function apiErrorCode(error: unknown) {
  if (typeof error !== 'object' || error === null || !('data' in error)) return undefined;
  const { data } = error;
  return typeof data === 'object' && data !== null && 'code' in data ? data.code : undefined;
}
