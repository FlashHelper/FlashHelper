import { Image, type ImageSource } from 'expo-image';
import { useRef, useState } from 'react';
import {
  FlatList,
  Pressable,
  ScrollView,
  StyleSheet,
  Text,
  useWindowDimensions,
  View,
} from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';

import { authColors, authFonts } from '@/ui/authStyles';
import { PrimaryButton } from '@/ui/PrimaryButton';

type AssetPlacement = {
  source: ImageSource;
  x: number;
  y: number;
  width: number;
  height: number;
};

type Slide = {
  title: string;
  description: string;
  background: ImageSource;
  assets: readonly AssetPlacement[];
};

const assets = {
  firstSmallDot: require('../../../assets/onboarding/dot1Small.svg'),
  firstLargeDot: require('../../../assets/onboarding/dot1Large.svg'),
  firstMediumDot: require('../../../assets/onboarding/dot1Medium.svg'),
  firstTinyDot: require('../../../assets/onboarding/dot1Tiny.svg'),
  smallDot: require('../../../assets/onboarding/dotSmall.svg'),
  mediumDot: require('../../../assets/onboarding/dotMedium.svg'),
  redDot: require('../../../assets/onboarding/dotRed.svg'),
};

const slides: readonly Slide[] = [
  {
    title: 'Dành cho HCMUT',
    description: 'Find all your house needs in one place. We provide every service to make your home experience smooth.',
    background: require('../../../assets/onboarding/gradient1.png'),
    assets: [
      { source: assets.firstSmallDot, x: 67, y: 79, width: 8, height: 8 },
      { source: assets.firstLargeDot, x: 268, y: 343, width: 24, height: 24 },
      { source: assets.firstMediumDot, x: 326, y: 165, width: 12, height: 12 },
      { source: assets.firstMediumDot, x: 30, y: 140, width: 12, height: 12 },
      { source: assets.firstMediumDot, x: 158, y: 109, width: 12, height: 12 },
      { source: assets.firstTinyDot, x: 32, y: 239, width: 6, height: 6 },
      { source: require('../../../assets/onboarding/onboarding1.png'), x: 67, y: 84.46, width: 263.94, height: 265.58 },
    ],
  },
  {
    title: 'Cần sự trợ giúp',
    description: 'We provide the best transportation service and organize your furniture properly to prevent any damage.',
    background: require('../../../assets/onboarding/gradient2.png'),
    assets: [
      { source: assets.redDot, x: 292, y: 348, width: 10, height: 10 },
      { source: assets.smallDot, x: 110, y: 67, width: 8, height: 8 },
      { source: assets.mediumDot, x: 326, y: 165, width: 12, height: 12 },
      { source: assets.mediumDot, x: 35, y: 186, width: 12, height: 12 },
      { source: require('../../../assets/onboarding/onboarding2.png'), x: 8, y: 120, width: 359, height: 201.94 },
    ],
  },
  {
    title: 'Kết nối ngay',
    description: 'We have the best in class individuals working just for you. They are well trained and capable of handling anything you need.',
    background: require('../../../assets/onboarding/gradient3.png'),
    assets: [
      { source: assets.smallDot, x: 110, y: 67, width: 8, height: 8 },
      { source: assets.mediumDot, x: 323, y: 55, width: 12, height: 12 },
      { source: assets.mediumDot, x: 35, y: 186, width: 12, height: 12 },
      { source: require('../../../assets/onboarding/onboarding3.png'), x: 60, y: 55, width: 246, height: 288 },
    ],
  },
];

