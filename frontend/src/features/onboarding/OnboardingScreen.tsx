import LottieView, { type LottieViewProps } from 'lottie-react-native';
import { useRef, useState } from 'react';
import {
  FlatList,
  ScrollView,
  StyleSheet,
  Text,
  useWindowDimensions,
  View,
} from 'react-native';
import { useSafeAreaInsets } from 'react-native-safe-area-context';

import { authColors, authFonts } from '@/ui/authStyles';
import { PrimaryButton } from '@/ui/PrimaryButton';

type DotPlacement = {
  x: number;
  y: number;
  width: number;
  height: number;
};

type AnimationPlacement = DotPlacement & {
  source: LottieViewProps['source'];
};

type Slide = {
  title: string;
  description: string;
  backgroundColor: string;
  backgroundImage: string;
  dots: readonly DotPlacement[];
  animation: AnimationPlacement;
};

const slides: readonly Slide[] = [
  {
    title: 'Dành cho HCMUT',
    description: 'FlashHelper kết nối sinh viên HCMUT để cùng nhau giải quyết những việc nhỏ mỗi ngày.',
    backgroundColor: '#81C4FF',
    backgroundImage: 'radial-gradient(ellipse farthest-corner at 0% 0%, #FFFFFF 0%, #9FD3FF 50%, #8FCBFF 65%, #81C4FF 100%)',
    animation: { source: require('../../../assets/onboarding/Student.json'), x: 67, y: 84.46, width: 263.94, height: 265.58 },
    dots: [
      { x: 67, y: 79, width: 8, height: 8 },
      { x: 268, y: 343, width: 24, height: 24 },
      { x: 326, y: 165, width: 12, height: 12 },
      { x: 30, y: 140, width: 12, height: 12 },
      { x: 158, y: 109, width: 12, height: 12 },
      { x: 32, y: 239, width: 6, height: 6 },
    ],
  },
  {
    title: 'Cần sự trợ giúp',
    description: 'Cần mượn đồ, hỏi đường hay nhờ một việc nhỏ? Đăng yêu cầu để tìm sinh viên ở gần có thể giúp bạn.',
    backgroundColor: '#FF474B',
    backgroundImage: 'radial-gradient(ellipse farthest-corner at 0% 0%, #FFFFFF 0%, #FF9FA1 50%, #FE7477 65%, #FF474B 100%)',
    animation: { source: require('../../../assets/onboarding/Chatting.json'), x: 8, y: 120, width: 359, height: 201.94 },
    dots: [
      { x: 292, y: 348, width: 10, height: 10 },
      { x: 110, y: 67, width: 8, height: 8 },
      { x: 326, y: 165, width: 12, height: 12 },
      { x: 35, y: 186, width: 12, height: 12 },
    ],
  },
  {
    title: 'Kết nối ngay',
    description: 'Nhận giúp, trò chuyện và hẹn gặp ngay trong ứng dụng. Hoàn thành yêu cầu để nhận điểm thưởng.',
    backgroundColor: '#948CF8',
    backgroundImage: 'radial-gradient(ellipse farthest-corner at 0% 0%, #F1EFFF 0%, #B9B3FA 50%, #ACA5F9 65%, #948CF8 100%)',
    animation: { source: require('../../../assets/onboarding/Hands.json'), x: 60, y: 55, width: 246, height: 288 },
    dots: [
      { x: 110, y: 67, width: 8, height: 8 },
      { x: 323, y: 55, width: 12, height: 12 },
      { x: 35, y: 186, width: 12, height: 12 },
    ],
  },
];

export function OnboardingScreen({ onFinish }: { onFinish: () => void }) {
  const { width, height: windowHeight } = useWindowDimensions();
  const insets = useSafeAreaInsets();
  const pageWidth = Math.min(Math.round(width), 480);
  const bottomPadding = Math.max(14, insets.bottom);
  const bodyGap = Math.min(43, Math.max(22, 22 + (windowHeight - 650) * 0.19));
  const heroSpace = windowHeight - bottomPadding - 4 * bodyGap - 215;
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
          style={{ flex: 1 }}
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
              bounces={false}
              accessibilityElementsHidden={index !== page}
              importantForAccessibility={index === page ? 'auto' : 'no-hide-descendants'}
            >
              <View style={[styles.hero, { height: 437 * scale, backgroundColor: item.backgroundColor, backgroundImage: item.backgroundImage }]}>
                {item.dots.map(({ x, y, width: dotWidth, height }) => (
                  <View
                    key={`${x},${y}`}
                    style={[styles.decorativeDot, { left: artworkOffset + x * scale, top: y * scale, width: dotWidth * scale, height: height * scale }]}
                    accessible={false}
                  />
                ))}
                <LottieView
                  key={index === page ? 'playing' : 'paused'}
                  source={item.animation.source}
                  autoPlay={index === page}
                  loop={index === page}
                  style={{
                    position: 'absolute',
                    left: artworkOffset + item.animation.x * scale,
                    top: item.animation.y * scale,
                    width: item.animation.width * scale,
                    height: item.animation.height * scale,
                  }}
                />
              </View>
              <View style={[styles.body, { gap: bodyGap, paddingTop: bodyGap }]}>
                <Text accessibilityRole="header" style={styles.title}>{item.title}</Text>
                <Text style={styles.description}>{item.description}</Text>
                <View accessible accessibilityLabel={`Trang ${page + 1} trên ${slides.length}`} style={styles.indicator}>
                  {slides.map((slide, itemIndex) => (
                    <View key={slide.title} style={[styles.dot, itemIndex === page && styles.activeDot]} />
                  ))}
                </View>
              </View>
            </ScrollView>
          )}
        />
        <View style={[styles.action, { paddingTop: bodyGap, paddingBottom: bottomPadding }]}>
          <PrimaryButton
            label={index === slides.length - 1 ? 'Bắt đầu' : 'Tiếp tục'}
            onPress={index === slides.length - 1 ? onFinish : () => goToPage(index + 1)}
          />
        </View>
      </View>
    </View>
  );
}

const styles = StyleSheet.create({
  screen: { alignItems: 'center', backgroundColor: authColors.white, flex: 1 },
  hero: { borderRadius: 32, overflow: 'hidden', position: 'relative' },
  decorativeDot: { backgroundColor: '#FFFFFF1A', borderRadius: 999, position: 'absolute' },
  body: { alignItems: 'center', paddingHorizontal: 30 },
  title: { color: '#000000', fontFamily: authFonts.bold, fontSize: 36, letterSpacing: -1.6, lineHeight: 46, textAlign: 'center' },
  description: {
    color: '#747474', fontFamily: authFonts.paragraph, fontSize: 16, letterSpacing: -0.35, lineHeight: 26, maxWidth: 314, minHeight: 104,
    textAlign: 'center',
  },
  indicator: { flexDirection: 'row', gap: 5 },
  dot: { backgroundColor: '#D9D9D9', borderRadius: 5, height: 9, width: 9 },
  activeDot: { backgroundColor: authColors.primary, width: 28 },
  action: { alignSelf: 'stretch', marginHorizontal: 40 },
});
