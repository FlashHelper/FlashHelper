import { useIsFocused } from '@react-navigation/native';
import { Image } from 'expo-image';
import { StatusBar } from 'expo-status-bar';
import { useEffect, useRef, useState, type ReactNode } from 'react';
import { ActivityIndicator, Alert, FlatList, Pressable, StyleSheet, Text, View } from 'react-native';
import { SafeAreaView } from 'react-native-safe-area-context';

import { trackEvent } from '@/config/telemetry';
import { profileApi, type AvailabilityUpdate, type Me } from '@/features/auth/authApi';
import { LocationPicker } from '@/features/locations/LocationPicker';
import { locationsApi } from '@/features/locations/locationsApi';
import { CategoryChips } from '@/features/requests/CategoryChips';
import type { Category } from '@/features/requests/requestDraft';
import { requestsApi, type HelpRequest } from '@/features/requests/requestsApi';
import { MainHeader } from '@/navigation/MainHeader';
import { apiErrorCode, isUnauthorized } from '@/services/api';
import { authColors, authFonts } from '@/ui/authStyles';
import { PrimaryButton } from '@/ui/PrimaryButton';
import { previewLocations } from './previewData';
import { RequestCard } from './RequestCard';

const availabilityDuration = 15 * 60_000;

type Props = {
  profile: Me;
  notificationBell: ReactNode;
  previewItems?: HelpRequest[];
  onProfileChange: (profile: Me) => void;
  onSessionExpired: () => void;
  onOpenRequest: (id: number, distance?: number, referenceLabel?: string) => void;
  onCreateRequest: () => void;
};

