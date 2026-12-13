# FlashHelper

Ứng dụng kết nối sinh viên HCMUT để nhờ và hỗ trợ các việc nhỏ trong khuôn viên trường.

## Công nghệ

- Go 1.26.11, Gin, Wire, pgx và zerolog.
- PostgreSQL 16.
- REST API; contract được định nghĩa trong [openapi.yaml](openapi.yaml).

## Cấu trúc repository

```text
backend/
  cmd/server/          Khởi tạo và chạy HTTP server
  cmd/migrate/         CLI migration
  cmd/specgen/         Sinh tài liệu Swagger từ contract
  internal/config/     Cấu hình môi trường
  internal/domain/     Entity và quy tắc nghiệp vụ
  internal/usecase/    Điều phối nghiệp vụ và interface repository
  internal/delivery/   HTTP router, parsing và response
  internal/infra/      PostgreSQL, transaction và logging
  migrations/          SQL, migration runner và kiểm thử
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
| `make build` | Build server và migration CLI vào `bin/` |
| `go vet ./...` | Kiểm tra mã Go |
| `make wire` | Sinh dependency injection từ Wire provider |
| `go run ./cmd/specgen` | Sinh các file trong `backend/docs/` từ `openapi.yaml` |
| `go run ./cmd/specgen -check` | Kiểm tra Swagger khớp contract |

Integration test dùng PostgreSQL 16 với các biến môi trường:

- `MIGRATION_TEST_DATABASE_URL`: kiểm thử migration.
- `BACKEND_TEST_DATABASE_URL`: kiểm thử adapter transaction/notification.

Mỗi bộ test dùng schema riêng và bỏ qua integration test tương ứng khi thiếu URL.

## Tài liệu

- [API contract](openapi.yaml).
- [Hướng dẫn migration](backend/migrations/README.md).
- [Wiki dự án](https://github.com/FlashHelper/FlashHelper/wiki).
- [Figma UI/UX](https://www.figma.com/design/H3S78h7mEmuHskH11qdcGS/FlashHelper-UI-UX).
