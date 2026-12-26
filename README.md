# FlashHelper

Ứng dụng kết nối sinh viên HCMUT để nhờ và hỗ trợ các việc nhỏ trong khuôn viên trường. MVP chỉ sử dụng cơ sở 2 (Đông Hòa), mã campus `donghoa`.

## Công nghệ

- Expo, React Native, TypeScript, React Navigation và Redux Toolkit cho frontend.
- Go 1.26.11, Gin, Wire, pgx và zerolog.
- PostgreSQL 16.
- REST API; contract được định nghĩa trong [openapi.yaml](openapi.yaml).

## Cấu trúc repository

```text
frontend/              Ứng dụng Expo cho Android và iOS
backend/
  cmd/server/          Khởi tạo và chạy HTTP server
  cmd/migrate/         CLI migration
  cmd/catalog/         CLI nạp catalog địa điểm được duyệt
  cmd/moderate/        CLI moderation nội bộ, xác thực bằng JWT qua stdin
  cmd/maintain/        CLI retention theo batch, dùng DB service role nội bộ
  cmd/specgen/         Sinh tài liệu Swagger từ contract
  internal/config/     Cấu hình môi trường
  internal/domain/     Entity và quy tắc nghiệp vụ
  internal/usecase/    Điều phối nghiệp vụ và interface repository
  internal/delivery/   HTTP router, parsing và response
  internal/infra/      PostgreSQL, transaction và logging
  migrations/          SQL, migration runner và kiểm thử
  data/locations.json  Catalog tòa nhà/khu vực cơ sở 2
  data/academic_rules.json  Quy tắc sàng lọc học thuật được embed vào server
  docs/                Tài liệu Swagger được sinh tự động
openapi.yaml           Contract API
```

Xem [hướng dẫn chạy frontend](frontend/README.md) để cài dependency và cấu hình URL API.

## Chạy backend

Cần Go theo phiên bản trong [backend/go.mod](backend/go.mod) và PostgreSQL 16.

Tạo `backend/.env` từ [backend/.env.example](backend/.env.example). Đặt thông tin database/role thực tế, `DB_HOST=127.0.0.1`, `DB_SSLMODE=disable` cho local, `JWT_SECRET_KEY` và `GOOGLE_SUBJECT_HMAC_KEY` ngẫu nhiên ít nhất 32 byte, khác nhau. Khai báo `GOOGLE_CLIENT_IDS`, `JWT_ISSUER`, `JWT_AUDIENCE` theo môi trường. `CORS_ORIGINS` nhận danh sách origin HTTP(S) tách bằng dấu phẩy; `TRUSTED_PROXIES` để trống khi chạy trực tiếp.

Tạo database và role trước, sau đó chạy:

```sh
cd backend
go run ./cmd/migrate up
go run ./cmd/migrate status
go run ./cmd/server
```

Server dùng port 8080 theo mặc định, kiểm tra kết nối DB trước khi listen và xử lý shutdown khi nhận Ctrl+C.

Swagger UI: `http://localhost:8080/api/docs/index.html`.

### Docker Compose

Tạo `backend/.env` theo hướng dẫn trên. Compose đặt `DB_HOST=postgres`, `DB_PORT=5432` cho API và các job trong mạng container; `APP_PORT` chọn cổng trên host (mặc định 8080), API trong container luôn nghe cổng 8080 và dùng Gin release mode. Chạy từ `backend/`:

```sh
docker compose up -d --build
```

Compose chạy PostgreSQL → migration → import catalog → API. API chỉ bắt đầu sau khi cả hai job hoàn tất thành công; healthcheck API kiểm tra HTTP qua Swagger UI. Image chứa các binary `server`, `migrate`, `catalog`, `moderate`, `maintain`; chỉ server và các job khởi tạo được tự chạy.

Sau lần build đầu, dùng `docker compose up -d --no-build --wait`. `docker compose down` giữ named volume PostgreSQL; up lại chạy kiểm tra migration và import catalog theo code, giữ ID/dữ liệu đã có. Không dùng `down -v` nếu cần giữ dữ liệu. Giữ cùng Compose project, cấu hình database và khóa JWT/HMAC giữa các lần chạy. Hướng dẫn chi tiết: [database migrations](backend/migrations/README.md).

## Phát triển và kiểm thử

