import { createBottomTabNavigator } from '@react-navigation/bottom-tabs';
import { getFocusedRouteNameFromRoute, NavigationContainer, type NavigatorScreenParams } from '@react-navigation/native';
import { createNativeStackNavigator, type NativeStackNavigationOptions } from '@react-navigation/native-stack';
import { useCallback, useEffect, useRef, useState } from 'react';
import { ActivityIndicator, Alert, StyleSheet, View } from 'react-native';

import { trackEvent } from '@/config/telemetry';
import { clearAccessToken, restoreAccessToken } from '@/features/auth/accessToken';
import { AnonymousProfileScreen } from '@/features/auth/AnonymousProfileScreen';
import { deleteFlashHelperAccount, profileApi, signInToFlashHelper, type Me } from '@/features/auth/authApi';
import { clearGoogleSession, isExpoGo, requestGoogleIdToken } from '@/features/auth/googleSignIn';
import { LoginScreen } from '@/features/auth/LoginScreen';
import type { ProfileUpdate } from '@/features/auth/profileForm';
import { HomeScreen } from '@/features/home/HomeScreen';
import { NotificationBell, SelectedNotificationBell } from '@/features/notifications/NotificationBell';
import { NotificationsScreen } from '@/features/notifications/NotificationsScreen';
import type { AppNotification } from '@/features/notifications/notificationsApi';
import { getPreviewNotifications } from '@/features/notifications/previewNotifications';
import { OnboardingScreen } from '@/features/onboarding/OnboardingScreen';
import { PointsWalletScreen } from '@/features/points/PointsWalletScreen';
import { getPreviewWallet } from '@/features/points/previewWallet';
import { deletionFailure, type DeletionFailure } from '@/features/profile/accountActions';
import { ContactsScreen } from '@/features/profile/ContactsScreen';
import { DeleteAccountScreen } from '@/features/profile/DeleteAccountScreen';
import { ProfileScreen } from '@/features/profile/ProfileScreen';
import { ContactUsScreen, FaqScreen } from '@/features/profile/SupportScreens';
import { ChatScreen } from '@/features/requests/ChatScreen';
import { CreateRequestScreen } from '@/features/requests/CreateRequestScreen';
import { MyRequestsScreen } from '@/features/requests/MyRequestsScreen';
import { RequestDetailScreen } from '@/features/requests/RequestDetailScreen';
import { RequestHistoryScreen } from '@/features/requests/RequestHistoryScreen';
import { RequestReportScreen } from '@/features/requests/RequestReportScreen';
import type { CreateRequest } from '@/features/requests/requestDraft';
import type { HelpRequest, HelperAction, RequesterAction, RequestHistoryScope } from '@/features/requests/requestsApi';
import { createPreviewRequest, getPreviewHelped, getPreviewNearby, getPreviewRequested, helpInPreview, settlePreviewRequest } from '@/features/requests/requestPreviewData';
import { api, isUnauthorized } from '@/services/api';
import { useAppDispatch } from '@/store/hooks';
import { authColors, authFonts } from '@/ui/authStyles';
import { MainTabBar } from './MainTabBar';

type MainTabs = { Home: undefined; MyRequests: undefined; Points: undefined; Profile: undefined };
const mainTabTitles: Record<keyof MainTabs, string> = {
  Home: 'Trang chủ', MyRequests: 'Yêu cầu', Points: 'Điểm thưởng', Profile: 'Hồ sơ',
};

type RootStackParamList = {
  Onboarding: undefined;
  Login: undefined;
  AnonymousProfile: undefined;
  Main: NavigatorScreenParams<MainTabs> | undefined;
  RequestDetail: { requestId: number; distance?: number; referenceLabel?: string };
  RequestHistory: { scope: RequestHistoryScope };
  CreateRequest: undefined;
  RequestChat: { requestId: number; distance?: number };
  RequestReport: { requestId: number };
  Notifications: undefined;
  EditProfile: undefined;
  Contacts: undefined;
  ContactUs: undefined;
  Faq: undefined;
  DeleteAccount: undefined;
};

const Stack = createNativeStackNavigator<RootStackParamList>();
const Tabs = createBottomTabNavigator<MainTabs>();

const previewProfile: Me = {
  id: 100,
  email: 'mssv@hcmut.edu.vn',
  is_verified: true,
  nickname: 'Gấu Trúc Xanh',
  display_name: 'Gấu Trúc Xanh',
  real_name: null,
  display_identity: 'nickname',
  share_approximate_location: true,
  profile_completed: false,
  notifications_enabled: true,
  available_to_help: false,
  available_location_id: null,
  location_updated_at: null,
};

