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
});
