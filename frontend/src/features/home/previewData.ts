import type { CampusLocation } from '@/features/locations/locationsApi';
import type { HelpRequest } from '@/features/requests/requestsApi';

export const previewLocations: CampusLocation[] = [
  { id: 1, name: 'Thư viện' },
  { id: 4, name: 'Tòa H1' },
  { id: 2, name: 'Tòa H2' },
  { id: 5, name: 'Tòa H3' },
  { id: 3, name: 'Tòa H6' },
  { id: 6, name: 'Nhà thi đấu' },
];

const now = new Date();
const requestDefaults = {
  status: 'open',
  reward_points: 10,
  helper: null,
  accepted_at: null,
  helper_done_at: null,
  completed_at: null,
  closed_at: null,
  created_at: now.toISOString(),
  expires_at: new Date(now.getTime() + 30 * 60_000).toISOString(),
} as const;

export const previewRequests: HelpRequest[] = [
  {
    ...requestDefaults,
    id: 1,
    title: 'Mượn máy tính Casio',
    description: 'Mình cần mượn máy tính để kiểm tra kết quả bài tập.',
    category: 'borrow_item',
    estimated_minutes: 10,
    requester: { id: 1, display_name: 'Gấu Nâu', is_verified: true },
    location: { approximate_label: 'Tòa H2' },
    distance_m: 120,
  },
  {
    ...requestDefaults,
    id: 2,
    title: 'Chỉ đường tới tòa H6',
    description: 'Mình mới đến cơ sở Đông Hòa và cần tìm đường tới tòa H6.',
    category: 'directions',
    estimated_minutes: 5,
    requester: { id: 2, display_name: 'Mèo Cam', is_verified: true },
    location: { approximate_label: 'Tòa H6' },
    distance_m: 250,
  },
  {
    ...requestDefaults,
    id: 3,
    title: 'Giúp chuyển một thùng sách',
    description: 'Mình cần thêm một người giúp chuyển sách ở thư viện.',
    category: 'small_task',
    estimated_minutes: 15,
    requester: { id: 3, display_name: 'Cá Heo Nhỏ', is_verified: true },
    location: { approximate_label: 'Thư viện' },
    distance_m: 0,
  },
];

export const previewHomeRequests: HelpRequest[] = [
  ...previewRequests,
  {
    ...requestDefaults,
    id: 4,
    title: 'Mượn sạc USB-C trong 15 phút',
    description: 'Mình cần sạc điện thoại trước giờ vào lớp và sẽ trả ngay sau đó.',
    category: 'borrow_item',
    estimated_minutes: 15,
    requester: { id: 4, display_name: 'Minh Anh', is_verified: false },
    location: { approximate_label: 'Thư viện' },
    distance_m: 70,
  },
  {
    ...requestDefaults,
    id: 5,
    title: 'Nhờ chỉ đường đến phòng tự học tại tòa H2',
    description: 'Mình đang ở khu vực thư viện và chưa tìm được lối vào phòng tự học.',
    category: 'directions',
    estimated_minutes: 5,
    requester: { id: 5, display_name: 'Nguyễn Hoàng Phúc', is_verified: true },
    location: { approximate_label: 'Tòa H2' },
    distance_m: 180,
  },
  {
    ...requestDefaults,
    id: 6,
    title: 'Giúp mang thùng tài liệu lên tầng 3',
    description: 'Thùng tài liệu hơi nặng, mình cần thêm một người phụ giúp trong khoảng 10 phút.',
    category: 'small_task',
    estimated_minutes: 10,
    requester: { id: 6, display_name: 'Bạn học năm nhất', is_verified: false },
    location: { approximate_label: 'Tòa H6' },
    distance_m: 290,
  },
];
