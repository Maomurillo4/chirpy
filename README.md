# Chirpy

A RESTful API server built in Go, inspired by Twitter. Built as a learning project to practice backend development with Go, PostgreSQL, and JWT authentication.

## What it does

- Create, read, and delete chirps (short messages, max 140 characters)
- User registration and authentication with hashed passwords (Argon2)
- JWT-based authentication with access tokens (1 hour) and refresh tokens (60 days)
- Filter and sort chirps by author or date
- Webhook support for user upgrades (Chirpy Red)

## Tech Stack

- **Go** — HTTP server using the standard library
- **PostgreSQL** — database
- **sqlc** — type-safe SQL queries
- **goose** — database migrations
- **JWT** — authentication
- **Argon2** — password hashing

## Running locally

### Requirements

- Go 1.22+
- PostgreSQL
- [goose](https://github.com/pressly/goose)
- [sqlc](https://sqlc.dev)

### Setup

```bash
git clone https://github.com/Maomurillo4/chirpy.git
cd chirpy
```

```
Create a `.env` file:
DB_URL=postgres://user:password@localhost:5432/chirpy
PLATFORM=dev
SECRET=your_jwt_secret
API_KEY=your_api_key
```

Run migrations:

```bash
goose -dir sql/schema postgres "$DB_URL" up
```

Start the server:

```bash
go run .
```

Server runs on `http://localhost:8080`

## API Endpoints

| Method | Endpoint | Description |
|--------|----------|-------------|
| POST | /api/users | Create user |
| POST | /api/login | Login |
| POST | /api/refresh | Refresh access token |
| POST | /api/revoke | Revoke refresh token |
| PUT | /api/users | Update credentials |
| POST | /api/chirps | Create chirp |
| GET | /api/chirps | Get all chirps |
| GET | /api/chirps/{id} | Get chirp by ID |
| DELETE | /api/chirps/{id} | Delete chirp |
| POST | /api/polka/webhooks | Webhook handler |