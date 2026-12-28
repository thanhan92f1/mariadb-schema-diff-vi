> [English](README.md) | **Tiếng Việt**

# mariadb-schema-diff-vi

[![CI](https://github.com/thanhan92f1/mariadb-schema-diff-vi/actions/workflows/ci.yml/badge.svg)](https://github.com/thanhan92f1/mariadb-schema-diff-vi/actions/workflows/ci.yml)

> Dự án cá nhân độc lập. Không phải sản phẩm chính thức của, và không được
> MariaDB Foundation hay MariaDB plc bảo trợ. MariaDB là nhãn hiệu của MariaDB plc / MariaDB Foundation.

So sánh hai schema MariaDB và sinh ra **chuỗi câu lệnh `ALTER` theo đúng thứ tự**
để biến schema thứ nhất thành schema thứ hai. Mỗi phía có thể là một file DDL
(`CREATE TABLE …` lấy từ `SHOW CREATE TABLE`, `mariadb-dump --no-data` hoặc tự
viết) hoặc một **cơ sở dữ liệu đang chạy** (danh sách bảng lấy từ
`information_schema.TABLES`, định nghĩa đọc bằng `SHOW CREATE TABLE`).

* So sánh bảng, cột (thêm cột đúng vị trí bằng `AFTER`), chỉ mục (kể cả chỉ mục
  tiền tố, `DESC`, `FULLTEXT`, `SPATIAL`, `VECTOR`), khoá ngoại, ràng buộc
  `CHECK`, engine, bảng mã/collation và chú thích của bảng.
* Thứ tự an toàn: xoá khoá ngoại thay đổi → tạo bảng mới → sửa bảng hiện có (gộp
  các thay đổi an toàn vào một `ALTER TABLE`) → thêm khoá ngoại → xoá bảng bị bỏ
  (bảng tham chiếu được xoá trước).
* Bỏ qua khác biệt chỉ về cách viết (`int(11)` và `int`, `DEFAULT NULL`,
  `CHARSET` và `CHARACTER SET`, `CURRENT_TIMESTAMP` và `current_timestamp()`,
  `'0'` và `0`, tên chỉ mục/ràng buộc do MariaDB tự đặt), nên file viết tay và
  kết quả `SHOW CREATE TABLE` được coi là giống nhau.
* **Đánh dấu thay đổi rủi ro**: xoá bảng, xoá cột, thu hẹp hoặc đổi kiểu dữ liệu
  (nới rộng `varchar`, số nguyên, `text`/`blob`, `decimal` được coi là an toàn),
  thêm `NOT NULL`, đổi bảng mã, đổi engine. Mỗi thay đổi rủi ro là một câu lệnh
  riêng kèm cảnh báo; `-safe` biến chúng thành chú thích, `-fail-on-destructive`
  trả mã thoát 1.
* Chú thích bằng tiếng Việt (mặc định) hoặc tiếng Anh. Một file chạy duy nhất.

## Cài đặt

Tải bản dựng sẵn cho Linux, macOS, Windows ở
[trang releases](https://github.com/thanhan92f1/mariadb-schema-diff-vi/releases)
(kiểm tra `SHA256SUMS`) hoặc cài bằng Go 1.23+:

```sh
go install github.com/thanhan92f1/mariadb-schema-diff-vi/cmd/mariadb-schema-diff-vi@v0.1.0
```

## Bắt đầu nhanh

```console
$ mariadb-schema-diff-vi testdata/v1.sql testdata/v2.sql
-- mariadb-schema-diff-vi
-- Nguồn: testdata/v1.sql
-- Đích: testdata/v2.sql
-- 9 câu lệnh, 3 có rủi ro mất dữ liệu.

ALTER TABLE `orders` DROP FOREIGN KEY `fk_orders_customer`;

CREATE TABLE `order_items` ( … );

ALTER TABLE `customers`
  DROP KEY `idx_phone`,
  ADD COLUMN `province` varchar(50) DEFAULT NULL AFTER `full_name`,
  MODIFY COLUMN `phone` varchar(30) DEFAULT NULL,
  ADD KEY `idx_province` (`province`),
  COMMENT='Khách hàng';

-- CẢNH BÁO: đổi kiểu cột `customers`.`email` (có thể cắt bớt hoặc làm sai dữ liệu)
ALTER TABLE `customers` MODIFY COLUMN `email` varchar(80) NOT NULL;
…
-- CẢNH BÁO: xoá bảng `legacy_log` (mất toàn bộ dữ liệu)
DROP TABLE `legacy_log`;
```

### Ví dụ thường dùng

```sh
# So sánh CSDL đang chạy với schema trong repo, các lệnh rủi ro để dạng chú thích
export MARIADB_PASSWORD='…'          # hoặc ghi trong URL
mariadb-schema-diff-vi -safe "mariadb://app@<may-chu-csdl>:3306/shop?tls=true" schema.sql > migrate.sql

# So sánh staging và production (chỉ đọc, không thay đổi gì)
mariadb-schema-diff-vi "mariadb://doc@<staging>/shop" "mariadb://doc@<production>/shop"

# Trong CI: chặn pull request nếu schema mới xoá cột hoặc thu hẹp kiểu dữ liệu
mariadb-schema-diff-vi -fail-on-destructive schema-cu.sql schema-moi.sql
```

Nên dùng một tài khoản chỉ có quyền đọc (`SELECT` + `SHOW VIEW` là đủ để chạy
`SHOW CREATE TABLE`) khi so sánh CSDL đang chạy. Công cụ không bao giờ tự chạy
các câu lệnh sinh ra.

## Cách dùng

```text
mariadb-schema-diff-vi [cờ] NGUỒN ĐÍCH

NGUỒN, ĐÍCH   file DDL, "-" (stdin) hoặc mariadb://user[:mật-khẩu]@host[:cổng]/csdl[?tls=true|skip-verify|preferred]

-safe                  biến các câu lệnh rủi ro thành chú thích
-fail-on-destructive   thoát với mã 1 nếu có câu lệnh rủi ro (dùng trong CI)
-lang vi|en            ngôn ngữ chú thích (mặc định vi)
-o FILE                ghi kết quả ra FILE
-timeout 30s           thời gian chờ khi kết nối CSDL
-version               in phiên bản
```

Mã thoát: 0 thành công, 1 có câu lệnh rủi ro (khi dùng `-fail-on-destructive`), 2 lỗi.

### Giới hạn

* Không nhận ra việc đổi tên cột: sẽ hiện thành xoá + thêm (có cảnh báo). Khi đó
  hãy tự viết `ALTER TABLE … RENAME COLUMN`.
* Không đổi thứ tự các cột đã có; không so sánh partition, `PERIOD`, trigger,
  view và routine.
* Chỉ đọc các câu `CREATE TABLE` trong file; `ALTER TABLE` / `CREATE INDEX` trong
  file sẽ bị bỏ qua kèm cảnh báo. Hãy chạy migration trên một CSDL nháp rồi so
  sánh trực tiếp.
* Luôn đọc lại kịch bản và chạy thử trên bản sao trước khi áp dụng cho
  production. Với bảng lớn, cân nhắc công cụ thay đổi schema trực tuyến.

## Phát triển

```sh
gofmt -l . && go vet ./... && go test ./...
# kiểm thử khứ hồi với máy chủ thật:
MARIADB_TEST_DSN='root:<mật-khẩu>@tcp(127.0.0.1:3306)/' go test ./internal/live -v
```

CI chạy kiểm thử khứ hồi trên MariaDB 10.11, 11.4 và 11.8: nạp `v1.sql`, kiểm
tra file và `SHOW CREATE TABLE` giống nhau, áp dụng migration sang `v2.sql`,
đọc lại CSDL và yêu cầu không còn khác biệt.

## Giấy phép

[MIT](LICENSE)
