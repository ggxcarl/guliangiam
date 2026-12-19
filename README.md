# GuliangIAM

> Multi-tenant identity and access management platform with authentication, authorization, protocol gateway, identity governance, commerce, AI gateway, and a React management console.

[![License](https://img.shields.io/badge/license-Apache%202.0-blue.svg)](LICENSE)
[![Go Version](https://img.shields.io/badge/go-1.27%2B-00ADD8)](https://go.dev/doc/go1.27)
[![React](https://img.shields.io/badge/react-19-61dafb.svg)](https://react.dev/)
[![Ant Design](https://img.shields.io/badge/ant--design-6-1677ff.svg)](https://ant.design/)
[![PostgreSQL](https://img.shields.io/badge/postgresql-18-4169e1.svg)](https://www.postgresql.org/)
[![Redis](https://img.shields.io/badge/redis-8-ff69b4.svg)](https://redis.io/)

## Overview

GuliangIAM is a modular Go monolith organized around domain, application, infrastructure, and transport layers. It serves management, authentication, and protocol traffic from one backend and embeds the production frontend in the container image.

The main capabilities are:

- Identity structures: organizations, users, groups, roles, applications, providers, invitations, and administrative scope.
- Authentication and protocols: password, MFA, WebAuthn/passkeys, social login, OAuth 2.x/OIDC, SAML 2.0, CAS, SCIM 2.0, LDAP, and related enterprise integration paths. Individual protocols and external providers require their own interoperability verification.
- Authorization and governance: RBAC, Casbin enforcement, relation-based authorization in targeted domains, JIT access, access reviews, B2B federation, and workload identity.
- Platform controls: trusted tenant resolution, explicit organization filtering, PostgreSQL RLS where supported, transactional audit records, outbox delivery, idempotency, rate limiting, CSRF protection, and credential masking.
- Commerce and AI: product/order/payment/subscription flows and AI provider routing, quotas, metering, and request audit.
- Console: React 19, TypeScript, Vite, Ant Design 6, TanStack Query, Zustand, i18n, and generated API/contract artifacts.

PostgreSQL 18 is the product and upgrade baseline. MySQL has a separate infrastructure implementation with documented capability gaps. GaussDB/openGauss and KingbaseES reuse parts of the PostgreSQL path but are only partially adapted; real-instance compatibility is not established. See [ADR-023](docs/adr/ADR-023-multi-dialect-abstraction.md), `OPEN-API-105`, `OPEN-API-106`, and `OPEN-API-112` in the [open-item registry](contracts/registries/open-items.yaml).

## Technology stack

| Layer | Choice |
|---|---|
| Language | Go; exact minimum in [`go.mod`](go.mod) |
| HTTP and data access | chi v5, pgx/v5, parameterized SQL, no ORM |
| Frontend | React 19, TypeScript, Vite, Ant Design 6, pnpm |
| Primary database | PostgreSQL 18 with schema declarations, versioned migrations, and RLS |
| Optional compatible stores | MySQL infrastructure dialect; generated DDL for MySQL, KingbaseES, and GaussDB |
| Shared runtime state | Redis 8 where configured; process-local fallback does not preserve multi-replica semantics |
| Deployment | Dockerfile, Docker Compose, Kubernetes manifest in [`k8s.yaml`](k8s.yaml) |
| Contracts | Schema YAML, route declarations, registry YAML, generated migrations, OpenAPI, database dictionary, RTM, and frontend types |

## Quick start with Docker Compose

The default Compose file starts PostgreSQL, Redis, and the application. Its development-oriented defaults enable migration and seeding. Do not use these defaults for a shared or production environment.

Prerequisites: a current Docker Engine with Compose v2 and permission to publish local ports 8000, 5432, and 6379.

```bash
git clone https://github.com/guliangiam/guliangiam.git
cd guliangiam
cp .env.docker.example .env
```

Edit `.env` before the first start:

1. Set `POSTGRES_PASSWORD` to a local-only password. Use URL-safe characters or percent-encode it when it is embedded in `DB_DSN`.
2. Generate `ENCRYPTION_KEY_CURRENT` with `openssl rand -base64 32` and replace the example value.
3. Keep `ISSUER_URL=http://localhost:8000` for this local quick start.

Build and start the services:

```bash
docker compose up -d --build
docker compose ps
curl -fsS http://localhost:8000/healthz
```

Open <http://localhost:8000>. First startup includes image build, database readiness, migration, and seed initialization, so it can take several minutes.

If the seed data and default administrator initialization are used without a custom `BOOTSTRAP_ADMIN_PASSWORD`, sign in with:

| Item | Local development value |
|---|---|
| Username | `admin` |
| Password | `Guliang@2026` |
| Required action | Change the password at first sign-in |

The development sentinel is forbidden in staging and production. To preserve local data, stop the stack with `docker compose down`; do not add `-v` unless you intentionally delete the Compose volumes.

If startup fails, inspect `docker compose logs app db` and compare the effective configuration with [deployment guide](docs/operations/deployment.md). Avoid running both `app` and `app-dev` profiles against the same host port; the ordinary command above does not enable the `dev` profile.

## Local backend and frontend development

Start only the dependencies:

```bash
docker compose up -d db redis
```

Prepare the local environment and install the Python and frontend tools:

```bash
cp .env.example .env.local
python3 -m pip install -r scripts/requirements.txt
pnpm --dir web install --frozen-lockfile
```

Fill `.env.local` with the local database DSN and encryption settings. Non-production processes load `.env.local` and `.env`, while existing process environment variables take precedence. `DB_DSN` has priority over `POSTGRES_DSN`, which has priority over `DATABASE_URL`; verify the database name in startup logs.

For an empty local database, start the backend once with explicit migration and seeding:

```bash
go run . -migrate -seed
```

`-seed` implies `-migrate`. After initialization, subsequent runs can use `go run .`. The backend listens on `:8000` by default; `HTTP_ADDR` takes precedence over `HTTP_PORT`.

In another terminal, start the Vite development server:

```bash
pnpm --dir web dev
```

The frontend development URL is <http://localhost:7101>, and the port is strict. Vite proxies API and protocol requests to `http://localhost:8000` by default. Set `VITE_API_TARGET` to change the target. See the [development environment guide](docs/engineering/development-environment.md) for WebAuthn origins, workers, code generation, and isolated test databases.

The production image builds `web/dist` and serves it through the Go backend; a separate static host is not required.

## Configuration and startup safety

The authoritative variable names, precedence, defaults, required conditions, and deprecations are in [`contracts/registries/env.yaml`](contracts/registries/env.yaml) and the generated [environment-variable reference](docs/generated/env-registry.md). Important production settings include:

- `APP_ENV=production`, with explicit `DB_DSN` or a supported DSN alias.
- `ENCRYPTION_KEY_CURRENT` with the correct key length and algorithm; no plaintext fallback.
- `ISSUER_URL` using the public HTTPS issuer.
- `JWT_SIGNING_KEYS_FILE` pointing to a persistent, shared key ring.
- `PASSWORD_HISTORY_PEPPER`, `METRICS_SCRAPE_TOKEN`, and other secrets injected through the deployment secret system.
- `AUTO_MIGRATE=false` and `AUTO_SEED=false`; production migration runs as a separately controlled job.
- `BOOTSTRAP_INTEGRITY_STRICT=true`; production cannot disable startup integrity checks.

Additional settings become mandatory when KMS, storage, SM2 TLS, LDAP, payment, AI, or other integrations are enabled. Do not copy development values into production. The complete release sequence is in [deployment](docs/operations/deployment.md), and migration DSN differences between the server and `cmd/migrate` are documented there.

By default, the server does not migrate or seed merely because it started. It still checks schema presence, migration-ledger continuity, core seed data, and administrator credential integrity. Compose development defaults and explicit `-migrate`/`-seed` flags are separate from that server default.

Redis is optional for single-replica development only where the corresponding in-process fallback exists. Multi-replica session invalidation, fair rate limiting, quota coordination, replay caches, and related shared-state behavior require a correctly configured shared Redis or an equivalent validated design.

## Documentation

The [SDLC document center](docs/README.md) organizes the current documentation into seven stages: business analysis, requirements, architecture and database design, development configuration, testing, operations, and release closure.

| Need | Entry point |
|---|---|
| Product scope and stakeholders | [Business case](docs/business/business-case.md) |
| Requirements and acceptance | [Functional requirements](docs/requirements/functional.md), [acceptance criteria](docs/acceptance-criteria.md), [RTM](docs/traceability-matrix.md) |
| Architecture and security | [System overview](docs/architecture/system-overview.md), [security architecture](docs/architecture/security-architecture.md), [threat model](docs/architecture/threat-model.md) |
| Database design | [Conceptual, logical, and physical models](docs/database/README.md), [generated data dictionary](docs/generated/database/) |
| Development and review | [Development standard](docs/GuliangIAM-开发规范.md), [environment guide](docs/engineering/development-environment.md), [review playbook](docs/engineering/review-playbook.md) |
| Operations | [Deployment](docs/operations/deployment.md), [backup and DR](docs/operations/backup-and-dr.md), [rollback](docs/operations/rollback.md), [incident response](docs/operations/incident-response.md) |
| Release evidence | [Test report](docs/testing/test-report.md), [acceptance report](docs/release/acceptance-report.md), [delivery validation](docs/release/delivery-validation-report.md) |

Generated files must not be edited manually. The old documentation set is preserved read-only in `docs-archive/pre-sdlc-20261213/` and is not a current requirements or traceability source.

## Contributing

Use Conventional Commits, keep changes scoped, add regression tests, and update the relevant declaration source and generated artifacts. Do not commit secrets, real personal data, generated-file edits, or unrelated workspace changes.

```bash
python3 -m pip install -r scripts/requirements.txt
go build ./...
go test ./...
bash scripts/check-layers.sh
bash scripts/check-module-boundaries.sh --strict
pnpm --dir web typecheck
pnpm --dir web lint
pnpm --dir web test --run
bash scripts/check-generated-zero-diff.sh
python3 scripts/check_sdlc_docs.py --root docs
RUN_CODE_CHECKS=1 bash scripts/verify-docs.sh
```

Database integration tests and migration replay require a fresh isolated database. Never point reset, truncate, or replay scripts at a shared development or production database. See [CONTRIBUTING.md](CONTRIBUTING.md) and [test plan](docs/testing/test-plan.md) for the full workflow.

## License

Copyright 2026 Beijing GuLiang Technology Co., Ltd. 
This product is licensed under the [Apache License 2.0](LICENSE). 
