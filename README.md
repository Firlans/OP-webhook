# OpenProject to Telegram Webhook Server (Go)

Server HTTP ringan berbasis Go (hanya menggunakan standard library) untuk menerima webhook dari **OpenProject** dan meneruskan notifikasinya ke **Telegram Bot**.

## Fitur

- Endpoint webhook `POST /webhook` dan `POST /webhooks/openproject`
- Command bot `/myroom` di Telegram (via long polling atau `POST /telegram/webhook`) untuk melihat `Chat ID` dan `Thread / Topic ID`
- Healthcheck endpoint `GET /healthz`
- Sinyal notifikasi otomatis ke `TELEGRAM_CHAT_ID` saat server pertama kali dijalankan (`STARTUP_NOTIFY`)
- Verifikasi HMAC signature `X-OpenProject-Signature` (`sha256=...` maupun `sha1=...`)
- Pemformatan pesan Telegram (HTML) untuk event `WorkPackage`, `Project`, `TimeEntry`, `Attachment`, `Activity` (komentar), dan fallback event umum
- Dukungan banyak Chat ID (`TELEGRAM_CHAT_ID` dipisah koma) serta topik supergroup (`TELEGRAM_THREAD_ID`)
- Filter event opsional (`ALLOWED_EVENTS`) dan filter keterlibatan pengguna (`FILTER_USER_ID`, `FILTER_USER_NAME`, `FILTER_IGNORE_SELF`)
- Graceful shutdown (`SIGINT` / `SIGTERM`)

## Konfigurasi

Salin `.env.example` menjadi `.env` lalu sesuaikan nilainya:

```bash
cp .env.example .env
```

Variabel lingkungan yang tersedia:

| Variabel | Wajib | Default | Keterangan |
| --- | --- | --- | --- |
| `TELEGRAM_BOT_TOKEN` | Ya | - | Token bot dari `@BotFather` |
| `TELEGRAM_CHAT_ID` | Disarankan | - | ID chat/grup/channel tujuan (bisa lebih dari satu, dipisah koma). Boleh dikosongkan dulu saat awal untuk mengambil ID lewat `/myroom` |
| `TELEGRAM_THREAD_ID` | Tidak | - | ID topic/thread pada grup forum Telegram |
| `TELEGRAM_POLLING` | Tidak | `true` | Aktifkan long polling `getUpdates` untuk command `/myroom` (set `false` jika memakai `POST /telegram/webhook`) |
| `STARTUP_NOTIFY` | Tidak | `true` | Kirim pesan sinyal ke `TELEGRAM_CHAT_ID` saat server pertama kali dijalankan |
| `OPENPROJECT_WEBHOOK_SECRET` | Tidak | - | Harus sama dengan *Signature secret* di OpenProject |
| `OPENPROJECT_BASE_URL` | Tidak | - | URL dasar OpenProject agar link di Telegram bisa diklik |
| `ALLOWED_EVENTS` | Tidak | semua | Daftar event yang diteruskan, mis. `work_package:created,work_package:updated` |
| `FILTER_USER_ID` | Tidak | - | Filter ID user OpenProject (dipisah koma) agar hanya notifikasi yang terkait user tersebut yang diteruskan |
| `FILTER_USER_NAME` | Tidak | - | Filter nama, username/login, email, atau `@mention` OpenProject (dipisah koma, case-insensitive) |
| `FILTER_IGNORE_SELF` | Tidak | `false` | Jika `true`, abaikan notifikasi yang dipicu oleh aksi diri sendiri (`actor` cocok dengan user filter) |
| `PORT` | Tidak | `8080` | Port HTTP server |
| `LOG_LEVEL` | Tidak | `info` | `debug`, `info`, `warn`, atau `error` |

## Menjalankan Server

```bash
go run ./cmd/server
```

Atau build menjadi binary:

```bash
go build -o bin/op-webhook.exe ./cmd/server
./bin/op-webhook.exe
```

## Menguji Unit Test

```bash
go test -v ./...
```

## Deployment otomatis ke VPS

Workflow `.github/workflows/deploy.yml` menjalankan test lalu deploy saat ada push ke branch `master` (atau bisa dijalankan manual dari tab **Actions**).

Siapkan hal berikut sebelum menjalankan workflow:

1. Pastikan repository sudah di-clone di VPS pada `/home/firlan/op-webhook`, branch `master`, dan user SSH dapat menjalankan Docker serta melakukan `git pull`.
2. Simpan `.env` berisi konfigurasi aplikasi di folder tersebut. Jangan commit `.env` ke repository.
3. Pastikan Docker dan Cloudflare Tunnel sudah dikonfigurasi. Workflow meneruskan SSH melalui `cloudflared access ssh`, dan container membuka port `8080` hanya pada `127.0.0.1`.
4. Tambahkan repository **Actions secrets** bernama `SSH_PRIVATE_KEY`, `VPS_HOST` (hostname Cloudflare Access SSH), dan `VPS_USER`.

Secret aplikasi seperti `TELEGRAM_BOT_TOKEN` dan `OPENPROJECT_WEBHOOK_SECRET` tetap dibaca dari `.env` di VPS; workflow tidak menyalinnya ke GitHub Actions.

## Mendapatkan Chat ID dengan `/myroom`

1. Isi `TELEGRAM_BOT_TOKEN` di `.env` (boleh kosongkan `TELEGRAM_CHAT_ID` dulu).
2. Jalankan server (`go run ./cmd/server`).
3. Undang bot ke grup/channel atau chat langsung, lalu kirim `/myroom` (atau `/myroom@username_bot` di grup).
4. Bot akan membalas dengan `Chat ID` (serta `Thread / Topic ID` jika berada di forum topic) beserta potongan konfigurasi `.env`.

## Konfigurasi di OpenProject

1. Buka **Administration** → **API and webhooks** → **Webhooks**.
2. Klik **+ Webhook**.
3. Isi **Payload URL** dengan alamat server Anda, misalnya `https://domain-anda.com/webhook`.
4. Isi **Signature secret** sesuai `OPENPROJECT_WEBHOOK_SECRET`.
5. Pilih event yang diinginkan (mis. Work Package Created / Updated) dan simpan.
