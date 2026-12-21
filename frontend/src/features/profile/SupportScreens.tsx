import { Image, type ImageProps } from 'expo-image';
import { useState, type ReactNode } from 'react';
import { Linking, Pressable, ScrollView, StyleSheet, Text, View } from 'react-native';
import { SafeAreaView } from 'react-native-safe-area-context';

import { authColors, authFonts } from '@/ui/authStyles';

export const supportPageUrl = 'https://flashhelper.github.io/FlashHelper-LandingPage/support/';

const faqGroups = [
  { title: 'Chung', items: [
    { id: 'eligibility', question: 'Ai có thể sử dụng FlashHelper?', answer: 'Bạn cần đăng nhập bằng tài khoản Google HCMUT đã được xác thực. Hãy hoàn tất hồ sơ trước khi đăng yêu cầu hoặc nhận giúp.' },
    { id: 'requests', question: 'FlashHelper hỗ trợ những việc gì?', answer: 'Bạn có thể nhờ mượn đồ, hỏi đường hoặc nhờ làm việc nhỏ tại cơ sở Đông Hòa. Ứng dụng từ chối nội dung yêu cầu vi phạm liêm chính học thuật.' },
    { id: 'points', question: 'Điểm thưởng được tính thế nào?', answer: 'Tài khoản mới nhận 50 điểm một lần. Khi tạo yêu cầu, 10 điểm được giữ. Người giúp nhận số điểm đó khi người nhờ xác nhận hoàn thành. Điểm treo được hoàn lại khi yêu cầu được hủy hoặc hết hạn chờ người nhận.' },
  ] },
  { title: 'An toàn & quyền riêng tư', items: [
    { id: 'location', question: 'Vị trí của tôi có bị lộ không?', answer: 'FlashHelper dùng khu vực từ danh mục Đông Hòa để tính khoảng cách gần đúng. Vị trí sẵn sàng giúp cần sự đồng ý và có hiệu lực tìm thông báo trong 15 phút. Hướng dẫn gặp chỉ hiển thị cho người nhờ và người được giao hỗ trợ trong thời hạn cho phép.' },
    { id: 'cancel', question: 'Tôi có thể hủy yêu cầu đã gửi không?', answer: 'Người nhờ có thể hủy khi yêu cầu đang chờ người nhận, đang được hỗ trợ hoặc đang chờ xác nhận. Yêu cầu đang tranh chấp hoặc bị tạm giữ cần được xử lý trước. Khi hủy thành công, điểm treo được hoàn lại.' },
    { id: 'report', question: 'Tôi báo cáo vấn đề bằng cách nào?', answer: 'Mở chi tiết yêu cầu và chọn Báo cáo yêu cầu này nếu nút được hiển thị. Báo cáo được xem xét theo nội dung và trạng thái của yêu cầu. Bạn có thể dùng trang hỗ trợ nếu cần thêm trợ giúp.' },
  ] },
];

export function ContactUsScreen({ onFaq, onHome }: { onFaq: () => void; onHome: () => void }) {
  const [error, setError] = useState<string | null>(null);

  function openSupportPage() {
    setError(null);
    void Linking.openURL(supportPageUrl).catch(() => setError('Chưa mở được trang hỗ trợ. Hãy thử lại.'));
  }

  return (
    <SupportPage onHome={onHome}>
      <Text accessibilityRole="header" style={styles.title}>Liên hệ chúng tôi</Text>
      <View style={styles.cards}>
        <ContactCard title="Email hỗ trợ" hint="Mở trang hỗ trợ chính thức" icon={require('../../../assets/profile/mail.svg')}
          backgroundColor="#F2EBFA" onPress={openSupportPage} />
        <ContactCard title="Hỏi đáp" hint="Câu hỏi thường gặp" icon={require('../../../assets/profile/question.svg')}
          backgroundColor="#FCF7E5" onPress={onFaq} />
        {error && <Text accessibilityRole="alert" style={styles.error}>{error}</Text>}
      </View>
    </SupportPage>
  );
}

