# FlashHelper

Ứng dụng kết nối sinh viên HCMUT để nhờ và hỗ trợ các việc nhỏ trong khuôn viên trường.

## Công nghệ và phạm vi

- **Mobile:** React Native.
- **Backend:** Go, Gin, Wire, pgx; REST API và polling.
- **Database:** PostgreSQL 16.
- **Đăng nhập:** Google, chỉ chấp nhận email thuộc `hcmut.edu.vn`; không có OTP riêng.
- **MVP:** hồ sơ, yêu cầu giúp đỡ, nhận việc trực tiếp, chat chữ, thông báo trong app, điểm, đánh giá, báo cáo và xóa tài khoản. Vị trí chọn từ danh mục khu vực/tòa nhà.

React Native + Go + PostgreSQL phù hợp với phạm vi này: dùng một backend theo module, một database và job định kỳ; chưa cần Redis, WebSocket hoặc PostGIS. Thông số vận hành phải được đo trên staging.

## Tài liệu

- [Wiki dự án](https://github.com/FlashHelper/FlashHelper/wiki): nghiên cứu, bối cảnh sản phẩm và nội dung chi tiết.
- [Figma UI/UX](https://www.figma.com/design/H3S78h7mEmuHskH11qdcGS/FlashHelper-UI-UX): các luồng màn hình FlashHelper được đối chiếu trong draft.
- [REQUIRE.md](REQUIRE.md): câu trả lời và các quyết định đầu vào.
- [DRAFTDB.md](DRAFTDB.md): thiết kế DB đề xuất, transaction, quyền truy cập, lưu trữ và migration.
- [openapi.yaml](openapi.yaml): contract API mục tiêu; Swagger được đồng bộ từ file này.

Schema theo `DRAFTDB.md` đã được triển khai trong [backend/migrations](backend/migrations/README.md), gồm migration SQL và runner có version/checksum. Chưa tạo seed hoặc triển khai API nghiệp vụ.

## Chạy backend hiện tại

Cần Docker Compose. Nếu chạy Go trực tiếp, dự án dùng **Go 1.26.11** theo [backend/go.mod](backend/go.mod), đồng bộ với Docker build. Với `GOTOOLCHAIN=auto` (mặc định), lệnh Go tự chọn/tải phiên bản cần thiết khi chạy trong `backend`; không ép `GOTOOLCHAIN=local` nếu Go hệ thống cũ hơn. Xem [Go toolchains](https://go.dev/doc/toolchain).

Tạo `backend/.env` với cấu hình **local** và thay các giá trị mẫu trước khi chạy:

```dotenv
APP_PORT=8080
DB_HOST=postgres
DB_PORT=5432
DB_USER=flashhelper
DB_PASSWORD=replace-with-a-local-password
DB_NAME=flashhelper
JWT_SECRET_KEY=replace-with-a-long-random-local-secret
```

```sh
cd backend
docker compose up -d --build
```

Swagger UI: `http://localhost:8080/api/docs/index.html`.

Compose chạy service `migrate` một lần sau khi PostgreSQL sẵn sàng và trước khi khởi động API. Chuỗi migration bắt đầu trực tiếp bằng users Google và chia theo 4 cụm chức năng; không còn schema username/password hoặc bước chuyển đổi legacy. Lần khởi tạo đầu cần DB trống; các lần sau dùng lịch sử version/checksum. Xem [hướng dẫn migration](backend/migrations/README.md) để kiểm tra version, chạy riêng và triển khai bằng role migration.

## Phát triển

Chạy từ thư mục `backend`:

```sh
go test ./...
go build ./cmd/server
go build ./cmd/migrate
go run ./cmd/specgen -check
```

Sau khi sửa `openapi.yaml`, chạy `go run ./cmd/specgen` để cập nhật các file trong `backend/docs`. Swagger mô tả contract mục tiêu, không xác nhận endpoint đã có trong code.

Frontend React Native chưa có trong snapshot repository này. Cấu hình Google OAuth client ID, domain được phép, JWT và worker cho triển khai được mô tả trong `DRAFTDB.md`.
