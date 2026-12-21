import * as SecureStore from 'expo-secure-store';

const accessTokenKey = 'flashhelper.accessToken';
let accessToken: string | null = null;

export function currentAccessToken() {
  return accessToken;
}

export async function restoreAccessToken() {
  accessToken = await SecureStore.getItemAsync(accessTokenKey);
  return accessToken;
}

export async function saveAccessToken(token: string) {
  await SecureStore.setItemAsync(accessTokenKey, token);
  accessToken = token;
}

export async function clearAccessToken() {
  accessToken = null;
  await SecureStore.deleteItemAsync(accessTokenKey);
}
