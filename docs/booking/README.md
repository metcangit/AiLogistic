# Booking Bid

Dispatchers create a booking request; bids are sent to the carriers on the first `bid_priorities` priority for its origin branch, destination branch and vehicle type (several carriers may share a priority). A request stays open 60 minutes and each bid 15 minutes by default (`expiryInMin`). When every bid at a priority has expired or been declined, the next priority gets bids; with none left the request expires. A vendor declines with `PATCH /booking-bids/{code}/status` and `{"status": "REJECTED", "remarks": "..."}`; a decline that leaves nobody at the priority moves the request on at once. A carrier only gets bids for the vehicle types in its `vehicleTypeCodes` and for requests whose origin branch is in its `branchCodes` (an empty list is no limit); when a carrier lists types, adding a vehicle of a new type adds it to the list. Carriers and vehicles are edited on the carrier's page (`PATCH /carriers/{code}`, `PATCH /vehicles/{code}`); a switched-off carrier gets no new bids and a switched-off vehicle is not offered for new bookings. The Bid priorities screen marks carriers that would get no bid on a lane, and the new-request form warns when the request closes before every priority group can be asked. The expiry job does this on a timer. Vendors accept (with a rate, in `ACCEPT_WITH_RATE` mode), the dispatcher approves one accepted bid, the other open bids are rejected, and the winning vendor adds the vehicle and driver to confirm the booking.

In **Settings → Offer allocation**, review carrier tiers, choose **All at once** or **Tier by tier**, and set the default minutes per tier. Lane match and priority order stay enabled. All-at-once broadcast sends offers together to eligible carriers on the lane. Enable **Free vehicle on the pickup day** to skip carriers without recorded capacity available on the pickup date. Broadcast mode and default offer duration are saved on each new booking.

The API contract is in `Booking-Bid-API-and-Frontend-Contract.pdf` in this folder; the table design is in `Booking-System-Database-Design.pdf`.

In **Settings → Booking operations**, look up an open booking by code and choose **Rebroadcast booking** to invite carriers that have become eligible at the current priority. It keeps existing bids and the original request deadline. The action reports how many new bids it sent, including zero when the eligible carriers already have bids.

Dispatchers can create and manage bookings whose origin is one of their active assigned branches. Their booking list, status counts, bids, history and manual expiry job use the same scope. The destination can be any active branch. Managers and admins can work across branches, and vendors continue to see bids for their carrier.

Choose an optional **Booking config** on the new-booking form. A config supplies the starting **Support bidding** value and any limit on vendor rate submissions. You can override **Support bidding** for the individual request. In both modes, eligible carriers receive offers. With bidding on, vendors submit their own rates. With bidding off, vendors accept or decline at the booking’s base rate. Staff can still assign a carrier to older bookings in **Ready for allocation**. Administrators maintain configs in **Masters → Booking types**, which also supports custom Yes/No settings.

Booking and bid writes require an `Idempotency-Key`. Retrying the same request with the same key returns the saved response, even when both submissions arrive together. Reusing the key for a different endpoint or payload returns `422 IDEMPOTENCY_KEY_REUSED`. The booking screens also share an in-flight write across repeat clicks on the same action.

## Where the code is

- API: `backend/internal/modules/bookings` (requests, bids, state machine, expiry job) and `backend/internal/modules/fleet` (vehicle types, carriers, vehicles, drivers, vendor accounts).
- Tables: migrations `000010_fleet`, `000011_bookings` and `000012_driver_users`. They build on `000008_addresses_and_vendor` (vendor role, `users.carrier_code`) and `000009_statuses` (the shared statuses table).
- Statuses: booking rows store a status's `STS-…` code, as in the database design. The API and the dashboard use the contract's names (`BR_PENDING_BID`, `BB_ACCEPTED`, …), which are the `name` column; `description` holds the label. In SQL, `status_code_of(name)` and `status_name(code)` translate between them.
- Vendors: a vendor is a user with role `vendor` and a `carrier_code`; creating one requires an active carrier. Bids are addressed to the carrier, so any of its vendor accounts can answer.
- Drivers: a driver is a user with role `driver`; its `carrier_code` (optional) says which carrier it drives for. A vendor picks the driver and helper driver from its carrier's active driver accounts, so `driverCode` and `helperDriverCode` are `USR-…` codes. Add drivers on the Users page, or with "Add driver account" on a carrier's page.
- Rates are `NUMERIC(12,2)` and travel as strings with two decimals: `"baseRate": "42000.00"`, `"rate": "39900.00"`. A rate sent as a JSON number is refused.
- Reference fields end in `Code`: `vehicleTypeCode`, `vehicleCode`, `driverCode`, `helperDriverCode`.
- API reference: run the API and open http://localhost:8081/docs (OpenAPI file: `backend/internal/server/openapi.json`).
- Screens: `frontend/app/(app)/bookings` (dispatcher board), `frontend/app/(app)/my-bids` (vendor inbox), `frontend/app/(app)/carriers` (fleet admin).

