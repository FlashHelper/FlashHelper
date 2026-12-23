import type { BottomTabBarProps } from '@react-navigation/bottom-tabs';
import { Image } from 'expo-image';
import { Fragment, useEffect, useRef } from 'react';
import { Animated, Pressable, StyleSheet, Text, useWindowDimensions, View } from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';

import { authColors, authFonts } from '@/ui/authStyles';

const tabs = [
  { label: 'Trang chủ', route: 'Home', icon: require('../../assets/home/home.svg'), width: 23.75, height: 25 },
  { label: 'Yêu cầu', route: 'MyRequests', icon: require('../../assets/requester/requestActive.svg'), width: 21.25, height: 25 },
  { label: 'Điểm thưởng', route: 'Points', icon: require('../../assets/points/pointsActive.svg'), width: 25, height: 22.5 },
  { label: 'Hồ sơ', route: 'Profile', icon: require('../../assets/profile/profileActive.svg'), width: 20, height: 25 },
] as const;

const tabSlot = (index: number) => index < 2 ? index : index + 1;

export function MainTabBar({ state, navigation, onCreateRequest }: BottomTabBarProps & { onCreateRequest: () => void }) {
  const { width } = useWindowDimensions();
  const { bottom, left, right } = useSafeAreaInsets();
  const availableWidth = width - left - right;
  const tabWidth = Math.min(74, availableWidth / (tabs.length + 1));
  const firstTabCenter = (availableWidth - tabs.length * tabWidth) / 2;
  const activeTab = tabs[state.index] ?? tabs[0];
  const position = useRef(new Animated.Value(tabSlot(state.index))).current;
  const translateX = Animated.multiply(position, tabWidth);

  useEffect(() => {
    const animation = Animated.spring(position, {
      toValue: tabSlot(state.index),
      damping: 22,
      stiffness: 220,
      mass: 0.9,
      useNativeDriver: true,
    });
    animation.start();
    return () => animation.stop();
  }, [position, state.index]);

  return (
    <View style={[styles.bar, { paddingBottom: bottom }]}>
      <Animated.View pointerEvents="none" style={[styles.shape, { left: left + firstTabCenter - 147.5, transform: [{ translateX }] }]}>
        <Image source={require('../../assets/home/navigation.svg')} style={styles.shapeImage} />
      </Animated.View>
      <View style={[styles.tabs, { marginLeft: left, marginRight: right }]}>
        {tabs.map(({ label, route, icon, width: iconWidth, height: iconHeight }, index) => {
          const target = state.routes.find(({ name }) => name === route);
          const selected = target?.key === state.routes[state.index]?.key;
          return (
            <Fragment key={route}>
              {index === 2 && <View style={{ width: tabWidth }} />}
              <Pressable accessibilityRole="tab" accessibilityLabel={label}
                accessibilityState={{ selected, disabled: !target }} disabled={!target}
                style={[styles.tab, { width: tabWidth }, selected && styles.activeTouchTarget]}
                onPress={() => {
                  if (!target) return;
                  const event = navigation.emit({ type: 'tabPress', target: target.key, canPreventDefault: true });
                  if (!selected && !event.defaultPrevented) navigation.navigate(target.name);
                }}
                onLongPress={() => target && navigation.emit({ type: 'tabLongPress', target: target.key })}>
                {!selected && <Image source={icon} tintColor={authColors.white}
                  style={{ width: iconWidth * 0.8, height: iconHeight * 0.8 }} />}
              </Pressable>
            </Fragment>
          );
        })}
      </View>
      <Pressable accessibilityRole="button" accessibilityLabel="Tạo yêu cầu mới" hitSlop={4}
        onPress={onCreateRequest} style={[styles.createButton, { left: left + availableWidth / 2 - 25 }]}>
        <Image source={require('../../assets/home/plus.svg')} style={styles.plusIcon} />
      </Pressable>
      <Animated.View pointerEvents="none" style={[styles.active, { left: left + firstTabCenter - tabWidth / 2, width: tabWidth, transform: [{ translateX }] }]}>
        <View style={styles.circle} />
        <Image source={activeTab.icon} style={[styles.activeIcon, { width: activeTab.width, height: activeTab.height }]} />
        <Text style={styles.activeLabel}>{activeTab.label}</Text>
      </Animated.View>
    </View>
  );
}

const styles = StyleSheet.create({
  bar: {
    backgroundColor: authColors.darkBlue,
    boxShadow: '0px -3px 7px rgba(0, 0, 0, 0.16)',
    overflow: 'visible',
    zIndex: 1,
  },
  shape: { height: 245, position: 'absolute', top: -101, width: 517 },
  shapeImage: { height: 245, width: 517 },
  tabs: { alignSelf: 'center', flexDirection: 'row', height: 60 },
  tab: { alignItems: 'center', justifyContent: 'center' },
  activeTouchTarget: { height: 99, top: -38 },
  createButton: { alignItems: 'center', backgroundColor: authColors.primary, borderRadius: 25, height: 50, justifyContent: 'center', position: 'absolute', top: 5.5, width: 50 },
  plusIcon: { height: 22, width: 22 },
  active: { alignItems: 'center', height: 99, position: 'absolute', top: -38 },
  circle: { backgroundColor: authColors.white, borderRadius: 25, height: 50, position: 'absolute', top: 16.5, width: 50 },
  activeIcon: { position: 'absolute', top: 30 },
  activeLabel: { color: authColors.white, fontFamily: authFonts.medium, fontSize: 12, position: 'absolute', top: 75 },
});
