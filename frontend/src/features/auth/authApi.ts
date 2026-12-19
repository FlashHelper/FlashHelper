import { apiBaseUrl, apiConfigError } from '@/config/env';
import { api } from '@/services/api';
import { saveAccessToken } from './accessToken';
import type { ProfileAccount, ProfileUpdate } from './profileForm';

export type Me = ProfileAccount & { profile_completed: boolean };

type AuthSession = { access_token: string; user: Me };

export const profileApi = api.injectEndpoints({
  endpoints: (build) => ({
    getMe: build.query<Me, void>({
      query: () => 'me',
    }),
    updateMe: build.mutation<Me, ProfileUpdate>({
      query: (body) => ({ url: 'me', method: 'PATCH', body }),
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
