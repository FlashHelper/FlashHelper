# Hỗ trợ từ AI

Tài liệu này ghi nhận minh bạch các đóng góp đáng kể của AI trong quá trình hiện thực mã nguồn dự án **FlashHelper**, đồng thời trình bày khung quy tắc kiểm soát kỹ thuật, vai trò quyết định của sinh viên và quy trình kiểm chứng chất lượng.

---

## 1. Phân loại Mức độ Đóng góp của AI

| Mức độ | Ý nghĩa áp dụng trong dự án |
| --- | --- |
| **Cao (High)** | AI hỗ trợ sinh phần lớn khung mã thực thi theo tầng, truy vấn SQL/repository, công cụ CLI hoặc bộ kiểm thử chi tiết dựa trên lược đồ dữ liệu, hợp đồng `openapi.yaml` và quy tắc nghiệp vụ do sinh viên thiết kế và khóa chặt; sinh viên rà soát toàn bộ mã, hiệu chỉnh điều kiện biên và chạy kiểm thử nghiệm thu. |
| **Trung bình (Medium)** | Sinh viên trực tiếp thiết kế kiến trúc/giao diện (Figma UI/UX), luồng màn hình, chính sách bảo mật và chỉnh sửa mã nguồn; AI đồng phát triển ở các phần nối ghép API (RTK Query), tách mô-đun logic thuần để kiểm thử, cấu hình telemetry/CI và gỡ lỗi chuyên biệt. |
| **Thấp (Low)** | Sinh viên chủ trì biên soạn và cấu hình; AI chỉ hỗ trợ rà soát tính nhất quán của hợp đồng, cấu hình môi trường hoặc kiểm tra chéo tài liệu. |

---

## 2. Ghi nhận Chi tiết các Đóng góp Đáng kể của AI theo Module

Bảng tổng hợp dưới đây liệt kê các hạng mục có đóng góp đáng kể từ AI, đối chiếu với vai trò của sinh viên, thành viên chịu trách nhiệm theo lịch sử Git và bằng chứng kiểm chứng tương ứng:

