# Database migrations

Schema PostgreSQL 16 gồm bốn file khởi tạo. SQL migration không chứa seed; Compose có job catalog riêng chạy sau migration. Runner nhúng SQL vào binary `migrate`, độc lập với HTTP server và không cần thư mục SQL lúc chạy.

| Version | Nội dung |
| --- | --- |
| 0001 | Users Google và locations, chỉ dùng campus `donghoa` |
| 0002 | Requests, lịch sử assignments, ledger điểm và moderator hold độc lập |
| 0003 | Chat theo assignment và notifications |
| 0004 | Reviews, reports và moderation audit |

Schema khởi tạo gồm bốn file `0001`–`0004`. Bảng locations/users chỉ chấp nhận campus `donghoa` ngay trong `0001`; `users.home_campus` vẫn cho phép NULL khi chưa hoàn chỉnh hồ sơ. Compose tự nạp [data/locations.json](../data/locations.json) bằng service `catalog` sau migration. Khi chạy trực tiếp, nạp riêng bằng `go run ./cmd/catalog -file data/locations.json`. Runner và HTTP server không tự seed. Xem [README chính](../../README.md).

Khởi tạo trực tiếp 10 bảng nghiệp vụ. UNIQUE index `(reviewer_id, client_key)` và `(reporter_id, client_key)` hỗ trợ truy vấn/FK theo các cột đầu này.

`users.role` chỉ nhận `user/moderator`, không được public API sửa. `requests.moderation_hold` lưu tối đa một hold hoạt động; hold yêu cầu status disputed, và `disputed_from_status` cho phép open/in_progress/awaiting_confirmation. Hold không tự hết hạn; report blockers và hold được kiểm tra cùng transaction trước settlement.

Lần khởi tạo đầu cần DB trống. Runner không tự drop bảng, xóa volume hay sửa checksum để ép chạy.

## Chạy bằng Compose

Tạo `backend/.env` theo README chính. Chạy từ `backend`:

```sh
docker compose up -d --build
docker compose run --rm migrate ./migrate status
```

Service `migrate` chờ PostgreSQL healthy, chạy `./migrate up` rồi thoát. Service `catalog` chờ migration thành công rồi import catalog; API chờ cả migration và catalog thành công. Hai job thoát với code 0 là trạng thái bình thường. Schema được quản lý bởi runner thay cho mount `/docker-entrypoint-initdb.d`. Chạy riêng khi cần:

```sh
docker compose up -d postgres
docker compose run --rm --build migrate ./migrate up
```

Khi có bảng trùng tên nhưng chưa có lịch sử tương ứng, migration dừng và rollback; không ghi đè hoặc tự xóa dữ liệu. Những lần nâng schema tiếp theo giữ nguyên volume và chỉ áp dụng version mới.

## Chạy trực tiếp / triển khai

Từ `backend`, cung cấp `MIGRATION_DATABASE_URL` bằng biến môi trường hoặc `.env`, dùng role migration và TLS phù hợp môi trường. Không truyền DSN trên command line. Nếu không có URL, runner yêu cầu đủ `DB_HOST`, `DB_PORT`, `DB_USER`, `DB_PASSWORD`, `DB_NAME`; `DB_SSLMODE` tùy chọn. `.env.example` dùng `DB_HOST=127.0.0.1` cho local; khi chạy trong mạng Compose, đổi thành `DB_HOST=postgres`. Runner dừng nếu `.env` tồn tại nhưng không đọc hoặc parse được; khi không có file này, dùng cấu hình từ môi trường.

```sh
go run ./cmd/migrate status
go run ./cmd/migrate up
# Hoặc sau khi build:
go build -o bin/migrate ./cmd/migrate
./bin/migrate -timeout 5m up
```

`make migrate` và `make migrate-status` gọi cùng các lệnh Go. `status` kiểm tra checksum, in applied/pending và không thay đổi DB.

Khi rollout, chạy migration bằng một job duy nhất trước khi bật API phiên bản mới. Không để các replica tự chạy DDL. Compose local dùng `DB_*` chung; staging/production cung cấp `MIGRATION_DATABASE_URL` riêng cho job migration, dùng role runtime chỉ có quyền nghiệp vụ cần thiết, không sở hữu schema hoặc ghi `schema_migrations`.

