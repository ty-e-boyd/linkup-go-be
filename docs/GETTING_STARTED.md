# Getting Started with Linkup Backend

## Prerequisites

- Go 1.21+
- PostgreSQL 14+
- Twilio account (for SMS)
- Google OAuth credentials (optional, for calendar integration)

## Environment Setup

Create a `.env` file in the backend root:

```env
# Server
SERVER_PORT=8080
ENVIRONMENT=development

# Database
DATABASE_URL=postgres://user:password@localhost:5432/linkup?sslmode=disable

# JWT
JWT_SECRET=your-secret-key-min-32-chars

# Encryption
ENCRYPTION_KEY=your-32-byte-encryption-key

# Twilio (SMS)
TWILIO_ACCOUNT_SID=your-twilio-account-sid
TWILIO_AUTH_TOKEN=your-twilio-auth-token
TWILIO_PHONE_NUMBER=+1234567890

# VAPID (Web Push Notifications)
VAPID_PUBLIC_KEY=your-vapid-public-key
VAPID_PRIVATE_KEY=your-vapid-private-key
VAPID_SUBJECT=mailto:your-email@example.com

# Frontend URL (for magic links)
FRONTEND_URL=http://localhost:5173

# Google OAuth (Optional)
GOOGLE_CLIENT_ID=your-google-client-id
GOOGLE_CLIENT_SECRET=your-google-client-secret
GOOGLE_REDIRECT_URI=http://localhost:8080/api/v1/auth/google/callback
```

## Database Setup

1. Create PostgreSQL database:
```bash
createdb linkup
```

2. Run migrations (auto-runs on startup):
```bash
go run cmd/server/main.go
```

The application will automatically create all necessary tables.

## Running the Server

```bash
# Development
go run cmd/server/main.go

# Production build
go build -o bin/server cmd/server/main.go
./bin/server
```

Server will start on http://localhost:8080

## API Documentation

See docs/ directory for detailed API documentation:
- `API.md` - Authentication and user endpoints
- `TEAMS_API.md` - Team management
- `STATUS_API.md` - User status system
- `CALENDAR_API.md` - Google Calendar integration
- `WEBSOCKET_IMPLEMENTATION.md` - Real-time WebSocket API
- `NOTIFICATION_SYSTEM.md` - Notification system

## Testing the API

1. Register a user:
```bash
curl -X POST http://localhost:8080/api/v1/auth/register \
  -H "Content-Type: application/json" \
  -d '{
    "name": "John Doe",
    "email": "john@example.com",
    "phone": "+1234567890",
    "team_name": "My Team"
  }'
```

2. Check email logs for verification link (in development mode, links are logged to console)

3. Verify email by visiting the link

4. Check SMS logs for verification code (in development mode, codes are logged to console)

5. Verify phone with the code

6. Start using the app!

## Troubleshooting

### Database Connection Issues
- Verify PostgreSQL is running: `pg_isready`
- Check DATABASE_URL format
- Ensure database exists: `psql -l | grep linkup`

### SMS Not Sending
- Verify Twilio credentials
- Check Twilio account balance
- In development, SMS codes are logged to console

### WebSocket Connection Fails
- Ensure CORS is configured for your frontend URL
- Check that JWT token is being sent in WebSocket connection

## Next Steps

1. Set up the frontend (see frontend/docs/README.md)
2. Create your first team
3. Invite team members
4. Start pinging!