Chạy từ `backend/`:

| Lệnh | Chức năng |
| --- | --- |
| `go test ./...` | Chạy bộ kiểm thử Go |
| `make build` | Build server và các CLI migrate/catalog/moderate/maintain vào `bin/` |
| `go run ./cmd/catalog -file data/locations.json` | Nạp catalog được duyệt theo code, giữ ID khi chạy lại |
| `go vet ./...` | Kiểm tra mã Go |
| `make wire` | Sinh dependency injection từ Wire provider |
| `go run ./cmd/specgen` | Sinh các file trong `backend/docs/` từ `openapi.yaml` |
| `go run ./cmd/specgen -check` | Kiểm tra Swagger khớp contract |

Integration test dùng PostgreSQL 16 với các biến môi trường:

- `MIGRATION_TEST_DATABASE_URL`: kiểm thử migration.
- `BACKEND_TEST_DATABASE_URL`: kiểm thử adapter transaction/notification.

Mỗi bộ test dùng schema riêng và bỏ qua integration test tương ứng khi thiếu URL.

## Catalog địa điểm

Compose tự chạy service `catalog` sau migration để nạp danh sách được duyệt. Nếu chạy ngoài Compose, dùng `go run ./cmd/catalog -file data/locations.json` từ `backend/`. CLI dùng `CATALOG_DATABASE_URL` nếu có, hoặc cấu hình `DB_*` từ môi trường/`.env`; không yêu cầu cấu hình OAuth/JWT. Đảm bảo URL operator và API cùng trỏ đúng database của môi trường. Server và migration không tự nạp catalog; đây là job riêng. Định dạng dữ liệu nằm trong [locations.json](backend/data/locations.json); API hồ sơ/catalog được mô tả trong [contract](openapi.yaml).

## Tài liệu

`POST /api/v1/requests` yêu cầu Bearer token, hồ sơ hoàn chỉnh và `Idempotency-Key` cho mỗi hành động tạo. Mỗi requester có tối đa 3 request hoạt động; mỗi request giữ 10 điểm và có deadline nhận việc 30 phút. Quy tắc học thuật trong `backend/data/academic_rules.json` được kiểm tra khi khởi tạo policy và cần rebuild server sau khi chỉnh sửa.

Các action `POST /api/v1/requests/{request_id}/accept`, `/withdraw`, `/mark-done`, `/complete`, `/cancel` dùng Bearer token và không nhận body. Server chạy worker expiry khi khởi động và mỗi phút, tối đa 100 requester mỗi batch; chỉ hết hạn request open chưa có helper, dùng chung quy tắc với API. Worker dừng trước khi đóng PostgreSQL pool.

Các API đọc gồm `GET /requests` với scope `nearby/requested/helped`, `GET /requests/{request_id}`, `GET /me/points` và `GET /me/contacts` dưới `/api/v1`. Danh sách dùng `limit/offset`; thống kê ví tính từ toàn bộ ledger được giữ, contacts gộp theo tài khoản từng tham gia request đã nhận. Meeting details chỉ trả cho participant đủ quyền: helper đọc snapshot trên assignment đến `ended_at +24h`, requester đọc bản nguồn trên request đến `closed_at +24h`. Snapshot được tạo trong transaction accept, độc lập giữa các lần nhận việc.

Chat dùng `GET/POST /api/v1/requests/{request_id}/messages`, gắn với từng assignment. POST nhận `{ "text": "..." }` và `Idempotency-Key`, giữ nguyên nội dung và chỉ tạo mới khi request đang in_progress/awaiting_confirmation. Requester đọc lịch sử các assignment khi có helper current/retained; helper chỉ đọc assignment hiện tại/retained của mình. Tại `ended_at +24h` của từng assignment, API ngừng trả nội dung chat dù dữ liệu chưa được purge.

Notification trong app dùng polling qua `GET /api/v1/notifications`, phân trang bằng `limit/offset`, sắp mới nhất trước. `unread_count` tính trên toàn bộ notification của user. `PATCH /api/v1/notifications/read` nhận `{ "ids": [1, 2] }`; mọi ID phải thuộc user đang đăng nhập, nếu có ID không thuộc user thì trả 403 và không cập nhật cả lô. Gọi lại không đổi thời điểm đã đọc. Tắt `notifications_enabled` chỉ ngừng tạo mới, vẫn giữ và đọc được lịch sử.

