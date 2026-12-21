import { apiBaseUrl, apiConfigError } from '@/config/env';
import { api } from '@/services/api';
import { currentAccessToken, saveAccessToken } from './accessToken';
import type { ProfileAccount, ProfileUpdate } from './profileForm';

export type Me = ProfileAccount & {
  id: number;
  display_name: string;
  profile_completed: boolean;
  notifications_enabled: boolean;
  available_to_help: boolean;
  available_location_id: number | null;
  location_updated_at: string | null;
};

export type AvailabilityUpdate =
  | { available_to_help: false }
  | { available_to_help: true; available_location_id: number; share_approximate_location?: true };

type AuthSession = { access_token: string; user: Me };

export const profileApi = api.injectEndpoints({
  endpoints: (build) => ({
    getMe: build.query<Me, void>({
      query: () => 'me',
    }),
    updateMe: build.mutation<Me, ProfileUpdate | AvailabilityUpdate | { notifications_enabled: boolean }>({
      query: (body) => ({ url: 'me', method: 'PATCH', body }),
      async onQueryStarted(_body, { dispatch, queryFulfilled }): Promise<void> {
        try {
          const { data } = await queryFulfilled;
          dispatch(profileApi.util.updateQueryData('getMe', undefined, () => data));
        } catch {
          // Keep the last confirmed profile when a patch fails.
        }
      },
    }),
    logout: build.mutation<null, void>({
      query: () => ({ url: 'auth/logout', method: 'POST' }),
    }),
  }),
});

export async function signInToFlashHelper(idToken: string): Promise<Me> {
  if (!apiBaseUrl) throw new Error(apiConfigError);

  const controller = new AbortController();
  const timeout = setTimeout(() => controller.abort(), 15000);

  try {
    const response = await fetch(`${apiBaseUrl}/auth/google`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ id_token: idToken }),
      signal: controller.signal,
    }).catch(() => { throw new Error('Không kết nối được với FlashHelper. Hãy thử lại.'); });

    if (response.status === 403) throw new Error('Hãy đăng nhập bằng tài khoản Google HCMUT hợp lệ.');
    if (response.status === 401) throw new Error('Phiên Google chưa hợp lệ. Hãy thử đăng nhập lại.');
    if (response.status === 429) throw new Error('Bạn đã thử quá nhiều lần. Hãy thử lại sau.');
    if (!response.ok) throw new Error('Chưa thể đăng nhập vào FlashHelper. Hãy thử lại.');

    const session = (await response.json()) as AuthSession;
    await saveAccessToken(session.access_token);
    return session.user;
  } finally {
    clearTimeout(timeout);
  }
}

// Keep the short-lived Google proof out of Redux actions and mutation caches.
export async function deleteFlashHelperAccount(idToken: string): Promise<void> {
  if (!apiBaseUrl) throw new Error(apiConfigError);
  const token = currentAccessToken();
  if (!token) throw { status: 401 };

  const controller = new AbortController();
  const timeout = setTimeout(() => controller.abort(), 15000);
  try {
    const response = await fetch(`${apiBaseUrl}/me`, {
      method: 'DELETE',
      headers: { Authorization: `Bearer ${token}`, 'Content-Type': 'application/json' },
      body: JSON.stringify({ id_token: idToken }),
      signal: controller.signal,
    });
    if (response.status !== 204) {
      const data: unknown = await response.json().catch(() => undefined);
      throw { status: response.status, data };
    }
  } finally {
    clearTimeout(timeout);
  }
}
