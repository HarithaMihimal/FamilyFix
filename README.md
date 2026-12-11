# FamilyFlix

FamilyFlix is a self-hosted movie library for a home network. It includes a Go API, a React web interface, SQLite storage, user accounts, and video streaming with HTTP range support.

## Run with Docker (recommended)

Requirements: Git and Docker Desktop (or Docker Engine with the Compose plugin).

```sh
git clone https://github.com/HarithaMihimal/FamilyFix.git
cd FamilyFix
docker compose up --build -d
docker compose logs familyflix
```

Open [http://localhost:3000](http://localhost:3000). On first startup, FamilyFlix prints a randomly generated admin password in the logs. Sign in as `admin` (or the configured admin username) and change that password after signing in. The generated password is printed only once; save it before removing the container.

Put movie files in the repository's `movies` folder, or upload them from the admin interface. The app scans that folder on startup and when the library is refreshed. Database and session-key data are stored in the persistent `familyflix-data` Docker volume.

Useful commands:

```sh
docker compose logs -f familyflix  # follow application logs
docker compose down                # stop the app; keep its data
docker compose up -d               # start it again
```

`docker compose down -v` removes the database and session key stored in the Docker volume. Use it only when you intend to reset the app; movie files in `movies` are not removed.

To choose the initial admin credentials, set these variables before starting Compose:

```sh
FAMILYFLIX_ADMIN_USERNAME=admin FAMILYFLIX_ADMIN_PASSWORD='use-a-strong-password' docker compose up --build -d
```

PowerShell:

```powershell
$env:FAMILYFLIX_ADMIN_USERNAME = "admin"
$env:FAMILYFLIX_ADMIN_PASSWORD = "use-a-strong-password"
docker compose up --build -d
```

If either variable is omitted, the default username is `admin` and a strong random password is generated. Credentials only seed a new, empty user database; they do not reset existing accounts.

## Run natively on Windows

Requirements: Go 1.22 or later, Node.js 20 or later, and npm.

For a production build and single-process run:

```powershell
.\run.bat
```

The script installs frontend dependencies when needed, builds the UI and backend, then starts the server at [http://localhost:3000](http://localhost:3000). The first run prints a randomly generated admin password in the terminal.

For development with hot reload:

```powershell
.\dev.bat
```

This installs frontend dependencies when needed and opens the Go backend and Vite frontend in separate terminals. Open [http://localhost:5173](http://localhost:5173).

You can also run the commands manually:

```powershell
cd frontend
npm ci
npm run build
cd ..\backend
go build -o familyflix.exe .
.\familyflix.exe
```

The backend stores its SQLite database, signing key, and movie library under `backend\data` by default. Keep this directory private and include it in backups.

## Configuration

| Variable | Default | Description |
| --- | --- | --- |
| `FAMILYFLIX_HOST` | `0.0.0.0` | Address to listen on. Use `127.0.0.1` to restrict access to this computer. |
| `FAMILYFLIX_PORT` | `3000` | HTTP port. |
| `FAMILYFLIX_DATA_DIR` | `./data` | Directory for the SQLite database, session key, and `movies` library. |
| `FAMILYFLIX_FRONTEND_DIR` | `../frontend/dist` | Directory containing the production frontend build. |
| `FAMILYFLIX_ADMIN_USERNAME` | `admin` | Initial admin username, used only when the user database is empty. |
| `FAMILYFLIX_ADMIN_PASSWORD` | Generated | Initial admin password. If unset, a random password is generated and printed once on first startup. |
| `FAMILYFLIX_SESSION_KEY` | Generated/stored | Optional signing key of at least 32 bytes. Otherwise a private key is generated in the data directory. |

The built-in HTTP server does not provide TLS. Keep FamilyFlix on a trusted LAN; do not expose it directly to the public internet. For remote access, put it behind a properly configured HTTPS reverse proxy and secure the host, database, and backups.

### Optional MySQL

SQLite is the default and recommended setup for a home installation. To use MySQL, create a database and a dedicated MySQL account with access limited to it, then set the connection variables before starting the backend:

```powershell
$env:DB_HOST = "localhost"
$env:DB_PORT = "3306"
$env:DB_USER = "familyflix"
$env:DB_PASSWORD = "your-database-password"
$env:DB_NAME = "FamilyFix"
.\run.bat
```

The app creates its tables at startup. MySQL connection credentials are separate from FamilyFlix user accounts. If the database has no users, the admin account is initialized using `FAMILYFLIX_ADMIN_USERNAME` and `FAMILYFLIX_ADMIN_PASSWORD`, or a generated password when the password is unset.

## Access from another device on your home Wi-Fi

Find this computer's LAN IPv4 address (`ipconfig` on Windows), then open `http://<computer-ip>:3000` for a native or Docker run, or `http://<computer-ip>:5173` in development. Allow the app through the host firewall for private networks if needed. Do not use `localhost` from the phone; that refers to the phone itself.

## Accounts and library

Visitors can sign up from the login screen. New accounts remain pending until an admin approves them from **User accounts**. Usernames must be 3–32 letters, numbers, dots, underscores, or hyphens; passwords must be 8–72 bytes. Regular users can stream the library and manage their personal list, but cannot administer accounts, upload movies, or scan folders.

Supported movie extensions include MP4, MKV, AVI, MOV, and WebM. The admin interface supports uploads; files can also be placed in the `movies` folder. Keep media files you want to retain in that folder; refreshing the library removes database entries for files that are no longer present in a scanned folder.

## Health checks and tests

- `GET /healthz` — process liveness.
- `GET /readyz` — database and movie-storage readiness.

Run backend tests from `backend` with `go test ./...`, and frontend checks from `frontend` with `npm test` and `npm run build`.
