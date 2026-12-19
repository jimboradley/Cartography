<p align="center">
  <img src="https://raw.githubusercontent.com/jimboradley/cartography-home-assistant/main/cartography/branding/cartography-logo.svg" alt="Cartography" width="400">
</p>

<h1 align="center">Cartography</h1>

<p align="center">
  <strong>A collaborative shopping list for families</strong><br>
  Lightweight, self-hosted, and synchronized across devices.
</p>

---

**Cartography is a community-maintained derivative of [Koffan](https://github.com/PanSalut/Koffan), originally created by Artur Witoś.** This repository is the Cartography application fork. The original MIT License with Commons Clause is retained; the Commons Clause restriction remains in force. See [LICENSE](LICENSE).

## About

Cartography builds on Koffan's lightweight Go application and its real-time multi-device synchronization, offline support, multiple lists, sections, and family workspaces. Cartography-specific changes are maintained in this repository. The Home Assistant package and visual branding assets live in [Cartography Home Assistant](https://github.com/jimboradley/cartography-home-assistant).

The goal is a fast, straightforward shared shopping list that works well on phones and desktops, with changes synchronized between household members.

## Features

- Multiple shopping lists, with customizable icons
- Sections and products with quantities, notes, and completion state
- Real-time synchronization across devices
- Offline editing with automatic synchronization when connectivity returns
- Optional personal accounts and shared workspaces for multiple households
- Product autocomplete based on shopping history
- Dark mode and responsive mobile-first interface
- Installable Progressive Web App
- REST API and signed outbound webhooks
- SQLite database with a lightweight Go backend

For detailed behavior and operational guidance inherited from upstream, see the [Koffan documentation wiki](https://github.com/PanSalut/Koffan/wiki).

## Run with Docker

```bash
docker build -t cartography .
docker run -d \
  --name cartography \
  -p 3000:8080 \
  -e APP_PASSWORD=choose-a-long-password \
  -v cartography-data:/data \
  cartography
```

Open http://localhost:3000.

The container stores its SQLite database at `/data/shopping.db`. Set a unique password before exposing the service.

## Run locally

Requirements: Go and Node.js. Node.js is also required when running the Go test suite because the online/offline parity integration tests execute the offline renderer.

```bash
git clone https://github.com/jimboradley/Cartography.git
cd Cartography
npm ci
npm run build:css
APP_PASSWORD=choose-a-long-password go run .
```

The local server listens on port 3000 by default.

## Accounts and workspaces

Set `MULTI_USER=true` to enable personal accounts and workspaces. The first administrator is created using `ADMIN_USER` (default `admin`) and `APP_PASSWORD`. The Home Assistant add-on enables multi-user mode by default.

See the upstream [accounts and workspaces documentation](https://github.com/PanSalut/Koffan/wiki) for the inherited account model and administration details.

## Offline and HTTPS

The app supports offline edits after the app has been loaded and signed in while online. Full offline page-load and installable PWA behavior require HTTPS when accessed over a home-network address; `localhost` also works for development. Plain HTTP on a LAN address does not provide the same service-worker behavior.

## Project repositories

- [Cartography](https://github.com/jimboradley/Cartography) — application source and Cartography-specific changes.
- [Cartography Home Assistant](https://github.com/jimboradley/cartography-home-assistant) — Home Assistant add-on, container packaging, and branding assets.
- [Koffan](https://github.com/PanSalut/Koffan) — original upstream project.

## Attribution and license

Cartography is derived from Koffan by Artur Witoś. We preserve the upstream copyright and license notices and retain the upstream MIT License with Commons Clause. The Commons Clause limits the right to sell the software as defined in that license; this repository is not offered under an unrestricted MIT-only license.

Please review [LICENSE](LICENSE) before using, modifying, or redistributing Cartography. Upstream-originated improvements remain attributable to their original authors.