| STT | Module / Thành phần | Tập tin & Thư mục chính | Mức độ AI | Đóng góp của Sinh viên | Đóng góp đáng kể của AI | Thành viên phụ trách (Git) | Bằng chứng Commit / PR & Kiểm thử |
| --- | --- | --- | --- | --- | --- | --- | --- |
| 1 | **Hợp đồng API & Sinh tài liệu Swagger** | [openapi.yaml](openapi.yaml), `backend/cmd/specgen/main.go`, `backend/docs/` | **Trung bình** | Xác định phạm vi nghiệp vụ MVP cơ sở Đông Hòa, mô hình ví điểm, vòng đời yêu cầu, chính sách quyền riêng tư/retention và phê duyệt toàn bộ đường dẫn, mã lỗi HTTP. | Chuẩn hóa cấu trúc schema OpenAPI 3, đồng bộ định dạng lỗi phản hồi và hiện thực CLI `cmd/specgen` tự động sinh/kiểm tra tài liệu Swagger khớp hợp đồng. | `LongChuToa` (`Hoang Long`), `ngwndeLong` *(khởi thảo cùng `Tran Phuong Dinh`, `Thong`)* | Commit `8914e60`, `b33d208`, `250d2ea`; PR `#14` (`fe34350`); kiểm tra `go run ./cmd/specgen -check`, `backend/cmd/server/router_test.go`. |
| 2 | **Lược đồ PostgreSQL 16 & Migration Runner** | `backend/migrations/0001_users_locations.sql`, `0002_requests_points.sql`, `0003_chat_notifications.sql`, `0004_trust_audit.sql`, `backend/migrations/runner.go`, `backend/cmd/migrate/main.go` | **Cao** | Thiết kế mô hình 10 bảng nghiệp vụ, ràng buộc toàn vẹn (`donghoa`, sổ cái điểm, snapshot chỉ dẫn theo assignment, `moderation_hold` độc lập với report, băm `HMAC-SHA256`) và quy tắc bất biến lịch sử migration. | Sinh mã SQL giao dịch cho 4 phiên bản khởi tạo, hiện thực migration runner nhúng SQL vào binary có kiểm tra checksum/history và bộ kiểm thử schema cô lập. | `LongChuToa` (`Hoang Long`) | Commit `250d2ea`; PR `#15` (`c399d13`); kiểm thử `backend/migrations/runner_test.go`, `backend/cmd/migrate/main_test.go`. |
| 3 | **Nền tảng Backend, Xác thực Google HCMUT & Hồ sơ** | `backend/internal/config/`, `backend/internal/infra/auth/` (`google.go`, `jwt.go`), `backend/internal/*/auth.go`, `backend/internal/*/profile.go`, `backend/internal/delivery/http/login_limit.go`, `backend/cmd/server/` (`wire.go`, `wire_gen.go`) | **Cao** | Quy định kiến trúc Clean Architecture 4 tầng, chính sách chỉ chấp nhận email `@hcmut.edu.vn` (`hd = "hcmut.edu.vn"`), thu hồi phiên bằng `token_version`, chế độ danh tính ẩn danh (`nickname` / `real_name`) và quản lý khóa ký. | Hiện thực bộ xác minh Google ID token RS256 + JWKS transport có giới hạn dung lượng, cấp/xác minh JWT, giới hạn tần suất đăng nhập, cấu hình Wire DI và bộ test đơn vị/HTTP/PostgreSQL. | `LongChuToa` (`Hoang Long`), `ngwndeLong` | Commit `d64387b`; PR `#15` (`c399d13`); kiểm thử `internal/infra/auth/*_test.go`, `internal/usecase/auth_test.go`, `internal/usecase/profile_test.go`, `internal/delivery/http/auth_test.go`, `internal/infra/postgres/auth_test.go`. |
| 4 | **Vòng đời Yêu cầu, Sàng lọc Học thuật, Ví điểm, Chat & Thông báo** | `backend/data/locations.json`, `backend/data/academic_rules.json`, `backend/cmd/catalog/main.go`, `backend/cmd/server/expiry.go`, `backend/internal/infra/academic/policy.go`, `backend/internal/*/` (`request.go`, `lifecycle.go`, `message.go`/`chat.go`, `notification.go`, `query.go`, `nearby.go`) | **Cao** | Thiết kế máy trạng thái request, giới hạn tối đa 3 request hoạt động, cơ chế giữ/hoàn/chuyển 10 điểm, danh mục tòa nhà cơ sở 2, bộ quy tắc chặn gian lận học thuật, quyền đọc `meeting_details` & chat trong cửa sổ `+24h` và yêu cầu `Idempotency-Key`. | Hiện thực các use case giao dịch chống tranh chấp (race condition) khi nhận việc/quyết toán điểm, worker hết hạn sau 30 phút, CLI `cmd/catalog` bảo toàn ID và bộ kiểm thử toàn diện các nhánh chuyển trạng thái. | `LongChuToa` (`Hoang Long`) | Commit `942239a`, `198123a`; PR `#15` (`c399d13`), PR `#16` (`75c596b`); kiểm thử `cmd/catalog/main_test.go`, `cmd/server/expiry_test.go`, `internal/infra/academic/policy_test.go`, `internal/*/{request,lifecycle,chat,message,notification,query}_test.go`. |
| 5 | **Đánh giá, Báo cáo, Kiểm duyệt (`moderate`) & Lưu giữ Dữ liệu (`maintain`)** | `backend/cmd/moderate/main.go`, `backend/cmd/maintain/main.go`, `backend/internal/*/` (`review.go`, `report.go`, `moderation.go`, `account.go`, `maintenance.go`) | **Cao** | Xác định quy tắc chặn quyết toán khi có report/hold, xác thực lại Google token mới ≤ 5 phút khi xóa tài khoản, khóa đăng ký lại 180 ngày, lịch purge dữ liệu (15 phút / `+24h` / 180 ngày), tách DB service role cho `maintain` và truyền JWT qua `stdin` cho `moderate`. | Hiện thực chụp bằng chứng tin nhắn (evidence snapshot), hai CLI vận hành nội bộ (`cmd/moderate`, `cmd/maintain` xử lý theo batch an toàn khi chạy lại), hardening API và bộ kiểm thử tích hợp PostgreSQL. | `LongChuToa` (`Hoang Long`) | Commit `775ad14`; PR `#15` (`c399d13`), PR `#16` (`75c596b`); kiểm thử `cmd/moderate/main_test.go`, `cmd/maintain/main_test.go`, `internal/*/{review,report,account,maintenance}_test.go`. |
| 6 | **Ứng dụng Di động Frontend (Expo / React Native / TypeScript)** | `frontend/src/services/api.ts`, `frontend/src/store/`, `frontend/src/navigation/` (`RootNavigator.tsx`, `MainTabBar.tsx`), `frontend/src/features/` (`onboarding/`, `auth/`, `home/`, `locations/`, `requests/`, `notifications/`, `points/`, `profile/`) | **Trung bình – Cao** | Thiết kế Figma UI/UX, tinh chỉnh giao diện/icon/thanh điều hướng/shadow (`frontend-update`), cấu hình Google Cloud OAuth & EAS keystore Android (`eas.json`, `app.config.ts`) và kiểm thử thực tế trên thiết bị để phát hiện lỗi trải nghiệm (như lỗi kẹt tài khoản Google ngoài HCMUT). | Dựng khung màn hình và kết nối RTK Query bám `openapi.yaml`, lưu token qua `expo-secure-store`, quản lý `Idempotency-Key` khi thử lại, chế độ xem thử trên Expo Go, tách các pure model kèm unit test `node:test` và sửa luồng dọn phiên Google SDK (`googleSignInFlow.ts`). | `LongChuToa` (`Hoang Long`), `ngwndeLong` | Commit `b159dbe`, `997c6d1`, `80d12f1`, `9809f83`, `5c712df`, `6531c49`–`54dc2a0`, `5772dc2`, `edd5403`, `731abd9`; PR `#17` (`c7566d6`), merge `2cf729c`; kiểm thử `frontend/src/**/*.test.cjs` & `pnpm run typecheck`. |
| 7 | **Giám sát Sự cố, Phân tích Hành vi Không PII & CI/CD** | `frontend/App.tsx`, `frontend/src/config/` (`telemetry.ts`, `analyticsEvents.ts`), `backend/internal/infra/sentry.go`, `backend/internal/delivery/http/health.go`, `.github/workflows/backend-ci.yml`, `.github/workflows/frontend-ci.yml`, `backend/docker-compose.yml` | **Trung bình** | Chọn 10 sự kiện đánh giá MVP, đặt ràng buộc không thu thập PII, cấu hình triển khai thực tế trên Render / Neon / EAS / Sentry / PostHog và phê duyệt quy trình cổng kiểm tra CI bắt buộc trên GitHub. | Hiện thực bộ lọc whitelist sự kiện (`sanitizeAnalyticsProperties`), hook `beforeSend` xóa định danh trên Sentry, endpoint `GET /health` kiểm tra kết nối PostgreSQL và cấu hình pipeline GitHub Actions cho Backend & Frontend. | `LongChuToa` (`Hoang Long`), `ngwndeLong` | Commit `255b349`, `906219e`, `8315c7d`; PR `#18` (`724f371`); kiểm thử `frontend/src/config/analyticsEvents.test.cjs`, `backend/internal/infra/sentry_test.go`, `backend/internal/delivery/http/health_test.go`. |