## Run the demo locally

```sh
cd backend
cp .env.example .env          # set JWT_SECRET (openssl rand -hex 32)
make migrate-up
make seed-admin               # ADMIN_EMAIL, ADMIN_USERNAME, ADMIN_PASSWORD
DEMO_PASSWORD=choose-a-password make seed-demo
make run                      # API on :8081

cd ../frontend
npm install && npm run dev    # http://localhost:3000
```

`make seed-demo` adds branches, vehicle types, five carriers with vehicles and drivers, and six requests, one in each stage. Run it again with `DEMO_RESET=true` to clear booking data and start the demo fresh.

On a Mac you can do all of this in one step: double-click `scripts/demo-setup.command`. It installs Go and golang-migrate if missing, starts the database in Docker, creates `backend/.env`, runs the migrations and both seeds (password `demo-password-1`), and starts the API and dashboard. Run it again any time to reset the demo.

Demo accounts (all use `DEMO_PASSWORD`):

| Who | Email |
| --- | --- |
| Dispatcher | dispatcher@demo.ailogistic.in |
| Vendors | northline@, sagar@, blueaxle@, kaveri@, metrohaul@demo.ailogistic.in |
| Customers | customer1@ to customer3@demo.ailogistic.in |
| Drivers | first.last@demo.ailogistic.in, e.g. arun.kumar@ (BlueAxle), ramesh.yadav@ (Northline) |

## Suggested walkthrough

A 3-minute recording of this walkthrough, followed by the admin screens (carriers, cities, branches, users), is in `booking-bid-demo.mp4` in this folder.

1. Dispatcher: open the request in Pending approval. Bids are ranked lowest rate first; approve rank 1 and the others are rejected.
2. Dispatcher: show the Closed column. The demo request whose bidding deadline had passed is already Expired: the API runs the expiry job every minute by itself. **Run expiry job now** in **Settings → Booking operations** does the same on demand, so it only changes something when a deadline has just passed.
3. Dispatcher: New booking request, choose Tempo 14 ft, create and broadcast.
4. Vendor (northline@): the request appears under New requests. Accept with a rate, then update the rate.
5. Dispatcher: the new rate and rank show in the request panel and history.
6. Vendor (blueaxle@): Vehicle info due, choose vehicle and driver, confirm. The dispatcher board shows it as Confirmed.

## Where this differs from the contract

- Validation errors return `400 VALIDATION_ERROR` with field messages in `error.details`, the same as the rest of the API, rather than `422 VALIDATION_FAILED`.
- Codes use the prefixes in CLAUDE.md: `CAR` carriers, `BKR` requests, `BID` bids, `BBR` rate responses, `BHS` history, `BPR` bid priorities, `BAC` allocation criteria. Drivers are users with role `driver` and `user_type = FIELD_EXECUTIVE`.
- There is no `/internal/demo/reset`; use `make seed-demo` with `DEMO_RESET=true`.

## Settings

`BID_MODE` (`ACCEPT_ONLY` or `ACCEPT_WITH_RATE`), `BID_MAX_RESPONSES`, `BID_REQUEST_EXPIRY_MIN` (default 60), `BID_EXPIRY_MIN` (default 15), `BID_VEHICLE_INFO_HOURS`, `BID_EXPIRY_EVERY` (how often the API runs the expiry job itself) and `INTERNAL_SECRET` (lets an outside scheduler call the expiry job). See `backend/.env.example`.

### Booking expiry via cron

For a deployment that uses system cron, add the entry from `backend/deploy/cron/booking-expiry.crontab` to the API host user's crontab with the actual absolute path. It runs every minute and calls the booking expiry job on the local API. The script reads `backend/.env` by default and accepts an alternate environment file as its first argument. Set `INTERNAL_SECRET` to the same value for the API and the script. Generate a suitable value with `openssl rand -hex 32`.

Restart the API with `BID_EXPIRY_EVERY=0` once cron is configured to hand scheduling over to cron. The standard local setup runs the expiry job inside the API every minute.
