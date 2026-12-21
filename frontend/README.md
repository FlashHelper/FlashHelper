# Frontend FlashHelper

Ứng dụng Android và iOS dùng Expo, React Native, TypeScript, React Navigation và Redux Toolkit. Hợp đồng API nằm trong [openapi.yaml](../openapi.yaml).

## Chạy local

Cần Node.js 22.13 trở lên và pnpm. Chạy từ `frontend/`.

```sh
pnpm install --frozen-lockfile
cp .env.example .env.local
pnpm start
```

Trên PowerShell, dùng `Copy-Item .env.example .env.local` khi chưa có file cấu hình. Mở app bằng Expo Go tương thích Expo SDK của dự án. Nếu đã cài giả lập Android, dùng `pnpm run android`. Trên macOS có iOS Simulator, dùng `pnpm run ios`.

### Xem thử luồng bắt đầu trên Expo Go

Chạy `pnpm start --go --lan` và quét mã QR bằng thiết bị cùng mạng Wi-Fi. Sau ba trang giới thiệu hoặc nút **Skip**, chọn **Đăng nhập với tài khoản HCMUT** rồi **Xem thử** để mở hồ sơ mẫu. Bấm **Hoàn tất** để vào Trang chủ, chọn địa điểm Đông Hòa, lọc yêu cầu gần bạn và nhận giúp một yêu cầu mẫu. Trong tab **Yêu cầu**, chọn **Đang giúp** hoặc **Chờ xác nhận** để mở lại lượt hỗ trợ. Chọn **Đã nhờ** để thử luồng tạo, hủy hoặc xác nhận hoàn thành yêu cầu. Phiên xem thử dùng dữ liệu trong bộ nhớ và không gọi API.

Chạm nút chuông để xem thông báo mẫu, đánh dấu đã đọc và mở yêu cầu liên quan. Từ một lượt hỗ trợ mẫu đang diễn ra, mở **Trò chuyện** để thử gửi tin nhắn.

Mở tab **Điểm thưởng** để xem ví và dùng **Xem tất cả** để tải thêm giao dịch. Bấm vào một ô thống kê, hoặc chọn **Lịch sử** trong tab **Yêu cầu**, để xem các yêu cầu theo tháng ở hai vai trò **Đã nhờ** và **Đã giúp**.

Mở tab **Hồ sơ** để bật hoặc tắt thông báo, sửa hồ sơ, xem danh bạ, lịch sử, **Liên hệ chúng tôi** và **Hỏi đáp**. Trong phiên xem thử, **Đăng xuất** và **Xóa tài khoản** chỉ kết thúc phiên mẫu.

Khi điện thoại không truy cập được địa chỉ LAN, dùng `pnpm start --go --tunnel ngrok` để tạo mã QR qua Internet. Expo CLI dùng `@expo/ngrok` cho chế độ này.

| Thiết bị | `EXPO_PUBLIC_API_URL` mẫu |
| --- | --- |
| Android Emulator | `http://10.0.2.2:8080/api/v1` |
| iOS Simulator, backend trên cùng máy | `http://localhost:8080/api/v1` |
| Điện thoại cùng Wi-Fi | `http://192.168.1.10:8080/api/v1`, thay IP bằng địa chỉ máy chạy backend |

Dùng cổng host thực tế của backend và URL HTTPS cho môi trường triển khai. `EXPO_PUBLIC_*` là cấu hình công khai đi kèm app. Hướng dẫn chạy API nằm trong [README dự án](../README.md#chạy-backend).

## Google OAuth

Client ID sau được đăng ký cho bản Android production của FlashHelper với package `com.flashhelper.app`.

```text
302609331754-t9tkll9784imqtppe628moem08sr656q.apps.googleusercontent.com
```

Khi kiểm tra cấu hình trong Google Cloud Console, đối chiếu package Android và SHA-1 của chứng thư dùng để ký bản phát hành. Khi tích hợp Google Sign-In, lấy Web Application client ID từ `GOOGLE_CLIENT_IDS` trong `backend/.env` để cấu hình `webClientId`.

Google Sign-In thật chạy trên development build hoặc bản phát hành. Đặt Web client ID trong `EXPO_PUBLIC_GOOGLE_WEB_CLIENT_ID`. Web client ID phải nằm trong `GOOGLE_CLIENT_IDS` của backend đang phục vụ ứng dụng. Bản iOS cần thêm `EXPO_PUBLIC_GOOGLE_IOS_CLIENT_ID`. Trên Android, Google Cloud phải có OAuth client cho package `com.flashhelper.app` và SHA-1 của keystore ký bản cài đặt, trong cùng dự án Google với Web client ID.

### Android Development Build

Profile `development` tạo APK nội bộ, dùng cấu hình keystore `Build Credentials r6yzyYPfKE` trên EAS và trỏ API vào Render. Từ `frontend/`, kiểm tra SHA-1 của keystore trùng với Android OAuth client trước khi build.

```sh
eas credentials --platform android
eas build --platform android --profile development
```

Cấu hình `EXPO_PUBLIC_GOOGLE_WEB_CLIENT_ID` trong môi trường `development` của dự án EAS. Nếu EAS hỏi tạo keystore mới, dừng build và kiểm tra lại tên cấu hình cùng SHA-1 trong EAS Credentials.

Cài APK từ trang build EAS trên điện thoại. Đặt `EXPO_PUBLIC_GOOGLE_WEB_CLIENT_ID` trong `.env.local` và chạy Metro với URL Render. Ví dụ trên PowerShell:

```powershell
$env:EXPO_PUBLIC_API_URL = 'https://flashhelper-api.onrender.com/api/v1'
pnpm.cmd start --dev-client --lan --port 8082
```

Kết nối điện thoại và máy chạy Metro vào cùng Wi-Fi. Mở bản cài FlashHelper rồi quét mã QR của Metro trong màn hình development client. Đến màn hình đăng nhập và chọn tài khoản Google HCMUT. Với Expo Go, tiếp tục dùng `pnpm start --go --lan` để xem thử giao diện.

## Cấu trúc

| Đường dẫn | Vai trò |
| --- | --- |
| `App.tsx` | Redux provider và điểm vào giao diện |
| `src/navigation/` | Native stack và khai báo kiểu cho route |
| `src/features/` | Màn hình theo từng tính năng |
| `src/config/` | Kiểm tra cấu hình môi trường |
| `src/services/` | `createApi` dùng chung cho các endpoint RTK Query |
| `src/store/` | Đăng ký reducer, middleware và hook có kiểu |

Store và API base áp dụng cách tổ chức từ [Expo Redux Template](https://github.com/hoanglehaithanh/react-native-expo-redux-template/tree/67cc60a3aeed3658e8475794daf88bb7ed626ed7).

## Kiểm tra

```sh
pnpm run typecheck
pnpm test
pnpm run doctor
```

Dùng `pnpm run typecheck` để TypeScript đọc `tsconfig.json` của frontend và kế thừa cấu hình JSX của Expo. Nếu truyền `index.ts` trực tiếp cho `tsc`, cấu hình dự án sẽ bị bỏ qua và import `App.tsx` có thể báo `--jsx is not set`.