---

## 3. Chú thích Mã nguồn và Tham chiếu Tài liệu đối với Mã có Đóng góp AI Lớn

Đối với các khối mã có mức đóng góp AI đáng kể, nhóm duy trì khả năng truy vết thông qua chú thích kỹ thuật tại các ranh giới bảo mật/bất biến quan trọng kết hợp với hệ thống tài liệu đặc tả chuẩn trong repository:

1. **Chú thích trực tiếp tại các điểm nhạy cảm trong mã nguồn:**
   - **Xác minh danh tính Google (`backend/internal/infra/auth/google.go`):** Chú thích làm rõ việc đọc claim chưa xác minh chỉ dùng để loại sớm token sai định dạng, còn danh tính người dùng chỉ được chấp nhận sau khi thư viện chuẩn của Google xác minh chữ ký số RS256.
   - **Bảo vệ bằng chứng xác thực lại khi xóa tài khoản (`frontend/src/features/auth/authApi.ts`):** Chú thích lý do không lưu Google ID token ngắn hạn vào Redux action hay bộ nhớ đệm mutation.
   - **Dọn phiên Google Sign-In SDK (`frontend/src/features/auth/googleSignInFlow.ts`):** Chú thích cơ chế dọn phiên best-effort nhằm tránh giữ lại tài khoản ngoài HCMUT trong bộ nhớ thiết bị mà không làm mất thông báo lỗi xác thực chính từ máy chủ.
   - **Chặn rò rỉ dữ liệu cá nhân (`frontend/src/config/telemetry.ts`, `frontend/src/config/analyticsEvents.ts`):** Chú thích rõ cơ chế xóa `event.user` / `event.request` trước khi gửi crash report lên Sentry và chỉ cho phép tập thuộc tính vô hướng trong danh sách trắng khi gửi sự kiện PostHog.
   - **Đánh dấu tập tin tự sinh (`backend/cmd/server/wire_gen.go`, `backend/docs/`):** Giữ nguyên header nhận diện công cụ sinh mã (`wire`, `cmd/specgen`) để phân biệt với mã viết tay.