export function OnboardingScreen({ onFinish }: { onFinish: () => void }) {
  const { width, height: windowHeight } = useWindowDimensions();
  const insets = useSafeAreaInsets();
  const pageWidth = Math.min(Math.round(width), 480);
  const bottomPadding = Math.max(14, insets.bottom);
  const bodyGap = Math.min(43, Math.max(22, 22 + (windowHeight - 650) * 0.19));
  const heroSpace = windowHeight - bottomPadding - 4 * bodyGap - 189;
  const scale = Math.min(pageWidth / 375, Math.max(0.6, heroSpace / 437));
  const artworkOffset = (pageWidth - 375 * scale) / 2;
  const pages = useRef<FlatList<Slide>>(null);
  const [index, setIndex] = useState(0);

  function goToPage(next: number) {
    pages.current?.scrollToIndex({ animated: true, index: next });
    setIndex(next);
  }

  return (
    <View style={styles.screen}>
      <View style={{ width: pageWidth, flex: 1 }}>
        <FlatList
          ref={pages}
          data={slides}
          keyExtractor={(slide) => slide.title}
          horizontal
          pagingEnabled
          showsHorizontalScrollIndicator={false}
          getItemLayout={(_, itemIndex) => ({ length: pageWidth, offset: pageWidth * itemIndex, index: itemIndex })}
          onMomentumScrollEnd={(event) => setIndex(Math.round(event.nativeEvent.contentOffset.x / pageWidth))}
          renderItem={({ item, index: page }) => (
            <ScrollView
              style={{ width: pageWidth }}
              contentContainerStyle={{ paddingBottom: bottomPadding }}
              bounces={false}
              accessibilityElementsHidden={index !== page}
              importantForAccessibility={index === page ? 'auto' : 'no-hide-descendants'}
            >
              <View style={[styles.hero, { height: 437 * scale }]}>
                <Image source={item.background} style={StyleSheet.absoluteFill} contentFit="fill" />
                {item.assets.map(({ source, x, y, width: assetWidth, height }) => (
                  <Image
                    key={`${x},${y}`}
                    source={source}
                    style={{ position: 'absolute', left: artworkOffset + x * scale, top: y * scale, width: assetWidth * scale, height: height * scale }}
                    contentFit="fill"
                    accessible={false}
                  />
                ))}
                <Pressable
                  accessibilityRole="button"
                  accessibilityLabel="Bỏ qua giới thiệu"
                  hitSlop={6}
                  onPress={onFinish}
                  style={[styles.skip, { top: Math.max(41 * scale, insets.top + 4) }]}
                >
                  <Text style={styles.skipText}>Skip</Text>
                </Pressable>
              </View>
              <View style={[styles.body, { gap: bodyGap, paddingTop: bodyGap }]}>
                <Text accessibilityRole="header" style={styles.title}>{item.title}</Text>
                <Text style={styles.description}>{item.description}</Text>
                <View accessible accessibilityLabel={`Trang ${page + 1} trên ${slides.length}`} style={styles.indicator}>
                  {slides.map((slide, itemIndex) => (
                    <View key={slide.title} style={[styles.dot, itemIndex === page && styles.activeDot]} />
                  ))}
                </View>
                <View style={styles.action}>
                  <PrimaryButton
                    label={page === slides.length - 1 ? 'Get Started' : 'Next'}
                    onPress={page === slides.length - 1 ? onFinish : () => goToPage(page + 1)}
                  />
                </View>
              </View>
            </ScrollView>
          )}
        />
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  screen: { alignItems: 'center', backgroundColor: authColors.white, flex: 1 },
  hero: { borderRadius: 32, overflow: 'hidden', position: 'relative' },
  skip: {
    alignItems: 'center', backgroundColor: '#FFFFFF1A', borderRadius: 32, justifyContent: 'center', minHeight: 41,
    minWidth: 69, paddingHorizontal: 12, position: 'absolute', right: 30,
  },
  skipText: { color: authColors.white, fontFamily: authFonts.paragraphBold, fontSize: 14, lineHeight: 24 },
  body: { alignItems: 'center', paddingHorizontal: 30 },
  title: { color: '#000000', fontFamily: authFonts.bold, fontSize: 36, letterSpacing: -1.6, lineHeight: 46, textAlign: 'center' },
  description: {
    color: '#747474', fontFamily: authFonts.paragraph, fontSize: 16, letterSpacing: -0.35, lineHeight: 26, maxWidth: 314,
    textAlign: 'center',
  },
  indicator: { flexDirection: 'row', gap: 5 },
  dot: { backgroundColor: '#D9D9D9', borderRadius: 5, height: 9, width: 9 },
  activeDot: { backgroundColor: authColors.primary, width: 28 },
  action: { alignSelf: 'stretch', marginHorizontal: 10 },
});