export function HomeScreen({ profile, notificationBell, previewItems, onProfileChange, onSessionExpired, onOpenRequest, onCreateRequest }: Props) {
  const focused = useIsFocused();
  const preview = previewItems !== undefined;
  const [locationId, setLocationId] = useState(profile.available_location_id ?? (preview ? previewLocations[0].id : null));
  const [picker, setPicker] = useState<'browse' | 'availability' | null>(null);
  const [category, setCategory] = useState<Category>();
  const [availabilityError, setAvailabilityError] = useState<string | null>(null);
  const [expiredAt, setExpiredAt] = useState(0);
  const savingAvailability = useRef(false);
  const [updateMe, update] = profileApi.useUpdateMeMutation();
  const locations = locationsApi.useGetLocationsQuery(undefined, { skip: preview, refetchOnMountOrArgChange: true });
  const catalog = preview ? previewLocations : locations.data?.items ?? [];
  const location = catalog.find((item) => item.id === locationId);
  const nearby = requestsApi.useGetNearbyRequestsInfiniteQuery(
    { locationId: location?.id ?? 0, category },
    { skip: preview || !location, refetchOnMountOrArgChange: true },
  );

  const expiresAt = profile.location_updated_at ? Date.parse(profile.location_updated_at) + availabilityDuration : 0;
  const available = profile.available_to_help && expiresAt > Math.max(Date.now(), expiredAt);
  const queryChanged = apiErrorCode(nearby.error) === 'QUERY_CHANGED';
  const reloadNearby = nearby.isError && (!nearby.isFetchNextPageError || queryChanged);
  const loadedRequests = new Map(nearby.currentData?.pages.flatMap((page) => page.items.map((item) => [item.id, item] as const)));
  const requests = previewItems && location
    ? previewItems.filter((request) => request.status === 'open' && Date.parse(request.expires_at) > Date.now() && (!category || request.category === category))
      .map((request) => ({ ...request, distance_m: request.location.approximate_label === location.name ? 0 : (request.distance_m || 120) }))
      .sort((a, b) => a.distance_m - b.distance_m)
    : reloadNearby ? [] : [...loadedRequests.values()];

  useEffect(() => {
    const delay = expiresAt - Date.now();
    if (delay <= 0) return;
    const timer = setTimeout(() => setExpiredAt(expiresAt), delay);
    return () => clearTimeout(timer);
  }, [expiresAt]);

  useEffect(() => {
    if (isUnauthorized(locations.error) || isUnauthorized(nearby.error)) onSessionExpired();
  }, [locations.error, nearby.error, onSessionExpired]);

  async function saveAvailability(body: AvailabilityUpdate) {
    if (savingAvailability.current) return false;
    setAvailabilityError(null);
    if (preview) {
      onProfileChange({
        ...profile,
        share_approximate_location: profile.share_approximate_location || (body.available_to_help && body.share_approximate_location === true),
        available_to_help: body.available_to_help,
        available_location_id: body.available_to_help ? body.available_location_id : null,
        location_updated_at: body.available_to_help ? new Date().toISOString() : null,
      });
      return true;
    }

    savingAvailability.current = true;
    try {
      const updated = await updateMe(body).unwrap();
      onProfileChange(updated);
      trackEvent('availability_toggled', { available: body.available_to_help });
      return true;
    } catch (error) {
      if (isUnauthorized(error)) onSessionExpired();
      else if (apiErrorCode(error) === 'INVALID_INPUT') {
        setAvailabilityError('Hãy kiểm tra lại địa điểm đã chọn.');
        void locations.refetch();
      } else setAvailabilityError('Chưa lưu được trạng thái sẵn sàng. Hãy thử lại.');
      return false;
    } finally {
      savingAvailability.current = false;
    }
  }

  function enableAvailability(id: number) {
    if (profile.share_approximate_location) {
      void saveAvailability({ available_to_help: true, available_location_id: id });
      return;
    }
    Alert.alert('Chia sẻ vị trí gần đúng?', 'FlashHelper dùng khu vực đã chọn để gửi thông báo về yêu cầu gần bạn trong 15 phút.', [
      { text: 'Hủy', style: 'cancel' },
      { text: 'Đồng ý và bật', onPress: () => void saveAvailability({ available_to_help: true, available_location_id: id, share_approximate_location: true }) },
    ]);
  }

  function toggleAvailability() {
    if (available) void saveAvailability({ available_to_help: false });
    else if (location && !locations.isError) enableAvailability(location.id);
    else setPicker('availability');
  }

  async function selectLocation(id: number) {
    const enable = picker === 'availability';
    setPicker(null);
    if (available && !await saveAvailability({ available_to_help: true, available_location_id: id })) return;

    setLocationId(id);
    if (enable && !available) enableAvailability(id);
  }

  function refresh() {
    if (preview) return;
    void locations.refetch();
    if (location) void nearby.refetch();
  }

  return (
    <SafeAreaView style={styles.screen} edges={['top', 'left', 'right']}>
      {focused && <StatusBar style="light" />}
      <MainHeader title="Trang chủ" notificationBell={notificationBell} />
      <FlatList
        style={styles.list}
        contentContainerStyle={styles.content}
        data={requests}
        keyExtractor={(request) => String(request.id)}
        renderItem={({ item }) => <RequestCard request={item} onOpen={() => onOpenRequest(item.id, item.distance_m, location?.name)} />}
        refreshing={!preview && Boolean(nearby.currentData) && nearby.isFetching && !nearby.isFetchingNextPage}
        onRefresh={preview ? undefined : refresh}
        ListHeaderComponent={(
          <View style={styles.intro}>
            <View style={styles.greeting}>
              <Text accessibilityRole="header" style={styles.title}>Xin chào,{'\n'}{profile.display_name}</Text>
              <Text style={styles.subtitle}>Cần giúp đỡ gì hôm nay?</Text>
            </View>
            <View style={styles.availability}>
              <View style={styles.flex}>
                <Text style={styles.switchLabel}>Sẵn sàng giúp đỡ</Text>
                <Text style={styles.switchHint}>Nhận thông báo khi có yêu cầu trong bán kính 300 m</Text>
              </View>
              <Pressable
                accessibilityRole="switch"
                accessibilityLabel="Sẵn sàng giúp đỡ"
                accessibilityState={{ checked: available, disabled: update.isLoading, busy: update.isLoading }}
                disabled={update.isLoading}
                hitSlop={10}
                onPress={toggleAvailability}
                style={styles.switch}
              >
                {update.isLoading ? <ActivityIndicator color={authColors.primary} /> : (
                  <Image source={available ? require('../../../assets/home/toggleOn.svg') : require('../../../assets/home/toggleOff.svg')} style={styles.toggle} />
                )}
              </Pressable>
            </View>
            {availabilityError && <Text accessibilityRole="alert" style={styles.error}>{availabilityError}</Text>}
            <View style={styles.nearbyHeader}>
              <Text accessibilityRole="header" style={styles.sectionTitle}>Yêu cầu gần bạn</Text>
              <Pressable accessibilityRole="button" accessibilityLabel={`Chọn địa điểm${location ? `, ${location.name}` : ' ở Đông Hòa'}`}
                disabled={update.isLoading} hitSlop={8} onPress={() => setPicker('browse')} style={styles.locationButton}>
                <Text numberOfLines={2} style={styles.locationLabel}>{location?.name ?? 'Đông Hòa'} ▾</Text>
              </Pressable>
            </View>
            <CategoryChips includeAll selected={category} onSelect={setCategory} />
          </View>
        )}
        ListEmptyComponent={
          locations.isLoading || (location && nearby.isFetching && !nearby.currentData) ? (
            <ActivityIndicator color={authColors.primary} accessibilityLabel="Đang tải yêu cầu gần bạn" />
          ) : locations.isError || reloadNearby ? (
            <View style={styles.state}>
              <Text accessibilityRole="alert" style={styles.hint}>
                {queryChanged ? 'Danh sách vừa thay đổi. Hãy tải lại.' : 'Chưa tải được yêu cầu gần bạn.'}
              </Text>
              <PrimaryButton label="Thử lại" onPress={refresh} dark compact />
            </View>
          ) : (
            <Text style={styles.hint}>{location ? 'Chưa có yêu cầu phù hợp trong bán kính 300 m.' : 'Chọn một địa điểm ở Đông Hòa để tìm yêu cầu gần bạn.'}</Text>
          )
        }
        ListFooterComponent={(
          <View style={styles.state}>
            <PrimaryButton label="Tạo yêu cầu mới" onPress={onCreateRequest} dark />
            {nearby.hasNextPage && !reloadNearby && (
              <PrimaryButton label={nearby.isFetchNextPageError ? 'Thử tải thêm' : 'Tải thêm'}
                onPress={() => void nearby.fetchNextPage()} disabled={nearby.isFetching && !nearby.isFetchingNextPage}
                busy={nearby.isFetchingNextPage} compact />
            )}
          </View>
        )}
      />
      <LocationPicker visible={picker !== null} items={catalog} selectedId={location?.id ?? null}
        loading={locations.isLoading} failed={locations.isError} onClose={() => setPicker(null)}
        onRetry={() => void locations.refetch()} onSelect={(id) => void selectLocation(id)} />
    </SafeAreaView>
  );
}

