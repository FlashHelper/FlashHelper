import { NavigationContainer } from '@react-navigation/native';
import { createNativeStackNavigator } from '@react-navigation/native-stack';
import { useEffect, useState } from 'react';
import { ActivityIndicator, Alert, StyleSheet, View } from 'react-native';

import { clearAccessToken, restoreAccessToken } from '@/features/auth/accessToken';
import { AnonymousProfileScreen } from '@/features/auth/AnonymousProfileScreen';
import { profileApi, signInToFlashHelper, type Me } from '@/features/auth/authApi';
import { isExpoGo, requestGoogleIdToken } from '@/features/auth/googleSignIn';
import { LoginScreen } from '@/features/auth/LoginScreen';
import type { ProfileUpdate } from '@/features/auth/profileForm';
import { OnboardingScreen } from '@/features/onboarding/OnboardingScreen';
import { WelcomeScreen } from '@/features/welcome/WelcomeScreen';
import { api } from '@/services/api';
import { useAppDispatch } from '@/store/hooks';
import { authColors } from '@/ui/authStyles';

type RootStackParamList = {
  Onboarding: undefined;
  Login: undefined;
  AnonymousProfile: undefined;
  Welcome: undefined;
};

const Stack = createNativeStackNavigator<RootStackParamList>();

const previewProfile: Me = {
  email: 'mssv@hcmut.edu.vn',
  is_verified: true,
  nickname: 'Gấu Trúc Xanh',
  real_name: null,
  display_identity: 'nickname',
  share_approximate_location: true,
  profile_completed: false,
};

function isUnauthorized(error: unknown) {
  return typeof error === 'object' && error !== null && 'status' in error && error.status === 401;
}

export function RootNavigator() {
  const dispatch = useAppDispatch();
  const [updateMe, updateStatus] = profileApi.useUpdateMeMutation();
  const [ready, setReady] = useState(isExpoGo);
  const [onboardingDone, setOnboardingDone] = useState(false);
  const [profile, setProfile] = useState<Me | null>(null);
  const [signingIn, setSigningIn] = useState(false);
  const [loginError, setLoginError] = useState<string | null>(null);
  const [profileError, setProfileError] = useState<string | null>(null);

  useEffect(() => {
    if (isExpoGo) return;

    async function resumeSession() {
      try {
        if (await restoreAccessToken()) {
          setOnboardingDone(true);
          const query = dispatch(profileApi.endpoints.getMe.initiate(undefined, { subscribe: false, forceRefetch: true }));
          setProfile(await query.unwrap());
        }
      } catch (error) {
        if (isUnauthorized(error)) {
          await clearAccessToken().catch(() => undefined);
        } else {
          setLoginError('Chưa thể khôi phục phiên. Bạn có thể đăng nhập lại.');
        }
      } finally {
        setReady(true);
      }
    }

    void resumeSession();
  }, [dispatch]);

  async function signIn() {
    setLoginError(null);
    if (isExpoGo) {
      if (__DEV__) {
        Alert.alert('Xem thử trên Expo Go', 'Dùng hồ sơ mẫu để xem giao diện. Dữ liệu chỉ dùng trong phiên xem thử.', [
          { text: 'Hủy', style: 'cancel' },
          { text: 'Xem thử', onPress: () => setProfile(previewProfile) },
        ]);
      } else {
        setLoginError('Vui lòng mở FlashHelper bằng bản cài đặt của ứng dụng để đăng nhập.');
      }
      return;
    }

    setSigningIn(true);
    try {
      const idToken = await requestGoogleIdToken();
      if (idToken) {
        const user = await signInToFlashHelper(idToken);
        dispatch(api.util.resetApiState());
        setProfile(user);
      }
    } catch (error) {
      setLoginError(error instanceof Error && !('code' in error)
        ? error.message
        : 'Chưa thể đăng nhập Google. Kiểm tra kết nối rồi thử lại.');
    } finally {
      setSigningIn(false);
    }
  }

  async function saveProfile(update: ProfileUpdate) {
    setProfileError(null);
    if (isExpoGo) {
      if (__DEV__) Alert.alert('Đã xem thử', 'Hồ sơ mẫu không được gửi lên máy chủ.');
      return;
    }

    try {
      setProfile(await updateMe(update).unwrap());
    } catch (error) {
      if (isUnauthorized(error)) {
        await clearAccessToken().catch(() => undefined);
        dispatch(api.util.resetApiState());
        setProfile(null);
        setLoginError('Phiên đã hết hạn. Hãy đăng nhập lại.');
      } else {
        setProfileError('Chưa lưu được hồ sơ. Kiểm tra thông tin và thử lại.');
      }
    }
  }

  if (!ready) {
    return <View style={styles.loading}><ActivityIndicator color={authColors.primary} /></View>;
  }

  return (
    <NavigationContainer>
      <Stack.Navigator screenOptions={{ headerShown: false, contentStyle: { backgroundColor: authColors.white } }}>
        {profile ? (
          profile.profile_completed ? (
            <Stack.Screen name="Welcome" component={WelcomeScreen} />
          ) : (
            <Stack.Screen name="AnonymousProfile">
              {() => <AnonymousProfileScreen account={profile} loading={updateStatus.isLoading} error={profileError} onSave={saveProfile} />}
            </Stack.Screen>
          )
        ) : onboardingDone ? (
          <Stack.Screen name="Login">
            {() => <LoginScreen loading={signingIn} error={loginError} onSignIn={signIn} />}
          </Stack.Screen>
        ) : (
          <Stack.Screen name="Onboarding">
            {() => <OnboardingScreen onFinish={() => setOnboardingDone(true)} />}
          </Stack.Screen>
        )}
      </Stack.Navigator>
    </NavigationContainer>
  );
}

const styles = StyleSheet.create({
  loading: { alignItems: 'center', backgroundColor: authColors.white, flex: 1, justifyContent: 'center' },
});