export function FaqScreen({ onHome }: { onHome: () => void }) {
  const [expanded, setExpanded] = useState<string>();

  return (
    <SupportPage onHome={onHome}>
      <Text accessibilityRole="header" style={styles.title}>Hỏi đáp</Text>
      <View style={styles.divider}>
        <Image source={require('../../../assets/profile/faqDivider.svg')} style={styles.line} />
      </View>
      {faqGroups.map(({ title, items }) => (
        <View key={title} style={styles.questions}>
          <Text accessibilityRole="header" style={styles.heading}>{title}</Text>
          {items.map(({ id, question, answer }) => {
            const open = expanded === id;
            return (
              <View key={id} style={styles.item}>
                <Pressable accessibilityRole="button" accessibilityState={{ expanded: open }} onPress={() => setExpanded(open ? undefined : id)} style={styles.question}>
                  <Text style={styles.questionText}>{question}</Text>
                  <Image source={open ? require('../../../assets/profile/chevronUp.svg') : require('../../../assets/profile/chevronDown.svg')} style={styles.chevron} />
                </Pressable>
                {open && <Text style={styles.answer}>{answer}</Text>}
              </View>
            );
          })}
        </View>
      ))}
    </SupportPage>
  );
}

function SupportPage({ children, onHome }: { children: ReactNode; onHome: () => void }) {
  return (
    <SafeAreaView style={styles.screen} edges={['bottom', 'left', 'right']}>
      <ScrollView style={styles.sheet} contentContainerStyle={styles.content}>
        <View style={styles.body}>{children}</View>
        <Pressable accessibilityRole="button" onPress={onHome} style={styles.home}>
          <Text style={styles.homeLabel}>Về trang chủ</Text>
          <Image source={require('../../../assets/requester/back.svg')} style={styles.homeArrow} />
        </Pressable>
      </ScrollView>
    </SafeAreaView>
  );
}

function ContactCard({ title, hint, icon, backgroundColor, onPress }: {
  title: string;
  hint: string;
  icon: ImageProps['source'];
  backgroundColor: string;
  onPress: () => void;
}) {
  return (
    <Pressable accessibilityRole="button" onPress={onPress} style={styles.card}>
      <View style={[styles.iconCircle, { backgroundColor }]}><Image source={icon} style={styles.icon} /></View>
      <Text style={styles.cardTitle}>{title}</Text>
      <Text style={styles.cardHint}>{hint}</Text>
    </Pressable>
  );
}

const styles = StyleSheet.create({
  screen: { backgroundColor: authColors.darkBlue, flex: 1 },
  sheet: { backgroundColor: authColors.white, borderTopLeftRadius: 40, borderTopRightRadius: 40, flex: 1, overflow: 'hidden' },
  content: { alignSelf: 'center', flexGrow: 1, gap: 32, justifyContent: 'space-between', maxWidth: 560, padding: 28, width: '100%' },
  body: { gap: 24 },
  title: { color: '#0A0A1A', fontFamily: authFonts.bold, fontSize: 34, letterSpacing: -1.3, lineHeight: 44 },
  cards: { alignItems: 'center', gap: 26 },
  card: { alignItems: 'center', alignSelf: 'center', borderColor: authColors.border, borderRadius: 24, borderWidth: 1, gap: 6, maxWidth: '100%', minHeight: 184, padding: 22, width: 190 },
  iconCircle: { alignItems: 'center', borderRadius: 40, height: 80, justifyContent: 'center', marginBottom: 9, width: 80 },
  icon: { height: 34, width: 34 },
  cardTitle: { color: authColors.ink, fontFamily: authFonts.medium, fontSize: 14, lineHeight: 20, textAlign: 'center' },
  cardHint: { color: authColors.muted, fontFamily: authFonts.regular, fontSize: 12, lineHeight: 17, textAlign: 'center' },
  error: { color: authColors.error, fontFamily: authFonts.regular, fontSize: 14 },
  divider: { height: 1, overflow: 'hidden' },
  line: { height: 1, width: 375 },
  questions: { gap: 8 },
  heading: { color: '#0768A8', fontFamily: authFonts.bold, fontSize: 16, lineHeight: 24, marginBottom: 4 },
  item: { borderBottomColor: authColors.border, borderBottomWidth: StyleSheet.hairlineWidth },
  question: { alignItems: 'center', flexDirection: 'row', gap: 12, justifyContent: 'space-between', minHeight: 55, paddingVertical: 10 },
  questionText: { color: authColors.darkBlue, flex: 1, fontFamily: authFonts.medium, fontSize: 14, lineHeight: 21 },
  chevron: { height: 24, width: 24 },
  answer: { color: authColors.muted, fontFamily: authFonts.regular, fontSize: 14, lineHeight: 23, paddingBottom: 14 },
  home: { alignItems: 'center', borderColor: authColors.border, borderRadius: 16, borderWidth: 1, flexDirection: 'row', gap: 8, justifyContent: 'center', minHeight: 56, padding: 12 },
  homeLabel: { color: authColors.ink, fontFamily: authFonts.bold, fontSize: 14 },
  homeArrow: { height: 10.35, width: 10.3609 },
});
