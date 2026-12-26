export type GoogleSignInResult =
  | { type: 'success'; data: { idToken: string | null } }
  | { type: 'cancelled'; data: null };

export type GoogleSignInSdk = {
  configure: (options: { webClientId: string; iosClientId?: string }) => void;
  hasPlayServices: (options: { showPlayServicesUpdateDialog: boolean }) => Promise<boolean>;
  hasPreviousSignIn: () => boolean;
  signOut: () => Promise<null>;
  signIn: () => Promise<GoogleSignInResult>;
};

export type GoogleOAuthConfig = {
  platformOs: string;
  webClientId?: string;
  iosClientId?: string;
};

export async function signOutCachedGoogleAccount(
  sdk: Pick<GoogleSignInSdk, 'signOut' | 'hasPreviousSignIn'>,
): Promise<void> {
  try {
    await sdk.signOut();
  } catch (error) {
    if (sdk.hasPreviousSignIn()) throw error;
  }
}

export async function requestGoogleIdTokenWithSdk(
  loadSdk: () => Promise<GoogleSignInSdk>,
  config: GoogleOAuthConfig,
  { reauthenticate = true }: { reauthenticate?: boolean } = {},
): Promise<string | null> {
  const webClientId = config.webClientId?.trim();
  const iosClientId = config.iosClientId?.trim();

  if (!webClientId) throw new Error('Thiếu Web OAuth client ID trong cấu hình FlashHelper.');
  if (config.platformOs === 'ios' && !iosClientId) throw new Error('Thiếu iOS OAuth client ID trong cấu hình FlashHelper.');

  const sdk = await loadSdk();
  sdk.configure({ webClientId, iosClientId });
  if (config.platformOs === 'android') {
    await sdk.hasPlayServices({ showPlayServicesUpdateDialog: true });
  }

  if (reauthenticate) await signOutCachedGoogleAccount(sdk);

  const result = await sdk.signIn();
  if (result.type !== 'success') return null;
  if (!result.data.idToken) throw new Error('Google chưa trả về ID token. Hãy thử lại.');
  return result.data.idToken;
}

export async function clearGoogleSessionWithSdk(
  loadSdk: () => Promise<GoogleSignInSdk>,
  config: GoogleOAuthConfig,
): Promise<void> {
  const webClientId = config.webClientId?.trim();
  const iosClientId = config.iosClientId?.trim();

  if (!webClientId || (config.platformOs === 'ios' && !iosClientId)) return;

  try {
    const sdk = await loadSdk();
    sdk.configure({ webClientId, iosClientId });
    if (config.platformOs === 'android') {
      await sdk.hasPlayServices({ showPlayServicesUpdateDialog: false });
    }
    await signOutCachedGoogleAccount(sdk);
  } catch {
    // Best-effort cleanup must not mask backend login errors or local session sign-out.
  }
}
