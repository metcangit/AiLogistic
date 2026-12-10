# Frontend

Next.js (App Router) console for the Go API in `../backend`. It includes the Booking Bid screens; see `../docs/booking/README.md` for the demo setup and walkthrough.

## Run it

1. Start the API (from `../backend`): database up, migrations, an admin user, then the server on port 8081.

   ```bash
   make migrate-up
   ADMIN_EMAIL=admin@example.com ADMIN_USERNAME=admin ADMIN_PASSWORD='choose-a-strong-one' make seed-admin
   make run
   ```

2. Start the frontend (this folder):

   Keep `CORS_ORIGINS=http://localhost:3000` in the backend's `.env`: the API now refuses writes (POST/PATCH/PUT/DELETE) from origins not on that list, and this app's origin is `http://localhost:3000`.

   ```bash
   cp .env.example .env.local   # only if the API isn't on localhost:8081
   npm install
   npm run dev
   ```

3. Open http://localhost:3000 and sign in with the admin account. For booking demo data and accounts, run `DEMO_PASSWORD=… make seed-demo` in `../backend`.

After sign-in, dispatchers and admins land on Bookings, vendors on My bids.

## How it talks to the API

- `next.config.ts` forwards every `/api/v1/*` request to `API_URL` (default `http://localhost:8081`). The browser only ever sees `localhost:3000`, so there is no CORS setup and the refresh cookie (path `/api/v1/auth`) works as-is.
- The access token is kept in memory only. The refresh token stays in the API's HttpOnly cookie.
- On page load, if the API's `session_hint` cookie is present, the app calls `POST /auth/refresh` to restore the session.
- Every request goes through `lib/api.ts`: it unwraps `{ data, error }`, refreshes the token shortly before it expires, and retries once after a 401.
- **Working branch:** the sidebar's branch picker sets the `X-Branch-Code` header on every request (saved in the browser). Without it the API uses the user's default branch. If a saved branch is removed from the user, the app drops it and retries.
- Branches come from `GET /auth/me` (refresh doesn't return them).
- Menus and buttons follow `lib/permissions.ts`, a copy of `backend/internal/rbac/permissions.go`. If roles change there, update this file too. The API still enforces every permission.

## Screens

| Route | API | Who |
| --- | --- | --- |
| `/login` | `POST /auth/login` | everyone |
| `/cities`, `/cities/[code]` | `GET /cities`, `GET /cities/{code}` | `locations:read` (all roles) |
| `/cities/new` | `POST /cities` | `locations:create` (admin) |
| Edit on a city page | `PATCH /cities/{code}` | `locations:update` (admin, manager) |
| `/branches`, `/branches/[code]`, `/branches/new`, edit | same pattern for branches | same permissions |
| `/users` | `GET /users?limit=20&offset=…` | `users:read` (admin, manager) |
| `/users/new` | `POST /users` | `users:create` (admin, manager) |
| `/users/[code]` | `GET`/`PATCH /users/{code}` | `users:update`; only admins change admins; nobody changes their own role or deactivates themselves; roles up to your own |
| City on a user page | `PUT /users/{code}/city` | `users:update` |
| Branches on a user page | `GET/POST /users/{code}/branches`, `PUT …/branches/default`, `DELETE …/branches/{branchCode}` | `users:update` + `userbranches:update`; managers only for users sharing a branch with them |
| `/bookings` | `GET /booking-requests`, `/summary`, `/{code}`; `POST /booking-requests`, `/{code}/cancel`; `POST /booking-bids/{code}/approve` | `bookings:read` (admin, manager, dispatcher); create, approve and cancel need their own permissions |
| `/settings/booking-operations` | `GET /booking-requests/{code}`; `POST /booking-requests/{code}/rebroadcast`; `POST /internal/jobs/expire` | `bookings:rebroadcast` or `bookings:run_jobs`, depending on the action |
| `/my-bids` | `GET /booking-bids`, `/{code}`, `/{code}/responses`; `PATCH /{code}/status`, `/{code}/rate`; `PUT /{code}/vehicle-details` | `bids:read_own`, `bids:respond_own` (vendor) |
| `/carriers`, `/carriers/[code]` | `GET/POST /carriers`, `PATCH /carriers/{code}`, `POST /carriers/{code}/vehicles`, `PATCH /vehicles/{code}`, `PUT /carriers/{code}/users/{userCode}` (moves a vendor to this carrier); drivers are user accounts added on `/users/new`, `POST /vehicle-types` | `carriers:read` to view; `carriers:*`, `vehicles:*`, `vehicle_types:*` (admin, manager) to change |
| `/account` | `GET /auth/me`, `POST /auth/logout`, `POST /auth/logout-all` | everyone signed in |

Edits send only the fields you changed. Clearing a text field sends `null`, which the API treats as "clear this value".

## Limits from the API

- Rates are decimal strings ("42000.00"); `lib/bookings.ts` formats them with `inr()` and turns typed amounts into that form with `toRate()`, without floating-point maths.

- Booking screens refresh every 10 seconds; there is no live push.
- Booking and bid writes require an `Idempotency-Key`. A retry reuses the original key so the API can replay the original result. Repeat clicks share an in-flight booking write.

- `GET /cities` and `GET /branches` return every row, so those lists filter in the browser.
- `GET /users` pages (20 per page) but has no search.
- Sign-in allows 5 attempts per minute per email and address; after that the page shows how long to wait.

## Checks

```bash
npm run typecheck
npm run build
```
