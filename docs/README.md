# Linkup Backend

Real-time collaboration ping app for in-person office coordination.

## Tech Stack

- **Language**: Go 1.21+
- **HTTP Framework**: Gin-Gonic
- **ORM**: GORM
- **Database**: PostgreSQL
- **WebSocket**: Gorilla WebSocket

## Project Structure

```
backend/
├── cmd/
│   └── server/          # Main application entry point
├── internal/
│   ├── models/          # GORM database models
│   ├── handlers/        # HTTP request handlers
│   ├── middleware/      # Authentication and other middleware
│   ├── websocket/       # WebSocket connection management
│   ├── services/        # Business logic layer
│   └── workers/         # Background jobs (re-ping scheduler, expiration checker)
├── config/              # Configuration management
└── .env.example         # Environment variables template
```

## Database Schema

The application uses the following models:

- **User**: User accounts with status management, calendar integration, and verification
- **Team**: Groups of users who can ping each other
- **TeamMember**: Many-to-many relationship between users and teams
- **Ping**: Ping requests between users with status tracking
- **MagicLink**: Passwordless authentication tokens
- **PhoneVerification**: SMS verification codes

## Setup

1. Install dependencies:
```bash
go mod download
```

2. Set up PostgreSQL database:
```bash
createdb linkup
```

3. Copy environment variables:
```bash
cp .env.example .env
```

4. Update `.env` with your database credentials and other configuration

5. Run the server:
```bash
go run cmd/server/main.go
```

The server will start on `http://localhost:8080` by default.

## API Endpoints

### Health Check
- `GET /health` - Returns server and database health status

### API Routes (v1)
All API routes are prefixed with `/api/v1`

#### Authentication (to be implemented)
- `POST /auth/magic-link` - Request magic link for passwordless login
- `POST /auth/verify-magic-link` - Verify magic link token
- `POST /auth/verify-phone` - Verify phone number with SMS code

#### Users (to be implemented)
- `GET /users/me` - Get current user profile
- `PATCH /users/status` - Update user status

#### Teams (to be implemented)
- `POST /teams` - Create a new team
- `GET /teams/:id` - Get team details
- `POST /teams/:id/members` - Add member to team

#### Pings (to be implemented)
- `POST /pings` - Send a ping
- `PATCH /pings/:id/respond` - Respond to a ping
- `POST /pings/:id/remind` - Send a re-ping reminder

#### WebSocket (to be implemented)
- `GET /ws` - WebSocket connection for real-time updates

## Development

### Running Tests
```bash
go test ./...
```

### Building for Production
```bash
go build -o bin/server cmd/server/main.go
```

## Environment Variables

See `.env.example` for all available configuration options.

Key variables:
- `DATABASE_URL`: PostgreSQL connection string
- `SERVER_PORT`: HTTP server port (default: 8080)
- `ENVIRONMENT`: development or production
- `JWT_SECRET`: Secret key for JWT tokens
- `GOOGLE_CLIENT_ID`, `GOOGLE_CLIENT_SECRET`: Google OAuth credentials
- `TWILIO_ACCOUNT_SID`, `TWILIO_AUTH_TOKEN`: Twilio credentials for SMS

## Features

### Current
- Database models with proper relationships
- Health check endpoint
- CORS configuration for local development
- Graceful server shutdown
- Auto-migrations on startup

### Planned
- Magic link authentication
- Phone verification via SMS
- Google Calendar integration
- Real-time ping notifications via WebSocket
- Push notifications
- Background workers for ping expiration and reminders
- Single session enforcement
