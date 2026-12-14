# FlashHelper

Ứng dụng kết nối sinh viên HCMUT để nhờ và hỗ trợ các việc nhỏ trong khuôn viên trường. MVP chỉ sử dụng cơ sở 2 (Đông Hòa), mã campus `donghoa`.

## Công nghệ

- Go 1.26.11, Gin, Wire, pgx và zerolog.
- PostgreSQL 16.
- REST API; contract được định nghĩa trong [openapi.yaml](openapi.yaml).

## Cấu trúc repository

```text
backend/
  cmd/server/          Khởi tạo và chạy HTTP server
  cmd/migrate/         CLI migration
  cmd/catalog/         CLI nạp catalog địa điểm được duyệt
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

Dùng `DB_HOST=postgres` và `APP_PORT=8080` trong `backend/.env`, rồi chạy từ `backend/`:

```sh
docker compose up -d --build
```

Compose chạy PostgreSQL, migration và API theo thứ tự phụ thuộc. Hướng dẫn chi tiết: [database migrations](backend/migrations/README.md).

## Phát triển và kiểm thử

Chạy từ `backend/`:

| Lệnh | Chức năng |
| --- | --- |
| `go test ./...` | Chạy bộ kiểm thử Go |
| `make build` | Build server, migration và catalog CLI vào `bin/` |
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

Sau khi chạy migration, nạp danh sách được duyệt bằng `go run ./cmd/catalog -file data/locations.json` từ `backend/`. CLI dùng `CATALOG_DATABASE_URL` nếu có, hoặc cấu hình `DB_*` từ môi trường/`.env`; không yêu cầu cấu hình OAuth/JWT. Server và migration không tự nạp catalog. Định dạng dữ liệu nằm trong [locations.json](backend/data/locations.json); API hồ sơ/catalog được mô tả trong [contract](openapi.yaml).

## Tài liệu

`POST /api/v1/requests` yêu cầu Bearer token, hồ sơ hoàn chỉnh và `Idempotency-Key` cho mỗi hành động tạo. Mỗi requester có tối đa 3 request hoạt động; mỗi request giữ 10 điểm và có deadline nhận việc 30 phút. Quy tắc học thuật trong `backend/data/academic_rules.json` được kiểm tra khi khởi tạo policy và cần rebuild server sau khi chỉnh sửa.

Các action `POST /api/v1/requests/{request_id}/accept`, `/withdraw`, `/mark-done`, `/complete`, `/cancel` dùng Bearer token và không nhận body. Server chạy worker expiry khi khởi động và mỗi phút, tối đa 100 requester mỗi batch; chỉ hết hạn request open chưa có helper, dùng chung quy tắc với API. Worker dừng trước khi đóng PostgreSQL pool.

Các API đọc gồm `GET /requests` với scope `nearby/requested/helped`, `GET /requests/{request_id}`, `GET /me/points` và `GET /me/contacts` dưới `/api/v1`. Danh sách dùng `limit/offset`; thống kê ví tính từ toàn bộ ledger được giữ, contacts gộp theo tài khoản từng tham gia request đã nhận. Meeting details chỉ trả cho participant đủ quyền và bị ẩn sau khi request đóng 24 giờ.

Chat dùng `GET/POST /api/v1/requests/{request_id}/messages`, gắn với từng assignment. POST nhận `{ "text": "..." }` và `Idempotency-Key`, giữ nguyên nội dung và chỉ tạo mới khi request đang in_progress/awaiting_confirmation. Requester đọc lịch sử các assignment khi có helper current/retained; helper chỉ đọc assignment hiện tại/retained của mình. Sau đóng 24 giờ, API ngừng trả nội dung chat dù dữ liệu chưa được purge.

- [API contract](openapi.yaml).
- [Hướng dẫn migration](backend/migrations/README.md).
- [Catalog địa điểm](backend/data/locations.json).
- [Academic rules](backend/data/academic_rules.json).
- [Wiki dự án](https://github.com/FlashHelper/FlashHelper/wiki).
- [Figma UI/UX](https://www.figma.com/design/H3S78h7mEmuHskH11qdcGS/FlashHelper-UI-UX).