const styles = StyleSheet.create({
  screen: { backgroundColor: authColors.darkBlue, flex: 1 },
  list: { backgroundColor: authColors.white, borderTopLeftRadius: 40, borderTopRightRadius: 40, flex: 1, overflow: 'hidden' },
  content: { alignSelf: 'center', gap: 20, maxWidth: 560, paddingBottom: 20, paddingHorizontal: 20, paddingTop: 20, width: '100%' },
  intro: { gap: 20 },
  greeting: { gap: 5 },
  title: { color: authColors.darkBlue, fontFamily: authFonts.bold, fontSize: 36, letterSpacing: -1.6, lineHeight: 46 },
  subtitle: { color: '#737373', fontFamily: authFonts.regular, fontSize: 24, letterSpacing: -0.8, lineHeight: 34 },
  availability: { alignItems: 'center', backgroundColor: '#F3F4FB', borderRadius: 16, flexDirection: 'row', gap: 12, paddingHorizontal: 16, paddingVertical: 14 },
  flex: { flex: 1 },
  switchLabel: { color: authColors.darkBlue, fontFamily: authFonts.bold, fontSize: 14, letterSpacing: -0.3, lineHeight: 24 },
  switchHint: { color: '#666676', fontFamily: authFonts.regular, fontSize: 12, lineHeight: 16 },
  switch: { alignItems: 'center', height: 24, justifyContent: 'center', width: 44 },
  toggle: { height: 24, width: 44 },
  nearbyHeader: { alignItems: 'center', flexDirection: 'row', gap: 8, justifyContent: 'space-between' },
  sectionTitle: { color: authColors.darkBlue, flex: 1, fontFamily: authFonts.bold, fontSize: 18, letterSpacing: -0.4, lineHeight: 28 },
  locationButton: { maxWidth: '46%' },
  locationLabel: { color: authColors.darkBlue, fontFamily: authFonts.regular, fontSize: 14, lineHeight: 24, textAlign: 'right' },
  state: { gap: 12 },
  hint: { color: authColors.muted, fontFamily: authFonts.regular, fontSize: 14, lineHeight: 22 },
  error: { color: authColors.error, fontFamily: authFonts.regular, fontSize: 14 },
});