Review dùng `GET/POST /api/v1/requests/{request_id}/reviews`, chỉ cho requester và helper cuối của request completed. POST cần `Idempotency-Key`, nhận `rating` nguyên 1–5 và `feedback_text` tùy chọn tối đa 1000 ký tự sau khi đổi CRLF/CR thành LF, trim ngoài và chuẩn hóa NFC. Mỗi bên có một review cho assignment cuối; replay cùng key/input trả review hiện tại, không sửa hoặc tạo thêm. Hai API không nhận query parameters; feedback chỉ hiển thị cho hai bên, còn PublicUser chỉ có rating average/count từ review còn giữ.

Report dùng `GET/POST /api/v1/requests/{request_id}/reports`. Requester (khi yêu cầu đã từng có helper nhận giúp) và helper từng tham gia được gửi report kể cả sau withdraw/closure, chỉ đọc report của mình. POST cần `Idempotency-Key`, `reason_code`, `reason` và tùy chọn tối đa 20 `message_ids` khác nhau cùng assignment còn quyền đọc. Snapshot evidence chỉ chứa message được chọn; API user không trả snapshot. Report của participant hiện tại có thể chặn settlement; report terminal không mở lại điểm.

Moderator dùng `go run ./cmd/moderate <action>` với role `moderator` trong database, cấp riêng qua quản trị. CLI đọc JWT từ stdin, kiểm tra phiên/role hiện tại và cấm tự xử vụ việc. Các action: `hold`, `release-hold`, `dismiss`, `resolve`, `complete`, `cancel`, `evidence`, `suspend`, `unsuspend`, `queue`. `hold/release-hold` bắt buộc `--reason`; `evidence` và suspension cũng cần lý do để audit. Hold độc lập với report và không tự hết hạn; settlement không bỏ qua blocker khác. `resolve` đóng report không settlement. `queue --limit 50` liệt kê tối đa 1–100 report chưa xử lý, ưu tiên blocker rồi vụ cũ nhất, không trả evidence. Build CLI bằng `go build -o bin/moderate.exe ./cmd/moderate` từ `backend/`; `make build` cũng tạo binary này. CLI dùng cùng cấu hình `.env` như server và không tự chạy migration.

Ví dụ PowerShell, JWT được cấp qua biến môi trường của phiên thao tác:

```powershell
$env:MODERATOR_ACCESS_TOKEN | go run ./cmd/moderate hold --request-id 123 --reason "Cần điều tra"
$env:MODERATOR_ACCESS_TOKEN | go run ./cmd/moderate release-hold --request-id 123 --reason "Đã kết thúc điều tra"
$env:MODERATOR_ACCESS_TOKEN | go run ./cmd/moderate resolve --request-id 123 --report-id 456 --reason "Đã xác minh"
$env:MODERATOR_ACCESS_TOKEN | go run ./cmd/moderate complete --request-id 123 --report-id 456 --reason "Xác nhận hoàn thành sau resolution"
```

Tài khoản suspended vẫn đăng nhập và đọc lịch sử, gửi report, chat hoặc kết thúc việc hiện tại theo quyền/state thông thường. Tài khoản này không tạo/nhận việc mới, sửa profile/tạo review hoặc browse nearby; request của owner suspended cũng bị loại khỏi nearby. Đình chỉ/gỡ đình chỉ thu hồi phiên cũ, không tự settlement.

## Xóa tài khoản và retention

`DELETE /api/v1/me` nhận Bearer token và body `{ "id_token": "<Google ID token mới>" }`. Client chủ động xác thực lại Google; backend xác minh token cùng subject HMAC với tài khoản và `iat` không quá 5 phút, không ở tương lai. Nếu còn request hoạt động với vai trò requester/current helper, trả `409 ACTIVE_REQUESTS_EXIST`. Xóa thành công trả 204, thu hồi mọi phiên, xóa thông tin cá nhân/vị trí/notification/review do user viết, gỡ quyền moderator và đóng băng điểm. Bản ghi user tối thiểu vẫn bảo toàn FK/ledger; PublicUser hiển thị “Tài khoản đã xóa” với `is_verified=false`.