2. **Tài liệu kỹ thuật đối chiếu tương ứng:**
   - Hợp đồng REST API, schema dữ liệu và mã trạng thái HTTP: [openapi.yaml](openapi.yaml).
   - Kiến trúc hệ thống, quy tắc nghiệp vụ, vận hành CLI (`migrate`, `catalog`, `moderate`, `maintain`) và chính sách xóa tài khoản / retention: [README.md](README.md).
   - Cấu trúc lược đồ PostgreSQL 16 (`0001`–`0004`), ràng buộc bảng và quy trình chạy migration: [backend/migrations/README.md](backend/migrations/README.md).
   - Thiết lập môi trường di động, cấu hình Google OAuth / EAS Android APK và lệnh kiểm tra frontend: [frontend/README.md](frontend/README.md).

---

## 4. Hoạt động Kiểm chứng và Bằng chứng Đảm bảo Chất lượng

Không có đoạn mã nào do AI gợi ý hoặc sinh ra được chấp nhận trực tiếp nếu chưa vượt qua quy trình kiểm chứng của thành viên phụ trách theo chuẩn của dự án:

1. **Rà soát mã nguồn và hợp đồng (Code & Contract Review):**
   - Thành viên phụ trách kiểm tra `git diff` cho từng thay đổi để xác nhận tuân thủ phân tầng Clean Architecture, không chứa khóa bí mật, không tự ý mở rộng hợp đồng API và định dạng chuẩn bằng `gofmt`.
   - Đối chiếu tài liệu Swagger tự sinh với hợp đồng gốc qua lệnh `go run ./cmd/specgen -check` từ `backend/`.

2. **Kiểm thử tự động Backend trên Go & PostgreSQL 16 ([.github/workflows/backend-ci.yml](.github/workflows/backend-ci.yml)):**
   - Thực thi `go test -count=1 ./...`, `go vet ./...` và `go build ./...` trên **59 tập tin kiểm thử Go (`*_test.go`)** đặt cạnh mã nguồn ở tất cả các tầng (`domain`, `usecase`, `delivery/http`, `infra`, `migrations` và 6 binary trong `cmd/`).
   - Pipeline CI khởi chạy container `postgres:16-alpine` thật và cấp đồng thời `MIGRATION_TEST_DATABASE_URL` cùng `BACKEND_TEST_DATABASE_URL` để kiểm chứng toàn bộ ràng buộc khóa ngoại, giao dịch (transaction isolation/locking), checksum migration và tác vụ dọn dẹp dữ liệu trên schema cô lập.

3. **Kiểm tra kiểu tĩnh và Kiểm thử đơn vị Frontend ([.github/workflows/frontend-ci.yml](.github/workflows/frontend-ci.yml)):**
   - Thực thi `pnpm run typecheck` (`tsc --project tsconfig.json --noEmit` ở chế độ `strict: true`), `pnpm test` (**32 bài kiểm thử đơn vị** trên **10 tập tin `*.test.cjs`** bằng `node:test` cho luồng Google Sign-In, biểu mẫu hồ sơ, nháp yêu cầu & idempotency, tiến độ/lịch sử yêu cầu, báo cáo & bằng chứng, thông báo, ví điểm, lọc PII analytics) và `pnpm run doctor` (`expo-doctor`).

4. **Kiểm thử triển khai thực tế và Thiết bị vật lý (End-to-End Verification):**
   - Xác minh dịch vụ Backend triển khai thực tế trên Render kết nối PostgreSQL 16 (`GET /health`, migration, nạp catalog Đông Hòa, xác thực Google OAuth).
   - Build bản cài đặt Android APK độc lập trên EAS và kiểm thử thực tế hai chiều (Requester – Helper) trên điện thoại Android thật với tài khoản `@hcmut.edu.vn` cũng như kịch bản từ chối tài khoản ngoài HCMUT, qua đó kịp thời phát hiện và bổ sung kiểm thử hồi quy cho lỗi kẹt phiên Google Sign-In (`5772dc2`, `frontend/src/features/auth/googleSignInFlow.test.cjs`).