const darkHeader: NativeStackNavigationOptions = {
  headerShown: true,
  headerStyle: { backgroundColor: authColors.darkBlue },
  headerBackground: () => <View style={styles.headerBackground} />,
  headerTintColor: authColors.white,
  headerTitleAlign: 'center',
  headerTitleStyle: { fontFamily: authFonts.bold },
  statusBarStyle: 'light',
};

export function RootNavigator() {
  const dispatch = useAppDispatch();
  const [updateMe, updateStatus] = profileApi.useUpdateMeMutation();
  const [logOut] = profileApi.useLogoutMutation();
  const [ready, setReady] = useState(isExpoGo);
  const [onboardingDone, setOnboardingDone] = useState(false);
  const [profile, setProfile] = useState<Me | null>(null);
  const [signingIn, setSigningIn] = useState(false);
  const [loginError, setLoginError] = useState<string | null>(null);
  const [profileError, setProfileError] = useState<string | null>(null);
  const [accountAction, setAccountAction] = useState<'logout' | 'delete' | null>(null);
  const [deleteError, setDeleteError] = useState<DeletionFailure | null>(null);
  const [clearing, setClearing] = useState(false);
  const accountPending = useRef(false);
  const sessionClosing = useRef(false);
  const [previewRequested, setPreviewRequested] = useState<HelpRequest[]>([]);
  const [previewNearby, setPreviewNearby] = useState<HelpRequest[]>([]);
  const [previewNotifications, setPreviewNotifications] = useState<AppNotification[]>([]);
  const previewUnread = isExpoGo ? previewNotifications.filter(({ read_at }) => read_at === null).length : undefined;
  const previewHelped = isExpoGo && profile ? previewNearby.filter((item) => item.helper?.id === profile.id) : undefined;
  const previewWallet = previewHelped ? getPreviewWallet(previewRequested, previewHelped) : undefined;

  const syncProfile = useCallback((next: Me) => {
    setProfile((current) => current?.id === next.id ? next : current);
  }, []);

  const closeSession = useCallback(async (message: string | null) => {
    if (sessionClosing.current) return;
    sessionClosing.current = true;
    setClearing(true);
    setProfile(null);
    setOnboardingDone(true);
    setLoginError(message);
    setPreviewRequested([]);
    setPreviewNearby([]);
    setPreviewNotifications([]);

    try {
      const clear = isExpoGo ? Promise.resolve() : clearAccessToken();
      const clearGoogle = isExpoGo ? Promise.resolve() : clearGoogleSession();
      for (const request of dispatch(api.util.getRunningQueriesThunk())) request.abort();
      for (const mutation of dispatch(api.util.getRunningMutationsThunk())) mutation.abort();
      dispatch(api.util.resetApiState());
      await Promise.all([clear, clearGoogle]);
    } catch {
      setLoginError(`${message ? `${message} ` : ''}Chưa xóa được phiên đăng nhập đã lưu trên thiết bị.`);
    } finally {
      sessionClosing.current = false;
      setClearing(false);
    }
  }, [dispatch]);

  const endExpiredSession = useCallback(() => {
    void closeSession('Phiên đã hết hạn. Hãy đăng nhập lại.');
  }, [closeSession]);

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
          endExpiredSession();
        } else {
          setLoginError('Chưa thể khôi phục phiên. Bạn có thể đăng nhập lại.');
        }
      } finally {
        setReady(true);
      }
    }

    void resumeSession();
  }, [dispatch, endExpiredSession]);

  async function signIn() {
    if (sessionClosing.current) return;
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
        let user: Me;
        try {
          user = await signInToFlashHelper(idToken);
        } catch (error) {
          await clearGoogleSession();
          throw error;
        }
        dispatch(api.util.resetApiState());
        setProfile(user);
        trackEvent('login_success');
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
      if (__DEV__ && profile) {
        const realName = update.real_name ?? profile.real_name;
        const preview = {
          ...profile,
          ...update,
          real_name: realName,
          display_name: update.display_identity === 'real_name' ? realName ?? update.nickname : update.nickname,
          profile_completed: true,
          ...(update.share_approximate_location ? {} : { available_to_help: false, available_location_id: null, location_updated_at: null }),
        };
        syncProfile(preview);
        if (profile.profile_completed) return true;
        const requested = getPreviewRequested(preview);
        const nearby = getPreviewNearby();
        setPreviewRequested(requested);
        setPreviewNearby([...nearby, ...getPreviewHelped(preview)]);
        setPreviewNotifications(getPreviewNotifications(nearby[0]?.id ?? null,
          requested.find(({ status }) => status === 'in_progress')?.id ?? null,
          requested.find(({ status }) => status === 'completed')?.id ?? null));
        return true;
      }
      return false;
    }

    try {
      const updated = await updateMe(update).unwrap();
      if (profile && !profile.profile_completed && updated.profile_completed) {
        trackEvent('profile_completed', { display_identity: update.display_identity });
      }
      syncProfile(updated);
      return true;
    } catch (error) {
      if (isUnauthorized(error)) {
        endExpiredSession();
      } else {
        setProfileError('Chưa lưu được hồ sơ. Kiểm tra thông tin và thử lại.');
      }
      return false;
    }
  }

  async function logout() {
    if (accountPending.current || sessionClosing.current) return;
    accountPending.current = true;
    setAccountAction('logout');
    let message: string | null = null;
    try {
      if (!isExpoGo) await logOut().unwrap();
    } catch (failure) {
      if (!isUnauthorized(failure)) message = 'Đã thoát trên thiết bị này. Chưa xác nhận được việc thu hồi phiên trên máy chủ.';
    } finally {
      await closeSession(message);
      accountPending.current = false;
      setAccountAction(null);
    }
  }

  async function deleteAccount() {
    if (accountPending.current || sessionClosing.current) return;
    accountPending.current = true;
    setAccountAction('delete');
    setDeleteError(null);
    try {
      if (!isExpoGo) {
        const idToken = await requestGoogleIdToken({ reauthenticate: true });
        if (!idToken) return;
        try {
          await deleteFlashHelperAccount(idToken);
        } catch (error) {
          await clearGoogleSession();
          throw error;
        }
      }
      await closeSession(null);
      Alert.alert(isExpoGo ? 'Đã kết thúc phiên xem thử' : 'Đã xóa tài khoản FlashHelper');
    } catch (failure) {
      const problem = deletionFailure(failure);
      if (problem === 'session') endExpiredSession();
      else setDeleteError(problem);
    } finally {
      accountPending.current = false;
      setAccountAction(null);
    }
  }

  function createInPreview(body: CreateRequest, locationName: string) {
    const active = previewRequested.filter(({ status }) => status === 'open' || status === 'in_progress' || status === 'awaiting_confirmation' || status === 'disputed');
    if (active.length >= 3) return { error: 'Bạn đang có 3 yêu cầu hoạt động.' };
    if (previewWallet && previewWallet.balance < previewWallet.request_cost) return { error: `Bạn cần ít nhất ${previewWallet.request_cost} điểm để tạo yêu cầu.` };

    const requester = profile ?? previewProfile;
    const request = createPreviewRequest(Date.now(), requester, body, locationName);
    setPreviewRequested((items) => [request, ...items]);
    return request.id;
  }

  function settleInPreview(id: number, action: RequesterAction) {
    setPreviewRequested((items) => items.map((request) => request.id === id ? settlePreviewRequest(request, action) : request));
  }

  function actInHelpPreview(id: number, action: HelperAction) {
    const actor = profile ?? previewProfile;
    setPreviewNearby((items) => items.map((request) => request.id === id ? helpInPreview(request, actor, action) : request));
  }

  function markPreviewNotifications(ids: number[]) {
    const now = new Date().toISOString();
    const selected = new Set(ids);
    setPreviewNotifications((items) => items.map((item) => selected.has(item.id) && item.read_at === null ? { ...item, read_at: now } : item));
  }

  function notificationBell(onOpen: () => void) {
    return <NotificationBell onOpen={onOpen} onSessionExpired={endExpiredSession}
      previewUnread={previewUnread} />;
  }

  if (!ready) {
    return <View style={styles.loading}><ActivityIndicator color={authColors.primary} /></View>;
  }

  const previewItems = isExpoGo ? [...previewRequested, ...previewNearby] : undefined;
  const previewContacts = isExpoGo ? [...new Map([
    ...previewRequested.flatMap(({ helper }) => helper ? [[helper.id, helper] as const] : []),
    ...(previewHelped ?? []).map(({ requester }) => [requester.id, requester] as const),
  ]).values()].map((person) => ({ ...person, rating_average: null, rating_count: 0 })) : undefined;

  return (
    <NavigationContainer>
      <Stack.Navigator screenOptions={{ headerShown: false, contentStyle: { backgroundColor: authColors.white } }}>
        {profile ? (
          profile.profile_completed ? (
            <>
              <Stack.Screen name="Main" options={({ navigation, route }) => ({
                ...darkHeader,
                title: mainTabTitles[getFocusedRouteNameFromRoute(route) as keyof MainTabs] ?? mainTabTitles.Home,
                headerRight: () => notificationBell(() => navigation.navigate('Notifications')),
              })}>
                {({ navigation }) => (
                  <Tabs.Navigator screenOptions={{ headerShown: false }} tabBar={(props) => <MainTabBar {...props} onCreateRequest={() => navigation.navigate('CreateRequest')} />}>
                    <Tabs.Screen name="Home">
                      {() => <HomeScreen profile={profile}
                        previewItems={isExpoGo ? previewNearby : undefined} onProfileChange={syncProfile} onSessionExpired={endExpiredSession}
                        onOpenRequest={(requestId, distance, referenceLabel) => navigation.navigate('RequestDetail', { requestId, distance, referenceLabel })} />}
                    </Tabs.Screen>
                    <Tabs.Screen name="MyRequests">
                      {() => <MyRequestsScreen previewItems={isExpoGo ? previewRequested : undefined}
                        previewHelping={previewHelped} onSessionExpired={endExpiredSession}
                        onOpen={(requestId) => navigation.navigate('RequestDetail', { requestId })}
                        onOpenHistory={(scope) => navigation.navigate('RequestHistory', { scope })} />}
                    </Tabs.Screen>
                    <Tabs.Screen name="Points">
                      {() => <PointsWalletScreen
                        previewWallet={previewWallet} onOpenHistory={(scope) => navigation.navigate('RequestHistory', { scope })}
                        onSessionExpired={endExpiredSession} />}
                    </Tabs.Screen>
                    <Tabs.Screen name="Profile">
                      {() => <ProfileScreen profile={profile} preview={isExpoGo} signingOut={accountAction === 'logout'}
                        onRefreshProfile={syncProfile} onSessionExpired={endExpiredSession}
                        onEdit={() => { setProfileError(null); navigation.navigate('EditProfile'); }}
                        onContacts={() => navigation.navigate('Contacts')}
                        onHistory={() => navigation.navigate('RequestHistory', { scope: 'requested' })}
                        onContactUs={() => navigation.navigate('ContactUs')} onLogout={() => void logout()}
                        onDelete={() => { setDeleteError(null); navigation.navigate('DeleteAccount'); }} />}
                    </Tabs.Screen>
                  </Tabs.Navigator>
                )}
              </Stack.Screen>
              <Stack.Screen name="RequestHistory" options={({ navigation }) => ({ ...darkHeader, title: 'Lịch sử',
                headerRight: () => notificationBell(() => navigation.navigate('Notifications')) })}>
                {({ navigation, route }) => <RequestHistoryScreen initialScope={route.params.scope}
                  previewRequested={isExpoGo ? previewRequested : undefined} previewHelped={previewHelped}
                  onOpen={(requestId) => navigation.navigate('RequestDetail', { requestId })} onSessionExpired={endExpiredSession} />}
              </Stack.Screen>
              <Stack.Screen name="EditProfile" options={{ ...darkHeader, title: 'Sửa hồ sơ' }}>
                {({ navigation }) => <AnonymousProfileScreen editing account={profile} loading={updateStatus.isLoading} error={profileError}
                  onSave={(update) => { void saveProfile(update).then((saved) => { if (saved && navigation.isFocused()) navigation.goBack(); }); }} />}
              </Stack.Screen>
              <Stack.Screen name="Contacts" options={{ ...darkHeader, title: 'Danh bạ' }}>
                {() => <ContactsScreen previewContacts={previewContacts} onSessionExpired={endExpiredSession} />}
              </Stack.Screen>
              <Stack.Screen name="ContactUs" options={({ navigation }) => ({ ...darkHeader, title: 'Liên hệ',
                headerRight: () => notificationBell(() => navigation.navigate('Notifications')) })}>
                {({ navigation }) => <ContactUsScreen onFaq={() => navigation.navigate('Faq')}
                  onHome={() => navigation.popTo('Main', { screen: 'Home' })} />}
              </Stack.Screen>
              <Stack.Screen name="Faq" options={({ navigation }) => ({ ...darkHeader, title: 'Hỏi đáp',
                headerRight: () => notificationBell(() => navigation.navigate('Notifications')) })}>
                {({ navigation }) => <FaqScreen onHome={() => navigation.popTo('Main', { screen: 'Home' })} />}
              </Stack.Screen>
              <Stack.Screen name="DeleteAccount" options={{ ...darkHeader, title: 'Xóa tài khoản' }}>
                {({ navigation }) => <DeleteAccountScreen preview={isExpoGo} busy={accountAction === 'delete'} failure={deleteError}
                  onDelete={() => void deleteAccount()}
                  onRequests={() => navigation.navigate('RequestHistory', { scope: 'requested' })}
                  onSupport={() => navigation.navigate('ContactUs')} />}
              </Stack.Screen>
              <Stack.Screen name="RequestDetail" options={({ navigation }) => ({ ...darkHeader, title: 'Chi tiết yêu cầu',
                headerRight: () => notificationBell(() => navigation.navigate('Notifications')) })}>
                {({ navigation, route }) => <RequestDetailScreen {...route.params} signedInId={profile.id}
                  previewItems={previewItems} onPreviewSettle={settleInPreview} onPreviewHelp={actInHelpPreview} onSessionExpired={endExpiredSession}
                  onBack={navigation.goBack}
                  onOpenSupport={(mode) => {
                    const { requestId, distance } = route.params;
                    if (mode === 'chat') navigation.navigate('RequestChat', { requestId, distance });
                    else navigation.navigate('RequestReport', { requestId });
                  }} />}
              </Stack.Screen>
              <Stack.Screen name="CreateRequest" options={({ navigation }) => ({ ...darkHeader, title: 'Tạo yêu cầu',
                headerRight: () => notificationBell(() => navigation.navigate('Notifications')) })}>
                {({ navigation }) => <CreateRequestScreen identity={profile.display_name} onPreviewCreate={isExpoGo ? createInPreview : undefined} onSessionExpired={endExpiredSession}
                  onCreated={(requestId) => navigation.replace('RequestDetail', { requestId })} />}
              </Stack.Screen>
              <Stack.Screen name="RequestReport" options={{ ...darkHeader, title: 'Báo cáo yêu cầu' }}>
                {({ route }) => <RequestReportScreen {...route.params} signedInId={profile.id} preview={isExpoGo}
                  previewRequest={previewItems?.find(({ id }) => id === route.params.requestId)}
                  onSessionExpired={endExpiredSession} />}
              </Stack.Screen>
              <Stack.Screen name="RequestChat" options={({ navigation }) => ({ ...darkHeader, title: 'Trò chuyện',
                headerRight: () => notificationBell(() => navigation.navigate('Notifications')) })}>
                {({ route }) => <ChatScreen {...route.params} actor={profile} preview={isExpoGo}
                  previewRequest={previewItems?.find(({ id }) => id === route.params.requestId)} onSessionExpired={endExpiredSession}
                  onPreviewComplete={(action) => {
                    if (action === 'complete') settleInPreview(route.params.requestId, action);
                    else actInHelpPreview(route.params.requestId, action);
                  }} />}
              </Stack.Screen>
              <Stack.Screen name="Notifications" options={{ ...darkHeader, title: 'Thông báo',
                headerRight: () => <SelectedNotificationBell previewUnread={previewUnread} /> }}>
                {({ navigation }) => <NotificationsScreen signedInId={profile.id} previewItems={isExpoGo ? previewNotifications : undefined}
                  previewRequests={previewItems} onPreviewMarkRead={markPreviewNotifications} onSessionExpired={endExpiredSession}
                  onOpenRequest={(requestId, openChat) => {
                    if (openChat) navigation.navigate('RequestChat', { requestId });
                    else navigation.navigate('RequestDetail', { requestId });
                  }} />}
              </Stack.Screen>
            </>
          ) : (
            <Stack.Screen name="AnonymousProfile">
              {() => <AnonymousProfileScreen account={profile} loading={updateStatus.isLoading} error={profileError} onSave={(update) => void saveProfile(update)} />}
            </Stack.Screen>
          )
        ) : onboardingDone ? (
          <Stack.Screen name="Login">
            {() => <LoginScreen loading={signingIn || clearing} error={loginError} onSignIn={signIn} />}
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
  headerBackground: { backgroundColor: authColors.darkBlue, boxShadow: '0px 3px 7px rgba(0, 0, 0, 0.16)', flex: 1 },
});