Cùng Google subject không đăng ký lại được trong 180 ngày từ lúc xóa (`409 ACCOUNT_RECENTLY_DELETED`). Sau hạn HMAC được bỏ và đăng ký tạo tài khoản mới, không phục hồi ID, điểm hoặc dữ liệu cũ. Hệ thống không lưu Google subject thô. Notification không có TTL 30 ngày; chỉ xóa khi tài khoản sở hữu bị xóa.

CLI maintenance chạy một batch rồi thoát, không cần Google/JWT hoặc JWT moderator:

```sh
go build -o bin/maintain.exe ./cmd/maintain
go run ./cmd/maintain -batch-size 100 -timeout 1m
```

Từ `backend/`, cấu hình `MAINTENANCE_DATABASE_URL` qua môi trường/`.env`; khi vắng biến này CLI dùng `DB_*`. Dùng DB service role nội bộ riêng, không dùng role migration: cần SELECT/khóa các user, location, request, assignment và report; UPDATE các cột retention/vị trí; DELETE `chat_messages`. Không cần quyền DDL, sửa ledger, settlement hoặc role tài khoản. Việc cấp quyền được thực hiện khi triển khai, không tự tạo role trong CLI.

Mỗi lần chạy xét tối đa `batch-size` user và `batch-size` request (1–1000, mặc định 100), mỗi tài nguyên trong một transaction. CLI purge vị trí sau 15 phút; chat và snapshot chỉ dẫn của assignment sau `ended_at +24h`; chỉ dẫn nguồn trên request sau `closed_at +24h`; evidence đã xử lý sau 180 ngày; HMAC tài khoản đã xóa sau 180 ngày. Bản ghi nghiệp vụ/metadata, report chưa xử lý, hold, ledger và notification không bị job xóa hoặc tự settlement. API áp dụng thời hạn truy cập ngay cả khi job chưa chạy; job chạy lại an toàn.

Khi triển khai, lên lịch mỗi phút bằng cron hoặc Windows Task Scheduler, đặt thư mục làm việc `backend/` và cấp biến môi trường cho service account; ví dụ command của Task Scheduler là `bin/maintain.exe -batch-size 100 -timeout 1m`. Theo dõi exit code, JSON counters (`locations`, `subject_hmacs`, `messages`, `assignments`, `request_details`, `evidence`, `failed`) và backlog; tăng tần suất/batch trong giới hạn nếu cần. Một resource lỗi rollback riêng; các resource trước đó đã commit được phản ánh trong counters, lần chạy kế tiếp tiếp tục dữ liệu còn lại. Không ghi nội dung riêng tư vào log. Moderator rà soát định kỳ `queue` cho các report tồn đọng; maintenance không thay thế công việc này.

## Landing Page và hỗ trợ xóa tài khoản

Source: [FlashHelper-LandingPage](https://github.com/FlashHelper/FlashHelper-LandingPage). Ba route công khai là `/delete-account`, `/privacy-policy`, `/support`; trang hỗ trợ cung cấp email tiếp nhận yêu cầu ngoài ứng dụng và Privacy Policy công bố retention.

Trước production, cấu hình `PUBLIC_SITE_URL` và `SUPPORT_EMAIL` thật, chạy `node scripts/configure-site.mjs --production` trong repo Landing Page và deploy file `public-config.js` cùng các trang. Script từ chối cấu hình production thiếu/không hợp lệ; domain và email không hardcode. Static host phải phục vụ directory index cho ba route (có thể redirect thêm dấu `/` cuối).

Người còn request hoạt động mà không thể tự kết thúc liên hệ email được công bố tại `/support`. Moderator xác minh quyền sở hữu trước khi xử lý request qua CLI P07; không yêu cầu gửi JWT, Google token hoặc mật khẩu qua email, không bỏ qua Google reauthentication của endpoint xóa. MVP không có ticket system, Support API hoặc Admin Dashboard.

- [API contract](openapi.yaml).
- [Hướng dẫn migration](backend/migrations/README.md).
- [Catalog địa điểm](backend/data/locations.json).
- [Academic rules](backend/data/academic_rules.json).
- [Wiki dự án](https://github.com/FlashHelper/FlashHelper/wiki).
- [Figma UI/UX](https://www.figma.com/design/nRJqtp18OmmvtpIUwVM2E2/FlashHelper-UI-UX?node-id=17-2&t=AYFDbKb7pbSy7PMZ-1).
