import type { BottomTabBarProps } from '@react-navigation/bottom-tabs';
import { Image } from 'expo-image';
import { Pressable, StyleSheet, Text, useWindowDimensions, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';

import { authColors, authFonts } from '@/ui/authStyles';

const tabs = [
  { label: 'Trang chủ', route: 'Home', icon: require('../../assets/requester/homeInactive.svg'), width: 19, height: 20, activeIcon: require('../../assets/home/home.svg'), activeWidth: 23.75, activeHeight: 25 },
  { label: 'Yêu cầu', route: 'MyRequests', icon: require('../../assets/home/requests.svg'), width: 17, height: 20, activeIcon: require('../../assets/requester/requestActive.svg'), activeWidth: 21.25, activeHeight: 25 },
  { label: 'Điểm thưởng', route: 'Points', icon: require('../../assets/home/points.svg'), width: 20, height: 18, activeIcon: require('../../assets/points/pointsActive.svg'), activeWidth: 25, activeHeight: 22.5 },
  { label: 'Hồ sơ', route: 'Profile', icon: require('../../assets/home/profile.svg'), width: 16, height: 20, activeIcon: require('../../assets/profile/profileActive.svg'), activeWidth: 20, activeHeight: 25 },
];
const shapes = {
  Home: { asset: require('../../assets/home/navigation.svg'), center: 147.5, height: 245 },
  MyRequests: { asset: require('../../assets/requester/requestNavigation.svg'), center: 221.5, height: 245 },
  Points: { asset: require('../../assets/points/navigation.svg'), center: 295.5, height: 242 },
  Profile: { asset: require('../../assets/profile/navigation.svg'), center: 369.5, height: 242 },
};

export function MainTabBar({ state, navigation }: BottomTabBarProps) {
  const { width } = useWindowDimensions();
  const { bottom, left, right } = useSafeAreaInsets();
  const availableWidth = width - left - right;
  const tabWidth = Math.min(74, availableWidth / 4);
  const firstTabCenter = (availableWidth - 3 * tabWidth) / 2;
  const activeRoute = state.routes[state.index];
  const activeIndex = tabs.findIndex(({ route }) => route === activeRoute.name);
  const shape = shapes[activeRoute.name as keyof typeof shapes] ?? shapes.Home;
  const shapeLeft = firstTabCenter + Math.max(activeIndex, 0) * tabWidth - shape.center;

  return (
    <View style={[styles.bar, { paddingBottom: bottom }]}>
      <View style={styles.fill} />
      <Image source={shape.asset} style={[styles.shape, { left: left + shapeLeft, height: shape.height }]} />
      <View style={[styles.tabs, { marginLeft: left, marginRight: right }]}>
        {tabs.map(({ label, route, icon, width, height, activeIcon, activeWidth, activeHeight }) => {
          const target = state.routes.find(({ name }) => name === route);
          const selected = target?.key === activeRoute.key;
          const inactive = (activeRoute.name === 'Points' || activeRoute.name === 'Profile') && route === 'Home' ? require('../../assets/points/homeInactive.svg') : icon;
          return (
            <Pressable key={label} accessibilityRole="tab" accessibilityLabel={label} accessibilityState={{ selected, disabled: !target }}
              disabled={!target} style={[selected ? styles.tab : styles.inactiveTab, { width: tabWidth }]}
              onPress={() => {
                if (!target) return;
                const event = navigation.emit({ type: 'tabPress', target: target.key, canPreventDefault: true });
                if (!selected && !event.defaultPrevented) navigation.navigate(target.name);
              }}>
              {selected ? (
                <>
                  <Image source={require('../../assets/home/homeCircle.svg')} style={styles.circle} />
                  <Image source={activeIcon} style={[styles.activeIcon, { width: activeWidth, height: activeHeight }]} />
                  <Text style={styles.activeLabel}>{label}</Text>
                </>
              ) : <Image source={inactive} style={{ width, height }} />}
            </Pressable>
          );
        })}
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  bar: { backgroundColor: authColors.white, overflow: 'hidden' },
  fill: { backgroundColor: authColors.darkBlue, bottom: 0, left: 0, position: 'absolute', right: 0, top: 38 },
  shape: { position: 'absolute', top: -63, width: 517 },
  tabs: { alignSelf: 'center', flexDirection: 'row', height: 99 },
  tab: { alignItems: 'center' },
  circle: { height: 69, position: 'absolute', top: 7, width: 69 },
  activeIcon: { position: 'absolute', top: 30 },
  activeLabel: { color: authColors.white, fontFamily: authFonts.medium, fontSize: 12, marginTop: 82 },
  inactiveTab: { alignItems: 'center', justifyContent: 'center', paddingTop: 66 },
});