## Lịch sử và tính nguyên tử

Runner ghi `version`, tên file, SHA-256 và `applied_at` vào `schema_migrations`. Checksum chuẩn hóa CRLF thành LF để hỗ trợ checkout Windows. Trước lần áp dụng thực tế đầu tiên, có thể chỉnh sửa/gộp các file khởi tạo và cập nhật test/tài liệu tương ứng. Sau khi đã áp dụng vào DB cần giữ, không sửa/xóa/đổi tên version đã áp dụng; thêm version tiếp theo, tăng liên tiếp, không trùng hoặc bỏ số. Runner vẫn từ chối checksum thay đổi, version mới hơn binary hoặc lịch sử thiếu version ở giữa.

Advisory lock theo transaction tuần tự hóa các runner đồng thời. Tất cả version còn thiếu và các bản ghi lịch sử được chạy trong **một transaction**. Bất kỳ lỗi nào đều rollback cả lần nâng cấp; lock tự giải phóng. SQL không được chứa `BEGIN`/`COMMIT`, `CREATE INDEX CONCURRENTLY` hoặc câu lệnh không chạy trong transaction. Không có lệnh `down`; dùng migration sửa tiếp hoặc quy trình restore backup đã kiểm chứng.

## Ranh giới schema và nghiệp vụ

CHECK/UNIQUE/FK bảo vệ kiểu dữ liệu, trạng thái/settlement, một assignment hiện tại, idempotency và một settlement điểm cho mỗi request. Trigger ledger chỉ yêu cầu request_id ở thời điểm INSERT cho event request; FK được phép SET NULL khi request đã purge. Review/report cũng có unique key theo người gửi để replay không tạo resource mới.

Quyền truy cập, requester không tự nhận việc, review đúng hai bên của assignment cuối đã completed, quyết định report, cân bằng ledger/ví, cập nhật `updated_at` và lịch purge vẫn phải thực hiện trong transaction use case/worker. Schema không tự cộng/trừ balance, xác thực Google hoặc xóa dữ liệu theo thời gian. Service phải cấp `created_at`/`expires_at` nhất quán nếu ghi timestamp tường minh; mặc định DB đặt deadline đúng 30 phút.

Schema pre-deployment giữ bốn file khởi tạo. `request_assignments.meeting_details` chứa snapshot tạo trong transaction accept; CHECK yêu cầu snapshot trước purge, chỉ cho đặt NULL với `private_purged_at >= ended_at +24h`. Bản nguồn trên request có thời hạn `closed_at +24h`, độc lập assignment. Maintenance xóa chat đã hết hạn và các giá trị private, không xóa request/assignment/report, không sửa ledger hoặc settlement. Evidence đã xử lý được đặt NULL sau 180 ngày, metadata/kết quả vẫn giữ. Notification không có hạn 30 ngày.

Tài khoản deleted bắt buộc bỏ thông tin cá nhân/vị trí và role moderator; HMAC chỉ còn tối đa 180 ngày để chặn đăng ký lại. User tombstone vẫn giữ khi cần tham chiếu FK/ledger/lịch sử, không hard delete trong MVP. FK SET NULL bảo vệ lịch sử nếu có nghiệp vụ xóa được duyệt trong tương lai; sự tồn tại của FK không tự cấp phép purge bản ghi nghiệp vụ. Runtime không được sửa/xóa ledger tùy ý; cấp service role riêng cho CLI maintenance theo hướng dẫn ở README gốc.

## Kiểm thử

```sh
go test ./...
```

Để chạy integration test, đặt `MIGRATION_TEST_DATABASE_URL` trỏ tới PostgreSQL 16 dùng cho kiểm thử và chạy:

```sh
go test ./migrations -v
```

Test tạo schema có tên riêng rồi dọn chính schema đó, không thao tác vào schema ứng dụng. Kiểm tra DB trống, không ghi đè bảng hiện có, chạy lại, checksum/history, rollback khi DDL lỗi, các ràng buộc điểm/assignment và FK khi purge. Nếu không đặt URL, integration test được skip.
